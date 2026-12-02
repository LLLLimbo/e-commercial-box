package router

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"e-commercial-box/server/backend/internal/provider"
)

// UncertainResultError indicates an upstream image call timed out or became uncertain after dispatch.
// Callers must preserve UpstreamTaskID and ProviderID for status polling instead of switching providers.
type UncertainResultError struct {
	ProviderID   string
	UpstreamTask *provider.UpstreamTask
	Err          error
}

func (e *UncertainResultError) Error() string {
	return fmt.Sprintf("uncertain upstream outcome (provider=%s): %v", e.ProviderID, e.Err)
}

func (e *UncertainResultError) Unwrap() error { return e.Err }

// Gateway orchestrates multi-upstream weighted routing, AES-GCM key decryption, failover, and circuit breaking.
type Gateway struct {
	store      Store
	aesKey     []byte
	httpClient *http.Client
	circuit    *circuitCoordinator
}

// NewGateway constructs a multi-upstream Gateway.
func NewGateway(store Store, aesKey []byte, cfg CircuitConfig, httpClient *http.Client, nowFn func() time.Time) *Gateway {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 180 * time.Second}
	}
	return &Gateway{
		store:      store,
		aesKey:     aesKey,
		httpClient: httpClient,
		circuit:    newCircuitCoordinator(store, cfg, nowFn),
	}
}

func applyTextNodeDefaults(req provider.TextRequest, node ProviderNode) provider.TextRequest {
	if req.Model == "" {
		req.Model = node.ModelID
	}
	if req.StructuredOutputMode == "" {
		if m, _ := node.ExtraConfig["structuredOutputMode"].(string); m != "" {
			req.StructuredOutputMode = m
		}
	}
	if len(req.ExtraConfig) == 0 {
		req.ExtraConfig = node.ExtraConfig
	}
	return req
}

func applyImageNodeDefaults(req provider.ImageRequest, node ProviderNode) provider.ImageRequest {
	if req.Model == "" {
		req.Model = node.ModelID
	}
	if len(req.ExtraConfig) == 0 {
		req.ExtraConfig = node.ExtraConfig
	}
	return req
}

func buildCallLog(providerID string, runID *string, stage string, taskID *string, err error, status int, latency int) CallLog {
	log := CallLog{
		ProviderID:     providerID,
		RunID:          runID,
		Stage:          stage,
		UpstreamTaskID: taskID,
		Success:        err == nil,
		LatencyMs:      latency,
	}
	if status > 0 {
		s := status
		log.HTTPStatus = &s
	}
	if err != nil {
		code := provider.CodeUpstreamError
		var ue *provider.UpstreamError
		if errors.As(err, &ue) {
			if ue.Code != "" {
				code = ue.Code
			}
			if ue.HTTPStatus > 0 {
				s := ue.HTTPStatus
				log.HTTPStatus = &s
			}
		}
		log.ErrorCode = &code
	}
	return log
}
