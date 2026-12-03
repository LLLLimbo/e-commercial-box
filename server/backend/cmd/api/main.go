package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/config"
	httpapi "e-commercial-box/server/backend/internal/http"
	"e-commercial-box/server/backend/internal/http/adminapi"
	"e-commercial-box/server/backend/internal/http/clientapi"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/service/admin"
	"e-commercial-box/server/backend/internal/service/auth"
	"e-commercial-box/server/backend/internal/service/billing"
	"e-commercial-box/server/backend/internal/service/ops"
	"e-commercial-box/server/backend/internal/service/ozon"
	"e-commercial-box/server/backend/internal/service/router"
	"e-commercial-box/server/backend/internal/service/storage"
	"e-commercial-box/server/backend/internal/store/pg"
)

type appServices struct {
	Mode               string
	CORSAllowedOrigins []string
	DB                 *pg.DB
	Auth               *auth.Service
	Billing            *billing.Service
	Ops                *ops.Service
	Admin              *admin.Service
	Ozon               *ozon.Service
}

type ozonLedgerBridge struct {
	billing *billing.Service
	adapter *billing.OzonLedgerAdapter
}

func (b ozonLedgerBridge) GetAvailableQuota(ctx context.Context, userID string) (int64, error) {
	sum, err := b.billing.GetQuotaSummary(ctx, userID)
	return sum.AvailableQuota, err
}

func (b ozonLedgerBridge) Reserve(ctx context.Context, userID, runID string, amount int64, key string) error {
	return b.adapter.Reserve(ctx, userID, runID, amount, key)
}

func (b ozonLedgerBridge) CommitAfterS3(ctx context.Context, userID, runID, assetID string, key string) error {
	return b.adapter.CommitAfterS3(ctx, userID, runID, assetID, key)
}

func (b ozonLedgerBridge) Release(ctx context.Context, userID, runID string, amount int64, key, desc string) error {
	return b.adapter.Release(ctx, userID, runID, amount, key, desc)
}

func main() {
	if err := run(); err != nil {
		log.Fatalf("server exited with error: %v", err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := initDatabase(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()

	s3Store, err := storage.NewS3Adapter(ctx, cfg.Storage)
	if err != nil {
		return err
	}
	services, err := initServices(ctx, cfg, db, s3Store)
	if err != nil {
		return err
	}

	services.Ozon.StartQueueWorkers(ctx)
	go services.Ozon.StartReconciler(ctx, ozon.DefaultReconcileInterval)
	err = serveHTTP(ctx, cfg.App.HTTPAddr, cfg.App.Env, buildAppRouter(services))
	services.Ozon.WaitQueueWorkers(15 * time.Second)
	return err
}

func buildAppRouter(s appServices) *gin.Engine {
	idempMW := middleware.Idempotency(middleware.NewMemoryIdempotencyStore(), 24*time.Hour, true)
	userAuthMW := middleware.JWTAuth(s.Auth)
	adminAuthMW := middleware.AdminAuth(s.Admin)

	return httpapi.NewRouter(httpapi.RouterDeps{
		Mode:               s.Mode,
		CORSAllowedOrigins: s.CORSAllowedOrigins,
		DB:                 s.DB,
		VersionProvider:    s.Ops,
		MountClientRoutes: func(rg *gin.RouterGroup) {
			clientapi.NewAuthHandler(s.Auth).RegisterRoutes(rg, userAuthMW)
			clientapi.NewQuotaHandler(s.Billing, idempMW).RegisterRoutes(rg, userAuthMW)
			clientapi.NewOpsHandler(s.Ops).RegisterRoutes(rg, userAuthMW)
			clientapi.NewProjectHandler(s.Ozon, idempMW).RegisterRoutes(rg, userAuthMW)
			clientapi.NewOzonHandler(s.Ozon, idempMW).RegisterRoutes(rg, userAuthMW)
		},
		MountAdminRoutes: func(rg *gin.RouterGroup) {
			adminapi.NewHandler(s.Admin, s.Billing, s.Ops).RegisterRoutes(rg, adminAuthMW)
		},
	})
}

func initServices(ctx context.Context, cfg config.Config, db *pg.DB, s3Store *storage.S3Adapter) (appServices, error) {
	smsMock := !cfg.SMS.Enabled || strings.EqualFold(os.Getenv("SMS_MOCK_MODE"), "true")
	authSvc, e1 := auth.NewService(db, cfg.Auth, cfg.SMS, auth.NewAliyunSMSClient(cfg.SMS, smsMock))
	billingSvc, e2 := billing.NewService(db, cfg.Auth, middleware.NewMemoryRateLimiter())
	opsSvc, e3 := ops.NewService(db, s3Store)
	adminSvc, e4 := admin.NewService(db, billingSvc, cfg.Auth, cfg.Crypto)
	if err := errors.Join(e1, e2, e3, e4); err != nil {
		return appServices{}, err
	}

	gw := router.NewGateway(router.NewPGStore(db.Pool()), cfg.Crypto.AESGCMKey, router.DefaultCircuitConfig(), nil, nil)
	ledger := ozonLedgerBridge{billing: billingSvc, adapter: billingSvc.OzonAdapter()}
	ozonSvc := ozon.NewService(db, s3Store, gw, ledger, nil).WithQueueConfig(ozon.QueueConfig{
		Workers:              cfg.Queue.Workers,
		PollInterval:         cfg.Queue.PollInterval,
		MaxActiveRunsPerUser: cfg.Queue.MaxActiveRunsPerUser,
	})

	if err := errors.Join(ozonSvc.EnsureSeeded(ctx), seedDefaultAdmin(ctx, cfg, adminSvc)); err != nil {
		return appServices{}, err
	}
	if strings.EqualFold(os.Getenv("SEED_DEMO_OPS"), "true") {
		seedDemoOps(ctx, opsSvc)
	}
	mode := cmp.Or(map[string]string{"production": gin.ReleaseMode}[cfg.App.Env], gin.DebugMode)
	return appServices{
		Mode: mode, CORSAllowedOrigins: cfg.App.CORSAllowedOrigins,
		DB: db, Auth: authSvc, Billing: billingSvc, Ops: opsSvc, Admin: adminSvc, Ozon: ozonSvc,
	}, nil
}

func seedDefaultAdmin(ctx context.Context, cfg config.Config, adminSvc *admin.Service) error {
	devUser, devPass := "", ""
	if cfg.App.Env != "production" {
		devUser, devPass = "admin", "Admin123456!"
	}
	user := cmp.Or(strings.TrimSpace(os.Getenv("DEFAULT_ADMIN_USERNAME")), devUser)
	pass := cmp.Or(strings.TrimSpace(os.Getenv("DEFAULT_ADMIN_PASSWORD")), devPass)
	if user == "" || pass == "" {
		return nil
	}
	_, err := adminSvc.EnsureAdmin(ctx, user, pass, "super_admin")
	return err
}

func seedDemoOps(ctx context.Context, opsSvc *ops.Service) {
	if existing, err := opsSvc.ListActiveAnnouncements(ctx); err == nil && len(existing) == 0 {
		now := time.Now().UTC()
		_, _ = opsSvc.CreateAnnouncement(ctx, ops.CreateAnnouncementRequest{
			Title: "熊掌柜 Ozon 工具箱 v1.0 联调测试公告", BodyMD: "支持单商品 Ozon 俄语 3:4 详情图生成、7 天云端缓存与售后微信交流群答疑。",
			Level: "info", DisplayMode: "banner", IsPinned: true, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(30 * 24 * time.Hour), Status: "published",
		})
	}
	groups, err := opsSvc.ListSupportGroups(ctx)
	if err != nil || len(groups) > 0 {
		return
	}
	qrBytes := buildPlaceholderQRPNG()
	for idx, m := range []struct{ id, name, tag, desc string }{
		{"ozon-vip-1", "熊掌柜 Ozon 卖家交流 1 群", "官方答疑", "日常上新与选图技巧交流（占位测试二维码）"},
		{"ozon-vip-2", "熊掌柜 Ozon 运营进阶 2 群", "新群开放", "俄语标题与详情图转换经验分享（占位测试二维码）"},
	} {
		if up, err := opsSvc.UploadSupportGroupQR(ctx, m.id, "image/png", qrBytes); err == nil {
			_, _ = opsSvc.CreateSupportGroup(ctx, ops.CreateSupportGroupRequest{
				Name: m.name, Tag: m.tag, Description: m.desc, JoinStatus: "open",
				QRObjectKey: up.ObjectKey, QRPublicURL: up.PublicURL, SortOrder: idx + 1,
			})
		}
	}
}

func buildPlaceholderQRPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{255, 255, 255, 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(16, 16, 112, 112), image.NewUniform(color.RGBA{26, 115, 232, 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(32, 32, 96, 96), image.NewUniform(color.RGBA{255, 255, 255, 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(48, 48, 80, 80), image.NewUniform(color.RGBA{26, 115, 232, 255}), image.Point{}, draw.Src)
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func initDatabase(ctx context.Context, cfg config.Config) (*pg.DB, error) {
	db, err := pg.NewPool(ctx, cfg.DB.DatabaseURL, cfg.DB.MaxConns, cfg.DB.MinConns, cfg.DB.MaxConnLifetime)
	if err != nil {
		return nil, err
	}
	if cfg.App.AutoMigrate {
		applied, err := db.RunMigrations(ctx, cfg.App.MigrationsDir)
		if err != nil {
			db.Close()
			return nil, err
		}
		log.Printf("database migrations applied: %d", applied)
	}
	return db, nil
}

func serveHTTP(ctx context.Context, addr, env string, handler http.Handler) error {
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	errCh := make(chan error, 1)
	go func() {
		log.Printf("backend listening on %s (env=%s)", addr, env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
