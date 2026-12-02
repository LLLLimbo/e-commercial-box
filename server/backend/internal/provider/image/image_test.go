package image

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

func TestValidate3x4Strict(t *testing.T) {
	if size, err := Validate3x4(domain.ProtocolOpenAIImages, "gpt-image-2", "auto", nil, true); err != nil || size != "1152x1536" {
		t.Fatalf("expected 1152x1536 for gpt-image-2, got size=%s err=%v", size, err)
	}
	if _, err := Validate3x4(domain.ProtocolOpenAIImages, "gpt-image-2", "1024x1024", nil, false); err == nil {
		t.Fatalf("expected 1:1 size to be rejected")
	}
	if _, err := Validate3x4(domain.ProtocolOpenAIImages, "dall-e-3", "auto", nil, false); err == nil {
		t.Fatalf("expected unconfirmed model to be rejected")
	}
	if _, err := Validate3x4(domain.ProtocolEvolinkTasks, "gpt-image-2.5-flare", "3:4", nil, true); err != nil {
		t.Fatalf("expected gpt-image-2.5-flare to support 3:4 with refs: %v", err)
	}
	if _, err := Validate3x4(domain.ProtocolEvolinkTasks, "gpt-image-1.5", "3:4", nil, true); err == nil {
		t.Fatalf("expected gpt-image-1.5 (no 3:4 in catalog) to be rejected")
	}
}

func TestAllFourImageProtocols(t *testing.T) {
	pngB64 := base64.StdEncoding.EncodeToString([]byte{0x89, 0x50, 0x4E, 0x47})
	ref := provider.ImageInput{Bytes: []byte{0x89, 0x50, 0x4E, 0x47}, MimeType: "image/png"}

	t.Run("gemini_native_and_proxy", func(t *testing.T) {
		for _, proto := range []domain.ProviderProtocol{domain.ProtocolGeminiNative, domain.ProtocolGeminiProxy} {
			var gotPath string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"candidates":[{"finishReason":"STOP","content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"` + pngB64 + `"}}]}}]}`))
			}))
			ad, err := NewAdapter(proto, srv.URL, "sk", srv.Client())
			if err != nil {
				t.Fatal(err)
			}
			resp, err := ad.GenerateImage(context.Background(), provider.ImageRequest{
				Model: "gemini-3-pro-image", Prompt: "poster", AspectRatio: "3:4", ReferenceImages: []provider.ImageInput{ref},
			})
			srv.Close()
			if err != nil || resp.B64JSON != pngB64 {
				t.Fatalf("%s failed: resp=%+v err=%v", proto, resp, err)
			}
			if proto == domain.ProtocolGeminiProxy && gotPath != "/google/v1beta/models/gemini-3-pro-image:generateContent" {
				t.Fatalf("unexpected proxy path %s", gotPath)
			}
		}
	})

	t.Run("openai_images_generations_and_edits", func(t *testing.T) {
		var lastPath, lastCT string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			lastPath = r.URL.Path
			lastCT = r.Header.Get("Content-Type")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"b64_json":"` + pngB64 + `"}]}`))
		}))
		defer srv.Close()
		ad, _ := NewAdapter(domain.ProtocolOpenAIImages, srv.URL, "sk", srv.Client())
		// Without refs -> /v1/images/generations
		if _, err := ad.GenerateImage(context.Background(), provider.ImageRequest{Model: "gpt-image-2", Prompt: "p", AspectRatio: "3:4"}); err != nil {
			t.Fatal(err)
		}
		if lastPath != "/v1/images/generations" {
			t.Fatalf("expected generations path, got %s", lastPath)
		}
		// With refs -> /v1/images/edits multipart
		if _, err := ad.GenerateImage(context.Background(), provider.ImageRequest{Model: "gpt-image-2", Prompt: "p", AspectRatio: "3:4", ReferenceImages: []provider.ImageInput{ref}}); err != nil {
			t.Fatal(err)
		}
		if lastPath != "/v1/images/edits" || lastCT[:19] != "multipart/form-data" {
			t.Fatalf("expected multipart edits, got path=%s ct=%s", lastPath, lastCT)
		}
	})

	t.Run("evolink_tasks_async_and_resume_no_resubmit", func(t *testing.T) {
		var postCount, getCount atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/upload":
				_, _ = w.Write([]byte(`{"success":true,"data":{"file_url":"https://cdn.example/ref.png"}}`))
			case "/v1/images/generations":
				postCount.Add(1)
				_, _ = w.Write([]byte(`{"id":"task-123"}`))
			case "/v1/tasks/task-123":
				n := getCount.Add(1)
				if n == 1 {
					_, _ = w.Write([]byte(`{"id":"task-123","status":"processing"}`))
					return
				}
				_, _ = w.Write([]byte(`{"id":"task-123","status":"completed","results":["https://cdn.example/out.png"]}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		ad, _ := NewAdapter(domain.ProtocolEvolinkTasks, srv.URL, "sk", srv.Client())
		var savedTask provider.UpstreamTask
		resp, err := ad.GenerateImage(context.Background(), provider.ImageRequest{
			Model:           "gpt-image-2.5-flare",
			Prompt:          "poster",
			AspectRatio:     "3:4",
			ReferenceImages: []provider.ImageInput{ref},
			PollInterval:    10 * time.Millisecond,
			ExtraConfig:     map[string]any{"upload_url": srv.URL + "/upload"},
			OnUpstreamTask: func(ut provider.UpstreamTask) error {
				savedTask = ut
				return nil
			},
		})
		if err != nil || resp.URL != "https://cdn.example/out.png" || savedTask.ID != "task-123" {
			t.Fatalf("evolink submit/poll failed: resp=%+v task=%+v err=%v", resp, savedTask, err)
		}
		if postCount.Load() != 1 || getCount.Load() != 2 {
			t.Fatalf("expected 1 POST and 2 GETs, got post=%d get=%d", postCount.Load(), getCount.Load())
		}

		// Resume with existing UpstreamTask must NOT re-POST!
		_, err = ad.GenerateImage(context.Background(), provider.ImageRequest{
			Model:        "gpt-image-2.5-flare",
			Prompt:       "poster",
			AspectRatio:  "3:4",
			PollInterval: 10 * time.Millisecond,
			UpstreamTask: &provider.UpstreamTask{Protocol: "evolink_tasks", ID: "task-123", Status: "pending"},
		})
		if err != nil || postCount.Load() != 1 {
			t.Fatalf("resume must not re-POST, postCount=%d err=%v", postCount.Load(), err)
		}
	})
}

func TestEvolinkTimeoutPreservesTaskAndMarksUncertain(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/images/generations" {
			_, _ = w.Write([]byte(`{"id":"task-slow"}`))
			return
		}
		var body = map[string]any{"id": "task-slow", "status": "processing"}
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer srv.Close()

	ad, _ := NewAdapter(domain.ProtocolEvolinkTasks, srv.URL, "sk", srv.Client())
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	_, err := ad.GenerateImage(ctx, provider.ImageRequest{
		Model:        "gpt-image-2.5-flare",
		Prompt:       "poster",
		AspectRatio:  "3:4",
		PollInterval: 30 * time.Millisecond,
	})
	if !provider.IsUncertainTimeout(err) || provider.IsFailoverEligible(err) {
		t.Fatalf("expected uncertain non-failover error, got %v", err)
	}
}
