package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/service/auth"
	"e-commercial-box/server/backend/internal/store/pg"
)

type legacyUserRow struct {
	ID           string
	Phone        string
	PasswordHash string
	Status       string
}

type migrateReport struct {
	Total    int
	Migrated int
	Linked   int
	Skipped  int
	Failed   int
}

type migrateOptions struct {
	DryRun bool
	QPS    float64
	Limit  int
}

func main() {
	var opts migrateOptions
	flag.BoolVar(&opts.DryRun, "dry-run", false, "preview migration without writing to Logto or PostgreSQL")
	flag.Float64Var(&opts.QPS, "qps", 5, "maximum users processed per second (each user makes 1-3 Logto API calls)")
	flag.IntVar(&opts.Limit, "limit", 0, "optional cap on number of users to process (0 = all)")
	flag.Parse()

	if err := execute(context.Background(), opts); err != nil {
		log.Fatalf("migrate-logto failed: %v", err)
	}
}

func execute(ctx context.Context, opts migrateOptions) error {
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	endpoint := strings.TrimSpace(os.Getenv("LOGTO_ENDPOINT"))
	m2mID := strings.TrimSpace(os.Getenv("LOGTO_M2M_APP_ID"))
	m2mSecret := strings.TrimSpace(os.Getenv("LOGTO_M2M_APP_SECRET"))
	if dbURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if !opts.DryRun && (endpoint == "" || m2mID == "" || m2mSecret == "") {
		return fmt.Errorf("LOGTO_ENDPOINT, LOGTO_M2M_APP_ID, and LOGTO_M2M_APP_SECRET are required")
	}
	db, err := pg.NewPool(ctx, dbURL, 4, 1, 5*time.Minute)
	if err != nil {
		return err
	}
	defer db.Close()
	if !opts.DryRun {
		if _, err := db.RunMigrations(ctx, envOr("MIGRATIONS_DIR", "migrations")); err != nil {
			return err
		}
	}
	mgmt := auth.NewHTTPLogtoManagement(config.LogtoConfig{
		Endpoint:     strings.TrimRight(endpoint, "/"),
		M2MAppID:     m2mID,
		M2MAppSecret: m2mSecret,
	}, nil)
	report, err := runMigration(ctx, db, mgmt, opts)
	fmt.Printf("migrate-logto summary: total=%d migrated=%d linked=%d skipped=%d failed=%d dryRun=%v\n",
		report.Total, report.Migrated, report.Linked, report.Skipped, report.Failed, opts.DryRun)
	return err
}

func runMigration(ctx context.Context, db *pg.DB, mgmt auth.LogtoManagement, opts migrateOptions) (migrateReport, error) {
	rows, err := loadLegacyUsers(ctx, db, opts.Limit)
	if err != nil {
		return migrateReport{}, err
	}
	report := migrateReport{Total: len(rows)}
	interval := rateInterval(opts.QPS)
	for i, row := range rows {
		if opts.DryRun {
			recordDryRun(&report, row.Phone)
			continue
		}
		if err := waitPace(ctx, i, interval); err != nil {
			return report, err
		}
		action, err := migrateSingleUser(ctx, db, mgmt, row)
		if err != nil {
			log.Printf("user id=%s failed: %v", row.ID, err)
			report.Failed++
			continue
		}
		recordAction(&report, action)
	}
	if report.Failed > 0 {
		return report, fmt.Errorf("%d users failed to migrate", report.Failed)
	}
	return report, nil
}

func rateInterval(qps float64) time.Duration {
	if qps <= 0 {
		return 0
	}
	return time.Duration(float64(time.Second) / qps)
}

func waitPace(ctx context.Context, idx int, interval time.Duration) error {
	if idx == 0 || interval <= 0 {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(interval):
		return nil
	}
}

func recordDryRun(report *migrateReport, phone string) {
	if _, err := auth.FormatLogtoPhone(phone); err != nil {
		report.Skipped++
	} else {
		report.Migrated++
	}
}

func recordAction(report *migrateReport, action string) {
	switch action {
	case "migrated":
		report.Migrated++
	case "linked":
		report.Linked++
	default:
		report.Skipped++
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
