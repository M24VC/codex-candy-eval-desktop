package eval

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"unicode"

	"cpa-codex-candy-eval/internal/locale"
)

const responseLimit = 16 << 20

type credential struct {
	ID, key string
	base    *url.URL
	lite    bool
}

var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}}

func connect(base, key string, lite bool) (credential, error) {
	address, err := url.Parse(strings.TrimSpace(base))
	if err != nil || address.Hostname() == "" || (address.Scheme != "https" && address.Scheme != "http") ||
		address.User != nil || address.RawQuery != "" || address.Fragment != "" {
		return credential{}, locale.Text{"Enter a valid HTTP or HTTPS Base URL.", "請填入有效的 HTTP 或 HTTPS Base URL", "请输入有效的 HTTP 或 HTTPS Base URL"}
	}
	parts := strings.Fields(key)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		parts = parts[1:]
	}
	if len(parts) != 1 || strings.EqualFold(parts[0], "Bearer") || strings.IndexFunc(parts[0], unicode.IsControl) >= 0 {
		return credential{}, locale.Text{"Paste the full API key from your provider. The Bearer prefix is optional.", "請貼上供應商提供的完整 API Key，可保留 Bearer 前綴", "请粘贴服务商提供的完整 API Key，可保留 Bearer 前缀"}
	}
	return credential{ID: address.Host, key: parts[0], base: address, lite: lite}, nil
}

func (auth credential) endpoint(resource string) string {
	address := *auth.base
	path := strings.TrimRight(address.Path, "/")
	if path == "" {
		path = "/v1"
	}
	path = strings.TrimSuffix(path, "/responses")
	address.Path, address.RawPath = path+"/"+resource, ""
	return address.String()
}

func (auth credential) request(model, effort, instructions, prompt string) (any, http.Header) {
	if auth.lite {
		return codexTurn(auth.ID, model, effort, instructions, prompt)
	}
	body := map[string]any{"model": model, "input": prompt, "stream": true, "store": false}
	if instructions != "" {
		body["instructions"] = instructions
	}
	if effort != "" {
		body["reasoning"] = map[string]string{"effort": effort}
	}
	return body, http.Header{"Content-Type": {"application/json"}, "Accept": {"text/event-stream, application/json"}}
}

func (auth credential) send(ctx context.Context, method, resource string, body io.Reader, headers http.Header) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, auth.endpoint(resource), body)
	if err != nil {
		return nil, locale.Text{"Could not create the API request.", "無法建立 API 請求", "无法创建 API 请求"}
	}
	if headers != nil {
		request.Header = headers.Clone()
	}
	request.Header.Set("Authorization", "Bearer "+auth.key)
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, retryableError{context.Cause(ctx)}
		}
		return nil, retryableError{locale.Text{"Could not connect to the API. Check the Base URL, network, and TLS certificate.", "無法連線至 API，請檢查 Base URL、網路及 TLS 憑證", "无法连接 API，请检查 Base URL、网络和 TLS 证书"}}
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return response, nil
	}
	defer response.Body.Close()
	var payload struct {
		Error struct{ Message string } `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&payload)
	message := strings.TrimSpace(strings.ReplaceAll(payload.Error.Message, auth.key, "[API Key]"))
	if message == "" {
		message = http.StatusText(response.StatusCode)
	}
	if response.StatusCode == http.StatusUnauthorized {
		path := strings.ReplaceAll(request.URL.EscapedPath(), auth.key, "[API Key]")
		heading := fmt.Sprintf("HTTP 401 · %s %s\r\n%.350s\r\n\r\n", method, path, message)
		return nil, locale.Format(locale.Text{
			"%sCheck that the Base URL belongs to the provider that issued the key, then copy a complete, valid key from its API keys page.",
			"%s請確認 Base URL 屬於發行金鑰的服務，並從該服務的 API 金鑰頁面重新複製完整、仍有效的金鑰。",
			"%s请确认 Base URL 属于签发密钥的服务，并从该服务的 API 密钥页面重新复制完整、仍有效的密钥。",
		}, heading)
	}
	err = fmt.Errorf("HTTP %d · %.350s", response.StatusCode, message)
	if response.StatusCode == http.StatusRequestTimeout || response.StatusCode >= 500 {
		return nil, retryableError{err}
	}
	return nil, err
}

func executeResponse(ctx context.Context, auth credential, _ string, body any, headers http.Header) (responseBody, error) {
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(body); err != nil {
		return responseBody{}, err
	}
	response, err := auth.send(ctx, http.MethodPost, "responses", &encoded, headers)
	if err != nil {
		return responseBody{}, err
	}
	defer response.Body.Close()
	out, err := readResponse(io.LimitReader(response.Body, responseLimit))
	if ctx.Err() != nil {
		return out, retryableError{context.Cause(ctx)}
	}
	if err != nil {
		return out, retryableError{err}
	}
	return out, nil
}

type responseText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type responseItem struct {
	Type    string         `json:"type"`
	Content []responseText `json:"content"`
}

type responseBody struct {
	Status string          `json:"status"`
	Error  json.RawMessage `json:"error"`
	Output []responseItem  `json:"output"`
	Usage  struct {
		InputTokens         int64 `json:"input_tokens"`
		OutputTokens        int64 `json:"output_tokens"`
		OutputTokensDetails struct {
			ReasoningTokens int64 `json:"reasoning_tokens"`
		} `json:"output_tokens_details"`
	} `json:"usage"`
}

func (out responseBody) completed() bool {
	return out.Status == "completed" && (len(out.Error) == 0 || string(out.Error) == "null")
}

func (out responseBody) tokenUsage() usage {
	return usage{out.Usage.InputTokens, out.Usage.OutputTokens, out.Usage.OutputTokensDetails.ReasoningTokens}
}

func readResponse(reader io.Reader) (out responseBody, err error) {
	buffer := bufio.NewReader(reader)
	for prefix, peekErr := buffer.Peek(1); peekErr == nil; prefix, peekErr = buffer.Peek(1) {
		switch prefix[0] {
		case ' ', '\r', '\n', '\t':
			_, _ = buffer.ReadByte()
			continue
		case '{':
			err = json.NewDecoder(buffer).Decode(&out)
			return
		}
		break
	}
	var items []responseItem
	var deltas strings.Builder
	scanner := bufio.NewScanner(buffer)
	scanner.Buffer(make([]byte, 8192), responseLimit)
	for scanner.Scan() {
		data, ok := bytes.CutPrefix(bytes.TrimSpace(scanner.Bytes()), []byte("data:"))
		if !ok {
			continue
		}
		var event struct {
			Type     string          `json:"type"`
			Response json.RawMessage `json:"response"`
			Item     responseItem    `json:"item"`
			Delta    string          `json:"delta"`
		}
		if json.Unmarshal(data, &event) != nil {
			continue
		}
		switch event.Type {
		case "response.output_item.done":
			items = append(items, event.Item)
		case "response.output_text.delta":
			deltas.WriteString(event.Delta)
		case "response.completed", "response.incomplete", "response.failed":
			if len(event.Response) == 0 || event.Response[0] != '{' || json.Unmarshal(event.Response, &out) != nil {
				return out, locale.Text{"The model returned an invalid completion event.", "模型傳回了無效的完成事件", "模型返回了无效的完成事件"}
			}
			status := strings.TrimPrefix(event.Type, "response.")
			if out.Status != "" && out.Status != status {
				return out, locale.Text{"The completion event did not match the response status.", "模型完成事件與回應狀態不一致", "模型完成事件与响应状态不一致"}
			}
			out.Status = status
			if len(out.Output) == 0 {
				out.Output = items
			}
			if len(out.Output) == 0 && deltas.Len() > 0 {
				out.Output = []responseItem{{Type: "message", Content: []responseText{{Type: "output_text", Text: deltas.String()}}}}
			}
			return out, nil
		case "error":
			return out, locale.Format(locale.Text{"Model stream error: %.350s", "模型串流錯誤：%.350s", "模型流式响应错误：%.350s"}, bytes.TrimSpace(data))
		}
	}
	if err := scanner.Err(); err != nil {
		return out, err
	}
	return out, locale.Text{"The model response stream ended before completion.", "模型回應串流在完成前中斷", "模型响应流在完成前中断"}
}

func Models(ctx context.Context, base, key string) ([]string, error) {
	auth, err := connect(base, key, false)
	if err != nil {
		return nil, err
	}
	response, err := auth.send(ctx, http.MethodGet, "models", nil, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	var list struct {
		Data []struct{ ID string } `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, responseLimit)).Decode(&list) != nil {
		return nil, locale.Text{"Could not read the model list. Enter a model ID manually.", "無法讀取模型清單，請手動填入模型 ID", "无法读取模型列表，请手动输入模型 ID"}
	}
	var models []string
	for _, model := range list.Data {
		if validModelName(model.ID, true) {
			models = append(models, model.ID)
		}
	}
	sort.Strings(models)
	return models, nil
}

func mustDecode[T any](data []byte) T {
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		panic(err)
	}
	return value
}
