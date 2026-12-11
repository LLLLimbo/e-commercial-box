package admin

import (
	"context"
	"time"
)

func (s *Service) queryTrend7d(ctx context.Context, todayStart time.Time) ([]TrendPoint, error) {
	start := todayStart.AddDate(0, 0, -6)
	points := make([]TrendPoint, 7)
	indexByDate := make(map[string]int, 7)
	for i := 0; i < 7; i++ {
		d := start.AddDate(0, 0, i).Format("2006-01-02")
		points[i] = TrendPoint{Date: d}
		indexByDate[d] = i
	}

	if err := s.fillCountTrend(ctx, `
		SELECT to_char(date_trunc('day', created_at AT TIME ZONE 'UTC'), 'YYYY-MM-DD'), count(*)
		FROM users WHERE created_at >= $1 GROUP BY 1
	`, start, func(idx int, v int64) { points[idx].NewUsers = v }, indexByDate); err != nil {
		return nil, err
	}
	if err := s.fillCountTrend(ctx, `
		SELECT to_char(date_trunc('day', created_at AT TIME ZONE 'UTC'), 'YYYY-MM-DD'), COALESCE(SUM(delta_available), 0)
		FROM quota_ledger WHERE change_type = 'redeem' AND created_at >= $1 GROUP BY 1
	`, start, func(idx int, v int64) { points[idx].RedeemedQuota = v }, indexByDate); err != nil {
		return nil, err
	}
	if err := s.fillCountTrend(ctx, `
		SELECT to_char(date_trunc('day', created_at AT TIME ZONE 'UTC'), 'YYYY-MM-DD'), count(*)
		FROM project_assets WHERE kind = 'generated' AND created_at >= $1 GROUP BY 1
	`, start, func(idx int, v int64) { points[idx].SuccessImages = v }, indexByDate); err != nil {
		return nil, err
	}
	if err := s.fillCountTrend(ctx, `
		SELECT to_char(date_trunc('day', created_at AT TIME ZONE 'UTC'), 'YYYY-MM-DD'),
		       COALESCE(SUM(GREATEST(reserved_quota - deducted_quota, 0)), 0)
		FROM generation_runs WHERE status IN ('FAILED', 'PARTIAL') AND created_at >= $1 GROUP BY 1
	`, start, func(idx int, v int64) { points[idx].FailedImages = v }, indexByDate); err != nil {
		return nil, err
	}
	return points, nil
}

func (s *Service) fillCountTrend(ctx context.Context, sqlStr string, start time.Time, setFn func(int, int64), indexByDate map[string]int) error {
	rows, err := s.db.Pool().Query(ctx, sqlStr, start)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		var val int64
		if err := rows.Scan(&d, &val); err != nil {
			return err
		}
		if idx, ok := indexByDate[d]; ok {
			setFn(idx, val)
		}
	}
	return rows.Err()
}
