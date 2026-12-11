package router

import (
	"context"
	"net/http"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
	txtprov "e-commercial-box/server/backend/internal/provider/text"
	"e-commercial-box/server/backend/internal/secretbox"
)

// ExecuteText routes a structured text/vision call through the llm_vision pool with automatic failover.
func (g *Gateway) ExecuteText(
	ctx context.Context,
	runID *string,
	stage string,
	req provider.TextRequest,
	dst any,
	validate func() error,
) (provider.TextResponse, error) {
	nodes, err := g.store.ListEnabledProviders(ctx, domain.PoolTypeLLMVision)
	if err != nil {
		return provider.TextResponse{}, err
	}
	ordered := selectOrderedNodes(nodes, nil)
	if len(ordered) == 0 {
		return provider.TextResponse{}, domain.NewError(domain.CodeServiceUnavailable, http.StatusServiceUnavailable, "no healthy llm_vision providers available")
	}

	var lastErr error
	attempted := 0
	for _, node := range ordered {
		isProbe, ok := g.circuit.tryAcquire(ctx, node)
		if !ok {
			continue
		}
		attempted++
		resp, callErr := g.callTextNode(ctx, node, isProbe, runID, stage, req, dst, validate)
		if callErr == nil {
			return resp, nil
		}
		lastErr = callErr
		if !provider.IsFailoverEligible(callErr) {
			return provider.TextResponse{}, callErr
		}
	}
	if attempted == 0 {
		return provider.TextResponse{}, domain.NewError(domain.CodeServiceUnavailable, http.StatusServiceUnavailable, "all llm_vision providers are circuit-open or busy")
	}
	return provider.TextResponse{}, lastErr
}

func (g *Gateway) callTextNode(
	ctx context.Context,
	node ProviderNode,
	isProbe bool,
	runID *string,
	stage string,
	req provider.TextRequest,
	dst any,
	validate func() error,
) (provider.TextResponse, error) {
	defer g.circuit.release(node.ID, isProbe)

	apiKey, err := secretbox.Decrypt(g.aesKey, node.APIKeyEncrypted)
	if err != nil {
		return provider.TextResponse{}, err
	}
	adapter, err := txtprov.NewAdapter(node.Protocol, node.BaseURL, apiKey, g.httpClient)
	if err != nil {
		return provider.TextResponse{}, err
	}
	nodeReq := applyTextNodeDefaults(req, node)
	start := g.circuit.nowFn()
	resp, callErr := txtprov.GenerateStructured(ctx, adapter, nodeReq, dst, validate)
	latency := int(g.circuit.nowFn().Sub(start).Milliseconds())

	g.circuit.recordOutcome(ctx, node, isProbe, buildCallLog(node.ID, runID, stage, nil, callErr, resp.RawStatus, latency))
	return resp, callErr
}
