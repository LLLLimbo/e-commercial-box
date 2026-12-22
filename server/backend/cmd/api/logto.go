package main

import (
	"context"
	"log"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/service/admin"
	"e-commercial-box/server/backend/internal/service/auth"
)

func initLogto(ctx context.Context, cfg config.LogtoConfig, authSvc *auth.Service, adminSvc *admin.Service) error {
	if !cfg.Enabled {
		return nil
	}
	verifier, err := auth.NewJWKSLogtoVerifier(ctx, cfg)
	if err != nil {
		return err
	}
	var mgmt auth.LogtoManagement
	if cfg.M2MAppID != "" && cfg.M2MAppSecret != "" {
		mgmt = auth.NewHTTPLogtoManagement(cfg, nil)
	}
	authSvc.WithLogto(cfg, verifier, mgmt)
	adminSvc.WithSuspensionSyncer(authSvc)
	log.Printf("logto SSO enabled (tokenUse=%s legacyAuth=%v)", cfg.TokenUse(), cfg.LegacyAuthEnabled)
	return nil
}
