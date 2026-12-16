# Codex 降智測試 · Windows 桌面版

雙擊 `dist/CodexCandyEval-InlinePreview.exe`，輸入 **Base URL** 與 **API Key**，按 **開始測試**。適用於已安裝 [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/) 的 Windows x64，介面與圖表內嵌在 EXE。

- Base URL 支援 `https://api.example.com`、`https://api.example.com/v1` 和 `https://api.example.com/v1/responses`。只填網域時使用 `/v1/responses`。若供應商有指定 API 前綴，請填完整前綴。
- 預設模型為 `gpt-6.1-sol`。可以直接修改模型 ID，或按 **讀取模型** 使用供應商的 `/models` 清單。
- **標準 Responses API** 是預設模式，沿用原插件的題目與評分，使用標準請求欄位。供應商支援 Responses Lite 時，可選 **原插件 · Codex Responses Lite**，依原插件發送完整 Codex 上下文，每次約 1.4 萬輸入 Token。
- **糖果題** 支援 1 至 10 次，顯示答對次數、原始回答、耗時及 Token。**指紋檢測**並行送出三道題，按原插件參考庫歸因。**畫鵜鶘**提供原版和多合一版，生成的 HTML 或 SVG 會自動顯示在結果下方。預覽支援 SVG 和 CSS 動畫，生成的 JavaScript 維持停用。
- **記住 API 設定**預設開啟。填好連線資料，按 **開始測試**或 **讀取模型**即可儲存 Base URL、API Key、模型 ID 和請求模式。下次開啟時會自動載入，金鑰欄會顯示「已儲存金鑰」。設定由目前的 Windows 帳戶加密，存放在 `%LOCALAPPDATA%\CodexCandyEval\api-settings.dat`。取消勾選會清除已儲存的連線資料。
- API Key 可直接貼上，也可保留開頭的 `Bearer`。若收到 HTTP 401，請確認 Base URL 和完整金鑰來自同一個服務，以及金鑰仍有效。測試使用所填 API 的額度。
- SIWC 檢測依賴 CPA 的 Codex OAuth 綁定與選路，請在 CPA 管理介面使用該功能。
- 結果概覽顯示糖果題作答分布，或指紋檢測的前四名候選模型歸因機率。按 **原始明細** 可查看回答及數字序列。

## 建置

在 Windows 使用 Go 1.24 或更新版本。

```powershell
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
New-Item -ItemType Directory -Force dist | Out-Null
go build -trimpath -ldflags '-s -w -H=windowsgui' -o dist/CodexCandyEval-InlinePreview.exe ./cmd/candy-eval
go test ./...
```

測試題組、評分邏輯和指紋資料來源為 [cpa-plugin-codex-candy-eval](https://github.com/haowang02/cpa-plugin-codex-candy-eval/tree/33d580559423cb0f2a6cf35bc2f3e0b1b5863416)。相關授權見 `LICENSE` 與 `internal/fingerprint/data/LICENSE`。
