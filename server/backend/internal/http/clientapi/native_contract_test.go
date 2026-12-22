package clientapi

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/config"
	httpapi "e-commercial-box/server/backend/internal/http"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/service/auth"
	"e-commercial-box/server/backend/internal/service/billing"
	"e-commercial-box/server/backend/internal/store/pg"
)

// TestNativeDesktopContract uses the application routes, PostgreSQL, RustFS, and a mock Logto OIDC/JWKS server.
func TestNativeDesktopContract(t *testing.T) {
	if os.Getenv("TOOLBOX_TEST_NATIVE") != "1" {
		t.Skip("set TOOLBOX_TEST_NATIVE=1 for the cross-language integration test")
	}
	db, store := openClientTestDeps(t)
	t.Cleanup(db.Close)
	if store == nil {
		t.Fatal("RustFS is required for the native contract")
	}
	sessions, _, ledger, ops := clientTestServices(t, db, store)
	phone := fmt.Sprintf("138%08d", uuid.New().ID()%100000000)
	var used bool
	if err := db.Pool().QueryRow(t.Context(), "SELECT EXISTS(SELECT id FROM users WHERE phone=$1)", phone).Scan(&used); err != nil || used {
		t.Fatal("expected an unused test account")
	}
	t.Cleanup(func() { removeContractUser(t, db, phone) })
	logtoSub := "native-sub-" + uuid.NewString()[:8]
	mockLogto := startMockLogtoServer(t, logtoSub, phone)
	logtoCfg := config.LogtoConfig{
		Enabled:           true,
		Endpoint:          mockLogto.server.URL,
		Issuer:            mockLogto.server.URL + "/oidc",
		JWKSURL:           mockLogto.server.URL + "/oidc/jwks",
		DesktopClientID:   "native-test",
		AllowedClientIDs:  []string{"native-test"},
		M2MAppID:          "m2m-test",
		M2MAppSecret:      "m2m-secret",
		RedirectPorts:     []int{41731, 41732, 41733, 41734, 41735},
		LegacyAuthEnabled: false,
	}
	verifier, err := auth.NewJWKSLogtoVerifier(t.Context(), logtoCfg)
	if err != nil {
		t.Fatal(err)
	}
	mgmt := auth.NewHTTPLogtoManagement(logtoCfg, mockLogto.server.Client())
	sessions.WithLogto(logtoCfg, verifier, mgmt)

	code := contractCode(t, db, ledger)
	ozon, _ := startOzonFixture(t, db, store, ledger.OzonAdapter())
	r := httpapi.NewRouter(httpapi.RouterDeps{
		Mode: gin.TestMode, DB: db, VersionProvider: ops,
		MountClientRoutes: func(rg *gin.RouterGroup) {
			authMW := middleware.JWTAuth(sessions)
			idem := middleware.Idempotency(middleware.NewMemoryIdempotencyStore(), 24*time.Hour, true)
			NewAuthHandler(sessions).RegisterRoutes(rg, authMW)
			NewQuotaHandler(ledger, idem).RegisterRoutes(rg, authMW)
			NewOpsHandler(ops).RegisterRoutes(rg, authMW)
			NewProjectHandler(ozon, idem).RegisterRoutes(rg, authMW)
			NewOzonHandler(ozon, idem).RegisterRoutes(rg, authMW)
		},
	})
	server := httptest.NewServer(r)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "cargo", "test", "--locked", "-p", "toolbox-core", "--test", "server", "--", "--ignored", "--nocapture")
	cmd.Dir = "../../../../../toolbox"
	cmd.Env = append(os.Environ(), "TOOLBOX_TEST_ORIGIN="+server.URL, "TOOLBOX_TEST_CODE="+code)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("native desktop contract failed (%v)\n%s", err, output)
	}
	t.Logf("%s", output)
}

func contractCode(t *testing.T, db *pg.DB, ledger *billing.Service) string {
	t.Helper()
	pkg, err := ledger.CreatePackage(t.Context(), billing.CreatePackageRequest{
		Name: "Native " + uuid.NewString(), DisplayPriceCents: 100, QuotaAmount: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, sql := range []string{
			"DELETE FROM redemption_codes WHERE batch_id IN (SELECT id FROM redemption_batches WHERE package_id = $1)",
			"DELETE FROM redemption_batches WHERE package_id = $1",
			"DELETE FROM packages WHERE id=$1",
		} {
			if _, err := db.Pool().Exec(context.Background(), sql, pkg.ID); err != nil {
				t.Error(err)
			}
		}
	})
	batch, err := ledger.GenerateBatch(t.Context(), billing.GenerateBatchRequest{
		PackageID: pkg.ID, BatchName: "native", TotalCount: 1, CreatedBy: uuid.NewString(),
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(batch.CSVContent), "\n")
	return strings.Split(lines[1], ",")[3]
}

func removeContractUser(t *testing.T, db *pg.DB, phone string) {
	t.Helper()
	for _, sql := range []string{
		"DELETE FROM quota_ledger WHERE user_id IN (SELECT id FROM users WHERE phone=$1)",
		"DELETE FROM projects WHERE user_id IN (SELECT id FROM users WHERE phone=$1)",
		"DELETE FROM users WHERE phone=$1",
	} {
		if _, err := db.Pool().Exec(context.Background(), sql, phone); err != nil {
			t.Error(err)
		}
	}
}
