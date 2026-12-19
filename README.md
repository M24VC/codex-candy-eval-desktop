# Codex Candy Eval Desktop

**English** · [繁體中文](docs/README.zh-TW.md) · [简体中文](docs/README.zh-CN.md)

[![Windows CI](https://github.com/M24VC/codex-candy-eval-desktop/actions/workflows/windows-ci.yml/badge.svg)](https://github.com/M24VC/codex-candy-eval-desktop/actions/workflows/windows-ci.yml)
[![MIT License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Run Codex evaluations on Windows with your own **Base URL**, **API Key**, and model ID. The desktop dashboard displays answer accuracy, model attribution, and inline previews of generated HTML or SVG.

## Results and charts

These screenshots show the desktop app running against a mock API. The values illustrate the interface.

### Candy benchmark answer breakdown

The chart shows correct answers, incorrect answers, and request failures. In this run, three of five valid answers were correct, for an accuracy of 60%.

![Candy benchmark dashboard showing three correct answers out of five and 60 percent accuracy](docs/images/dashboard.png)

### Fingerprint attribution probabilities

When all three challenges produce valid samples, the dashboard plots the four highest-probability candidates from the reference library.

![Fingerprint dashboard showing sample count, verdict, and candidate model attribution probabilities](docs/images/fingerprint-dashboard.png)

## Evaluations

| Test | Results |
| --- | --- |
| Candy benchmark | Run 1 to 10 rounds and see accuracy, an answer breakdown, and the raw responses. |
| Fingerprint detection | Run three challenges in parallel against the bundled 84-model bank. A full sample yields probabilities for the top four reference models. The fingerprint panel shows the bank build date and can download newer official data. |
| Draw a pelican | Choose the original or all-in-one prompt and preview the returned HTML or SVG below the results. The preview supports CSS and SVG animation and disables generated JavaScript. |

## Quick start

You need Windows x64, the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/), [Go 1.24 or later](https://go.dev/dl/), and an OpenAI Responses API-compatible provider.

```powershell
git clone https://github.com/M24VC/codex-candy-eval-desktop.git
Set-Location codex-candy-eval-desktop
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
New-Item -ItemType Directory -Force dist | Out-Null
go build -trimpath -ldflags '-s -w -H=windowsgui' -o dist/CodexCandyEval-InlinePreview.exe ./cmd/candy-eval
```

1. Open `dist/CodexCandyEval-InlinePreview.exe`. Use **Language** in the sidebar to switch between English, Traditional Chinese, and Simplified Chinese. The app uses your Windows locale on first launch and remembers your choice independently of the API settings.
2. Enter your **Base URL** and **API Key**. A bare host such as `https://api.example.com` uses `/v1/responses`. You can also supply a base such as `https://api.example.com/v1` or a full `/responses` endpoint.
3. Enter a model ID or click **Load models**. Choose a test and click **Start test**.

**Standard Responses API** is the default. Providers that support **Codex Responses Lite** can use that mode to send the same Codex context as the upstream plugin. Tests use your provider quota. SIWC detection is available in the upstream plugin because it depends on CPA's Codex OAuth binding and routing.

### Fingerprint bank updates

The app embeds the Dubias reference bank built on 2026-12-18 and uses the transition-aware shortlist ranker. Open **Fingerprint detection** and click **Update bank** to check the official Dubias data sources. A downloaded detector is checked against the bundle schema, SHA-256, model metadata, and calibration before it is activated. The update is saved to `%LOCALAPPDATA%\CodexCandyEval\fingerprint-data.bin`; the embedded copy remains available offline. Updating the fingerprint bank does not send your API key or Base URL.

### Local settings

**記住 API 設定** (Remember API settings) is enabled by default. The app encrypts the Base URL, API Key, model ID, and request mode under the current Windows account and saves them at `%LOCALAPPDATA%\CodexCandyEval\api-settings.dat`. Clear the checkbox to remove the saved connection data. If your provider returns HTTP 401, verify that the Base URL and key come from the same provider.

## Development and support

- `cmd/candy-eval` contains the Windows executable and dashboard.
- `internal/eval` handles Responses API requests, prompts, and scoring.
- `internal/fingerprint` contains the attribution algorithm and reference data.

Run `go test ./...` and `go vet ./...` before submitting a change. See the [contribution guide](CONTRIBUTING.md), report bugs through [Issues](https://github.com/M24VC/codex-candy-eval-desktop/issues/new/choose), and report vulnerabilities through [private disclosure](SECURITY.md).

## Credits and licensing

The prompts, scoring, and desktop port are based on [haowang02/cpa-plugin-codex-candy-eval](https://github.com/haowang02/cpa-plugin-codex-candy-eval/tree/33d580559423cb0f2a6cf35bc2f3e0b1b5863416). The fingerprint algorithm and dataset come from [Ikaleio/dubias](https://github.com/Ikaleio/dubias/tree/9db0f219503bbad738f98d26624992486e47108a). See the [MIT License](LICENSE) and the [fingerprint dataset license](internal/fingerprint/data/LICENSE) for the original notices.
