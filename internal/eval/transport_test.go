package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"cpa-codex-candy-eval/internal/locale"
)

const testKey = "local-fixture-key"

func TestStandaloneResponses(t *testing.T) {
	for _, lite := range []bool{false, true} {
		t.Run(fmt.Sprintf("lite=%v", lite), func(t *testing.T) {
			var attempts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
				if request.Header.Get("Authorization") != "Bearer "+testKey {
					t.Error("missing API key header")
				}
				if request.URL.Path == "/gateway/v1/models" && request.Method == http.MethodGet {
					fmt.Fprint(response, `{"data":[{"id":"fixture-model"}]}`)
					return
				}
				if request.URL.Path != "/gateway/v1/responses" || request.Method != http.MethodPost {
					t.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
				}
				var body struct {
					Model  string
					Input  json.RawMessage
					Stream bool
				}
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body.Model != "fixture-model" || !body.Stream || !strings.Contains(string(body.Input), "苹果味") {
					t.Error("missing evaluation prompt or model")
				}
				if (request.Header.Get("X-Openai-Internal-Codex-Responses-Lite") == "true") != lite {
					t.Error("unexpected Codex request mode")
				}
				if attempts.Add(1) == 1 {
					response.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprint(response, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"答案是 21。\"}\n\n")
					fmt.Fprint(response, "data: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":40,\"output_tokens\":8}}}\n\n")
					return
				}
				fmt.Fprint(response, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"答案是 121。"}]}]}`)
			}))
			defer server.Close()
			base := server.URL + "/gateway/v1/responses"
			pastedKey := "  bEaReR  " + testKey + "\r\n"
			models, err := Models(t.Context(), base, pastedKey)
			if err != nil || len(models) != 1 || models[0] != "fixture-model" {
				t.Fatalf("models = %v, error = %v", models, err)
			}
			result, err := Run(t.Context(), Config{Base: base, Key: pastedKey, Model: models[0], Runs: 2, Lite: lite}, func(locale.Text) {})
			if err != nil || !strings.Contains(result.Text.In(locale.Traditional), "答對 1 / 有效回答 2") || !strings.Contains(result.Details.In(locale.Traditional), "輸入 40") || attempts.Load() != 2 {
				t.Fatalf("result = %q, error = %v, requests = %d", result.Text, err, attempts.Load())
			}
			if len(result.Bars) != 3 || result.Bars[0].Fraction != 0.5 || result.Bars[1].Fraction != 0.5 || result.Bars[2].Fraction != 0 {
				t.Fatalf("unexpected chart data: %+v", result.Bars)
			}
			if result.Headline.In(locale.English) != "1 correct / 2 valid" || result.Headline.In(locale.Simplified) != "答对 1 / 有效回答 2" ||
				result.Bars[0].Label.In(locale.English) != "Correct" || !strings.Contains(result.Details.In(locale.English), "答案是 21。") {
				t.Fatalf("localized chart or original answer mismatch: %q, %+v", result.Headline, result.Bars)
			}
		})
	}
}

func TestPelicanAndAuthorizationError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer "+testKey {
			response.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(response).Encode(map[string]any{"error": map[string]string{"message": request.Header.Get("Authorization")}})
			return
		}
		fmt.Fprint(response, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"<svg viewBox=\"0 0 50 50\"></svg>"}]}]}`)
	}))
	defer server.Close()
	config := Config{Base: server.URL, Key: testKey, Model: "fixture-model", Test: PelicanCombined}
	result, err := Run(t.Context(), config, func(locale.Text) {})
	if err != nil || !strings.Contains(result.Page, "<svg") {
		t.Fatalf("pelican result = %q, error = %v", result.Page, err)
	}
	config.Key = "invalid-secret"
	result, err = Run(t.Context(), config, func(locale.Text) {})
	if err == nil || !strings.Contains(err.Error(), "HTTP 401 · POST /v1/responses") || strings.Contains(err.Error(), config.Key) {
		t.Fatalf("authorization error = %v", err)
	}
	for _, language := range []locale.Language{locale.Traditional, locale.Simplified} {
		message := locale.ErrorText(err).In(language)
		if !strings.Contains(message, "HTTP 401") || !strings.Contains(message, "請確認") && !strings.Contains(message, "请确认") || strings.Contains(message, config.Key) {
			t.Fatalf("unexpected localized authorization error for %s", language)
		}
	}
	if _, err := Models(t.Context(), server.URL, config.Key); err == nil || !strings.Contains(err.Error(), "HTTP 401 · GET /v1/models") || strings.Contains(err.Error(), config.Key) {
		t.Fatalf("model list authorization error = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Run(ctx, config, func(locale.Text) {}); err != context.Canceled {
		t.Fatalf("cancelled request error = %v", err)
	}
}
