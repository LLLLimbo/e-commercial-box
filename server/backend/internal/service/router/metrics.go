package router

import (
	"math"
	"slices"
	"time"
)

func (c *circuitCoordinator) appendSampleLocked(providerID string, sample callSample, now time.Time) {
	cutoff := now.Add(-metricsRetentionWindow)
	list := append(c.samples[providerID], sample)
	trimIdx := 0
	for trimIdx < len(list) && list[trimIdx].at.Before(cutoff) {
		trimIdx++
	}
	if trimIdx > 0 {
		list = append([]callSample(nil), list[trimIdx:]...)
	}
	if len(list) > maxSamplesPerProvider {
		list = append([]callSample(nil), list[len(list)-maxSamplesPerProvider:]...)
	}
	c.samples[providerID] = list
}

func (c *circuitCoordinator) windowCountsLocked(providerID string, since time.Time) (total, failures int) {
	for _, s := range c.samples[providerID] {
		if !s.at.Before(since) {
			total++
			if !s.success {
				failures++
			}
		}
	}
	return total, failures
}

func (c *circuitCoordinator) health24h(providerID string) ProviderHealthMetrics {
	now := c.nowFn().UTC()
	cutoff := now.Add(-metricsRetentionWindow)

	c.mu.Lock()
	list := c.samples[providerID]
	latencies := make([]int, 0, len(list))
	total, okCount := 0, 0
	for _, s := range list {
		if !s.at.Before(cutoff) {
			total++
			if s.success {
				okCount++
			}
			latencies = append(latencies, s.latencyMs)
		}
	}
	c.mu.Unlock()

	if total == 0 {
		return ProviderHealthMetrics{P95LatencyMs: 0, SuccessRate: 100.0}
	}
	slices.Sort(latencies)
	p95Idx := int(math.Ceil(0.95*float64(len(latencies)))) - 1
	if p95Idx < 0 {
		p95Idx = 0
	}
	rate := math.Round(float64(okCount)*1000.0/float64(total)) / 10.0
	return ProviderHealthMetrics{
		P95LatencyMs: int64(latencies[p95Idx]),
		SuccessRate:  rate,
	}
}
