package text

import (
	"encoding/json"
	"strings"

	"e-commercial-box/server/backend/internal/provider"
)

func isSSEBody(body string) bool {
	trimmed := strings.TrimLeft(body, " \t\r\n")
	return strings.HasPrefix(trimmed, "event:") ||
		strings.HasPrefix(trimmed, "data:") ||
		strings.HasPrefix(trimmed, ":")
}

func extractSSEEvents(body string) ([]string, bool) {
	normalized := strings.ReplaceAll(body, "\r\n", "\n")
	blocks := strings.Split(normalized, "\n\n")
	events := make([]string, 0, len(blocks))
	done := false
	for _, block := range blocks {
		var dataLines []string
		for _, line := range strings.Split(block, "\n") {
			if strings.HasPrefix(line, "data:") {
				dataLines = append(dataLines, strings.TrimLeft(line[5:], " \t"))
			}
		}
		if len(dataLines) == 0 {
			continue
		}
		payload := strings.Join(dataLines, "\n")
		if payload == "[DONE]" {
			done = true
			continue
		}
		events = append(events, payload)
	}
	return events, done
}

func parseResponsesSSE(body string) ([]byte, error) {
	events, _ := extractSSEEvents(body)
	var completed json.RawMessage
	for _, raw := range events {
		var ev struct {
			Type     string          `json:"type"`
			Response json.RawMessage `json:"response"`
			Error    *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(raw), &ev) != nil {
			continue
		}
		if ev.Type == "error" || ev.Type == "response.failed" || ev.Type == "response.incomplete" {
			msg := "responses stream failed"
			if ev.Error != nil && ev.Error.Message != "" {
				msg = ev.Error.Message
			}
			return nil, provider.NewUpstreamError(provider.CodeUpstreamError, 0, msg, true)
		}
		if ev.Type == "response.completed" && len(ev.Response) > 0 {
			completed = ev.Response
		}
	}
	if len(completed) == 0 {
		return nil, provider.NewUpstreamError(provider.CodeRequestTimeout, 0, "responses stream interrupted before completion", true)
	}
	return completed, nil
}
