package text

import (
	"encoding/json"
	"fmt"
	"strings"

	"e-commercial-box/server/backend/internal/provider"
)

func parseChatSSE(body string) (string, string, string, provider.Usage, error) {
	events, done := extractSSEEvents(body)
	var sb strings.Builder
	var finish, model string
	var usage provider.Usage
	for _, raw := range events {
		var ev struct {
			Model   string `json:"model"`
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				TotalTokens      int `json:"total_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(raw), &ev) != nil {
			continue
		}
		if ev.Model != "" {
			model = ev.Model
		}
		if len(ev.Choices) > 0 {
			sb.WriteString(ev.Choices[0].Delta.Content)
			if ev.Choices[0].FinishReason != "" {
				finish = ev.Choices[0].FinishReason
			}
		}
		if ev.Usage != nil {
			usage = provider.Usage{PromptTokens: ev.Usage.PromptTokens, CompletionTokens: ev.Usage.CompletionTokens, TotalTokens: ev.Usage.TotalTokens}
		}
	}
	if !done || finish == "" {
		return "", "", "", usage, provider.NewUpstreamError(provider.CodeRequestTimeout, 0, "chat stream interrupted", true)
	}
	if finish == "content_filter" {
		return "", "", "", usage, provider.NewUpstreamError(provider.CodeContentRefusal, 0, "content refused by filter", false)
	}
	return sb.String(), finish, model, usage, nil
}

func parseAnthropicSSE(body string) ([]byte, error) {
	events, _ := extractSSEEvents(body)
	var msg map[string]any
	blocks := make([]map[string]any, 0)
	stop := false
	for _, raw := range events {
		var ev map[string]any
		if json.Unmarshal([]byte(raw), &ev) != nil {
			continue
		}
		switch evType, _ := ev["type"].(string); evType {
		case "message_start":
			msg, _ = ev["message"].(map[string]any)
		case "content_block_start":
			idx := int(numVal(ev["index"]))
			for len(blocks) <= idx {
				blocks = append(blocks, map[string]any{})
			}
			if cb, ok := ev["content_block"].(map[string]any); ok {
				blocks[idx] = cb
			}
		case "content_block_delta":
			idx := int(numVal(ev["index"]))
			if d, ok := ev["delta"].(map[string]any); ok && idx < len(blocks) {
				if txt, _ := d["text"].(string); txt != "" {
					prev, _ := blocks[idx]["text"].(string)
					blocks[idx]["text"] = prev + txt
				}
			}
		case "message_delta":
			if d, ok := ev["delta"].(map[string]any); ok && msg != nil {
				for k, v := range d {
					msg[k] = v
				}
			}
		case "message_stop":
			stop = true
		}
	}
	if !stop || msg == nil {
		return nil, provider.NewUpstreamError(provider.CodeRequestTimeout, 0, "anthropic stream interrupted", true)
	}
	msg["content"] = blocks
	out, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal anthropic sse: %w", err)
	}
	return out, nil
}

func numVal(v any) float64 {
	f, _ := v.(float64)
	return f
}
