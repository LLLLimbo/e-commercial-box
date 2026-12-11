package router

import (
	"context"
	"errors"
	"net/http"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
	imgprov "e-commercial-box/server/backend/internal/provider/image"
	"e-commercial-box/server/backend/internal/secretbox"
)

// ExecuteImage routes an image generation/edit call through image_gen with anti-duplicate-charge protection.
func (g *Gateway) ExecuteImage(
	ctx context.Context,
	runID *string,
	stage string,
	preferredProviderID string,
	req provider.ImageRequest,
) (provider.ImageResponse, string, error) {
	if req.UpstreamTask != nil {
		return g.resumeImageTask(ctx, runID, stage, preferredProviderID, req)
	}
	nodes, err := g.store.ListEnabledProviders(ctx, domain.PoolTypeImageGen)
	if err != nil {
		return provider.ImageResponse{}, "", err
	}
	ordered := selectOrderedNodes(nodes, nil)
	if len(ordered) == 0 {
		return provider.ImageResponse{}, "", domain.NewError(domain.CodeServiceUnavailable, http.StatusServiceUnavailable, "no healthy image_gen providers available")
	}

	var lastErr error
	attempted := 0
	for _, node := range ordered {
		isProbe, ok := g.circuit.tryAcquire(ctx, node)
		if !ok {
			continue
		}
		attempted++
		resp, taskSeen, callErr := g.callImageNode(ctx, node, isProbe, runID, stage, req)
		if callErr == nil {
			return resp, node.ID, nil
		}
		lastErr = callErr
		if provider.IsUncertainTimeout(callErr) || taskSeen != nil {
			return provider.ImageResponse{}, node.ID, &UncertainResultError{ProviderID: node.ID, UpstreamTask: taskSeen, Err: callErr}
		}
		if !provider.IsFailoverEligible(callErr) {
			return provider.ImageResponse{}, node.ID, callErr
		}
	}
	if attempted == 0 {
		return provider.ImageResponse{}, "", domain.NewError(domain.CodeServiceUnavailable, http.StatusServiceUnavailable, "all image_gen providers are circuit-open or busy")
	}
	return provider.ImageResponse{}, "", lastErr
}

func (g *Gateway) resumeImageTask(
	ctx context.Context,
	runID *string,
	stage string,
	providerID string,
	req provider.ImageRequest,
) (provider.ImageResponse, string, error) {
	node, err := g.findResumeNode(ctx, providerID, req.UpstreamTask.Protocol)
	if err != nil {
		return provider.ImageResponse{}, providerID, err
	}
	if node == nil {
		return provider.ImageResponse{}, providerID, domain.NewError(domain.CodeServiceUnavailable, http.StatusServiceUnavailable, "original upstream provider for task not found")
	}
	resp, taskSeen, err := g.callImageNode(ctx, *node, false, runID, stage, req)
	if err != nil && (provider.IsUncertainTimeout(err) || taskSeen != nil) {
		return provider.ImageResponse{}, node.ID, &UncertainResultError{ProviderID: node.ID, UpstreamTask: taskSeen, Err: err}
	}
	return resp, node.ID, err
}

func (g *Gateway) findResumeNode(ctx context.Context, providerID, protocol string) (*ProviderNode, error) {
	if providerID != "" {
		node, err := g.store.GetProviderByID(ctx, providerID)
		if err != nil || node != nil {
			return node, err
		}
	}
	nodes, err := g.store.ListEnabledProviders(ctx, domain.PoolTypeImageGen)
	if err != nil {
		return nil, err
	}
	for i := range nodes {
		if string(nodes[i].Protocol) == protocol {
			return &nodes[i], nil
		}
	}
	return nil, nil
}

func (g *Gateway) callImageNode(
	ctx context.Context,
	node ProviderNode,
	isProbe bool,
	runID *string,
	stage string,
	req provider.ImageRequest,
) (provider.ImageResponse, *provider.UpstreamTask, error) {
	defer g.circuit.release(node.ID, isProbe)

	apiKey, err := secretbox.Decrypt(g.aesKey, node.APIKeyEncrypted)
	if err != nil {
		return provider.ImageResponse{}, req.UpstreamTask, err
	}
	adapter, err := imgprov.NewAdapter(node.Protocol, node.BaseURL, apiKey, g.httpClient)
	if err != nil {
		return provider.ImageResponse{}, req.UpstreamTask, err
	}

	nodeReq := applyImageNodeDefaults(req, node)
	capturedTask := req.UpstreamTask
	origCB := req.OnUpstreamTask
	nodeReq.OnUpstreamTask = func(ut provider.UpstreamTask) error {
		cp := ut
		capturedTask = &cp
		if origCB != nil {
			return origCB(ut)
		}
		return nil
	}

	start := g.circuit.nowFn()
	resp, callErr := adapter.GenerateImage(ctx, nodeReq)
	latency := int(g.circuit.nowFn().Sub(start).Milliseconds())

	taskID := extractTaskID(&capturedTask, resp.UpstreamTask, callErr)
	g.circuit.recordOutcome(ctx, node, isProbe, buildCallLog(node.ID, runID, stage, taskID, callErr, resp.RawStatus, latency))
	return resp, capturedTask, callErr
}

func extractTaskID(captured **provider.UpstreamTask, respTask *provider.UpstreamTask, err error) *string {
	if respTask != nil && respTask.ID != "" {
		*captured = respTask
	}
	if err != nil {
		var ue *provider.UpstreamError
		if errors.As(err, &ue) && ue.Task != nil {
			*captured = ue.Task
		}
	}
	if *captured != nil && (*captured).ID != "" {
		id := (*captured).ID
		return &id
	}
	return nil
}
