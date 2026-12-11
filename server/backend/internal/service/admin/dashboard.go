package admin

import (
	"context"
	"time"
)

// GetDashboardStats aggregates operational metrics aligned with admin console DashboardStats.
func (s *Service) GetDashboardStats(ctx context.Context) (DashboardStats, error) {
	now := s.now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	var stats DashboardStats
	if err := s.queryTodayCounts(ctx, dayStart, &stats); err != nil {
		return DashboardStats{}, err
	}
	if err := s.queryStorageAndRuns(ctx, now, &stats); err != nil {
		return DashboardStats{}, err
	}
	providers, err := s.queryProviderHealth(ctx)
	if err != nil {
		return DashboardStats{}, err
	}
	stats.ProviderHealth = providers

	trend, err := s.queryTrend7d(ctx, dayStart)
	if err != nil {
		return DashboardStats{}, err
	}
	stats.Trend7d = trend
	return stats, nil
}

func (s *Service) queryTodayCounts(ctx context.Context, dayStart time.Time, stats *DashboardStats) error {
	if err := s.db.Pool().QueryRow(ctx, `SELECT count(*) FROM users WHERE created_at >= $1`, dayStart).Scan(&stats.TodayNewUsers); err != nil {
		return err
	}
	if err := s.db.Pool().QueryRow(ctx, `
		SELECT COALESCE(SUM(delta_available), 0)
		FROM quota_ledger WHERE change_type = 'redeem' AND created_at >= $1
	`, dayStart).Scan(&stats.TodayRedeemedQuota); err != nil {
		return err
	}
	if err := s.db.Pool().QueryRow(ctx, `
		SELECT count(*) FROM project_assets WHERE kind = 'generated' AND created_at >= $1
	`, dayStart).Scan(&stats.TodaySuccessImages); err != nil {
		return err
	}
	return s.db.Pool().QueryRow(ctx, `
		SELECT COALESCE(SUM(GREATEST(reserved_quota - deducted_quota, 0)), 0)
		FROM generation_runs
		WHERE status IN ('FAILED', 'PARTIAL') AND created_at >= $1
	`, dayStart).Scan(&stats.TodayFailedImages)
}

func (s *Service) queryStorageAndRuns(ctx context.Context, now time.Time, stats *DashboardStats) error {
	if err := s.db.Pool().QueryRow(ctx, `
		SELECT count(*) FROM generation_runs
		WHERE status IN ('PENDING', 'RUNNING', 'WAITING_INPUT', 'WAITING_PROMPTS')
	`).Scan(&stats.ActiveRuns); err != nil {
		return err
	}
	if err := s.db.Pool().QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE expires_at > $1), COALESCE(SUM(file_size) FILTER (WHERE expires_at > $1), 0)
		FROM project_assets
	`, now).Scan(&stats.OSSEphemeralCount, &stats.OSSEphemeralBytes); err != nil {
		return err
	}
	return s.db.Pool().QueryRow(ctx, `
		SELECT (SELECT count(*) FROM app_releases WHERE oss_object_key <> '') +
		       (SELECT count(*) FROM support_groups WHERE qr_object_key <> '')
	`).Scan(&stats.OSSLongTermCount)
}

func (s *Service) queryProviderHealth(ctx context.Context) ([]ProviderHealthSummary, error) {
	rows, err := s.db.Pool().Query(ctx, `
		SELECT id::text, name, pool_type, protocol, enabled
		FROM ai_providers
		ORDER BY pool_type ASC, priority ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ProviderHealthSummary, 0)
	for rows.Next() {
		var h ProviderHealthSummary
		if err := rows.Scan(&h.ID, &h.Name, &h.PoolType, &h.Protocol, &h.Enabled); err != nil {
			return nil, err
		}
		h.CircuitState = "CLOSED"
		h.SuccessRate = 100.0
		if s.metrics != nil {
			st, _ := s.metrics.GetProviderCircuit(h.ID)
			h.CircuitState = string(st)
			h.P95LatencyMs, h.SuccessRate = s.metrics.GetProviderHealth24h(h.ID)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
