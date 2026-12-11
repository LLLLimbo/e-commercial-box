package main

import (
	"time"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/service/router"
)

type routerMetricsAdapter struct {
	gw *router.Gateway
}

func (a routerMetricsAdapter) GetProviderCircuit(providerID string) (domain.CircuitState, *time.Time) {
	return a.gw.GetCircuitState(providerID)
}

func (a routerMetricsAdapter) ResetProviderCircuit(providerID string) {
	a.gw.ResetCircuit(providerID)
}

func (a routerMetricsAdapter) GetProviderHealth24h(providerID string) (int64, float64) {
	m := a.gw.GetProviderHealth24h(providerID)
	return m.P95LatencyMs, m.SuccessRate
}
