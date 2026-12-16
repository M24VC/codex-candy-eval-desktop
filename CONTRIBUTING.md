# 貢獻指南

歡迎回報問題、建議功能或提交程式碼。可以用繁體中文或英文討論。

## 回報問題

請用 [Issue 表單](https://github.com/M24VC/codex-candy-eval-desktop/issues/new/choose) 記錄 Windows 版本、使用的測試、重現步驟及錯誤。貼上畫面或日誌前，請遮蔽 API Key、私人端點與其他識別資訊。安全問題請使用 [私人通報](SECURITY.md)。

## 提交變更

1. Fork 儲存庫，在自己的分支修改。
2. 依 [快速開始](docs/README.zh-TW.md#快速開始) 設定 Windows x64 開發環境。Go 程式碼使用 `gofmt`。
3. 執行 `go test ./...`、`go vet ./...`，並確認 EXE 可以建置。若動到儀表板，請用測試用金鑰或本機模擬 API 試跑受影響的流程。
4. 開啟 Pull Request，附上變更理由與驗證結果。若有相關 Issue，可用 `Closes #編號` 連結。

緩存、EXE、個人設定與金鑰請留在本機。
