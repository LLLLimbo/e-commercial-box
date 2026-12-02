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
		SELECT count(*) FROM provider_call_logs WHERE success = false AND created_at >= $1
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
		SELECT p.id::text, p.name, p.pool_type, p.protocol, p.circuit_state, p.enabled,
		       COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY l.latency_ms) FILTER (WHERE l.id IS NOT NULL), 0)::bigint,
		       CASE WHEN COUNT(l.id) = 0 THEN 100.0
		            ELSE ROUND((COUNT(l.id) FILTER (WHERE l.success = true))::numeric * 100.0 / COUNT(l.id), 1)::float8
		       END
		FROM ai_providers p
		LEFT JOIN provider_call_logs l ON l.provider_id = p.id AND l.created_at >= $1
		GROUP BY p.id, p.name, p.pool_type, p.protocol, p.circuit_state, p.enabled, p.priority
		ORDER BY p.pool_type ASC, p.priority ASC
	`, s.now().Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ProviderHealthSummary, 0)
	for rows.Next() {
		var h ProviderHealthSummary
		if err := rows.Scan(&h.ID, &h.Name, &h.PoolType, &h.Protocol, &h.CircuitState, &h.Enabled, &h.P95LatencyMs, &h.SuccessRate); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
