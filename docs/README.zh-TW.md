# Codex Candy Eval Desktop

[English](../README.md) · **繁體中文** · [简体中文](README.zh-CN.md)

[![Windows CI](https://github.com/M24VC/codex-candy-eval-desktop/actions/workflows/windows-ci.yml/badge.svg)](https://github.com/M24VC/codex-candy-eval-desktop/actions/workflows/windows-ci.yml)
[![MIT License](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)

在 Windows 上用自己的 **Base URL**、**API Key** 和模型 ID 執行 Codex 評測。桌面儀表板會顯示答題正確率、模型歸因圖表，以及模型生成的 HTML 或 SVG。

## 評測結果圖表

以下是桌面版以模擬 API 執行測試的實際畫面。數值僅供介面示範。

### 糖果題作答分布

顯示答對、答錯與請求失敗次數。這組範例中，5 次有效回答有 3 次答對，正確率為 60%。

![糖果題儀表板，5 次有效回答中有 3 次答對，正確率為 60%](images/dashboard.png)

### 指紋檢測歸因機率

有效採樣達 3 題時，圖表會標出參考庫中前四名候選模型的機率。

![指紋檢測儀表板，顯示有效題數、判定和候選模型的歸因機率](images/fingerprint-dashboard.png)

## 評測項目

| 測試 | 結果 |
| --- | --- |
| 糖果題 | 每次執行 1 至 10 輪，顯示正確率、作答分布及原始回答。 |
| 指紋檢測 | 並行送出三道挑戰，使用內建 84 模型參考庫與過渡序列重排。完整採樣時顯示前四名候選模型的歸因機率；指紋頁可直接更新官方參考庫。 |
| 畫鵜鶘 | 可選原版或多合一版，完成後直接在結果下方預覽 HTML 或 SVG。預覽支援 CSS 與 SVG 動畫，停用模型生成的 JavaScript。 |

## 快速開始

需要 Windows x64、[Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)、[Go 1.24 或更新版本](https://go.dev/dl/)，以及相容 OpenAI Responses API 的供應商。

```powershell
git clone https://github.com/M24VC/codex-candy-eval-desktop.git
Set-Location codex-candy-eval-desktop
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
New-Item -ItemType Directory -Force dist | Out-Null
go build -trimpath -ldflags '-s -w -H=windowsgui' -o dist/CodexCandyEval-InlinePreview.exe ./cmd/candy-eval
```

1. 雙擊產生的 `dist/CodexCandyEval-InlinePreview.exe`。左側的 **介面語言**可切換英文、繁體中文和簡體中文。首次開啟時會依 Windows 語系選擇，之後會獨立記住語言設定。
2. 填入 **Base URL** 與 **API Key**。Base URL 可使用 `https://api.example.com`、`https://api.example.com/v1` 或完整的 `/responses` 端點。只填網域時會使用 `/v1/responses`。
3. 手動填入模型 ID，或用 **讀取模型**查詢供應商支援的模型，再選擇測試並按 **開始測試**。

**標準 Responses API** 是預設模式。供應商支援 **Codex Responses Lite** 時，可切換到該模式以送出與原插件相同的 Codex 上下文。測試會使用供應商額度。SIWC 檢測需要 CPA 的 Codex OAuth 綁定與選路，可在原插件使用。

### 本機設定

**記住 API 設定**預設開啟。程式使用目前 Windows 帳戶加密 Base URL、API Key、模型 ID 與請求模式，儲存在 `%LOCALAPPDATA%\CodexCandyEval\api-settings.dat`。取消勾選會清除已儲存的連線資料。遇到 HTTP 401 時，請先確認 Base URL 和金鑰由同一供應商提供。

### 指紋參考庫更新

程式內建 2026-12-18 的 Dubias 參考庫與新版短名單重排。切到 **指紋檢測** 後，按 **更新參考庫** 可向 Dubias 官方來源檢查更新；下載後會驗證資料結構、SHA-256、模型清單與校準參數，再存到 `%LOCALAPPDATA%\CodexCandyEval\fingerprint-data.bin`。離線時仍使用內建版本，更新過程不會送出 API Key 或 Base URL。

## 開發與回報

- `cmd/candy-eval` 是 Windows 桌面程式與儀表板。
- `internal/eval` 處理 Responses API、測試題組及評分。
- `internal/fingerprint` 包含指紋歸因演算法與參考資料。

變更前後可用 `go test ./...` 與 `go vet ./...` 檢查。開發流程見 [貢獻指南](../CONTRIBUTING.md)。一般問題請用 [Issues](https://github.com/M24VC/codex-candy-eval-desktop/issues/new/choose)，安全問題請走 [私人通報](../SECURITY.md)。

## 來源與授權

題組、評分和桌面版改作基於 [haowang02/cpa-plugin-codex-candy-eval](https://github.com/haowang02/cpa-plugin-codex-candy-eval/tree/33d580559423cb0f2a6cf35bc2f3e0b1b5863416)，指紋演算法與資料源自 [Ikaleio/dubias](https://github.com/Ikaleio/dubias/tree/9db0f219503bbad738f98d26624992486e47108a)。授權和原始版權聲明見 [MIT License](../LICENSE) 及 [指紋資料授權](../internal/fingerprint/data/LICENSE)。
