# Codex Candy Eval Desktop

[English](../README.md) · [繁體中文](README.zh-TW.md) · **简体中文**

[![Windows CI](https://github.com/M24VC/codex-candy-eval-desktop/actions/workflows/windows-ci.yml/badge.svg)](https://github.com/M24VC/codex-candy-eval-desktop/actions/workflows/windows-ci.yml)
[![MIT License](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)

在 Windows 上使用自己的 **Base URL**、**API Key** 和模型 ID 运行 Codex 评测。桌面仪表板可显示答题正确率、模型归因图表，以及模型生成的 HTML 或 SVG。

## 评测结果图表

下列截图来自桌面版使用模拟 API 的测试，数值仅用于演示界面。

### 糖果题答题分布

图表显示答对、答错与请求失败次数。示例中 5 次有效回答有 3 次答对，正确率为 60%。

![糖果题仪表板，5 次有效回答中有 3 次答对，正确率为 60%](images/dashboard.png)

### 指纹检测归因概率

取得 3 份有效样本时，图表显示参考库中概率最高的四个候选模型。

![指纹检测仪表板，显示有效样本数、判定和候选模型的归因概率](images/fingerprint-dashboard.png)

## 评测项目

| 测试 | 结果 |
| --- | --- |
| 糖果题 | 每次运行 1 至 10 轮，显示正确率、答题分布及原始回答。 |
| 指纹检测 | 并行发送三道挑战，使用内置 84 模型参考库与过渡序列重排。完整采样时显示前四个候选模型的归因概率；指纹页可直接更新官方参考库。 |
| 画鹈鹕 | 提供原版与多合一版，完成后在结果下方预览 HTML 或 SVG。预览支持 CSS 和 SVG 动画，停用模型生成的 JavaScript。 |

## 快速开始

需要 Windows x64、[Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)、[Go 1.24 或更新版本](https://go.dev/dl/)，以及兼容 OpenAI Responses API 的服务商。

```powershell
git clone https://github.com/M24VC/codex-candy-eval-desktop.git
Set-Location codex-candy-eval-desktop
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
New-Item -ItemType Directory -Force dist | Out-Null
go build -trimpath -ldflags '-s -w -H=windowsgui' -o dist/CodexCandyEval-InlinePreview.exe ./cmd/candy-eval
```

1. 双击生成的 `dist/CodexCandyEval-InlinePreview.exe`。左侧的 **界面语言**可切换英文、繁体中文和简体中文。首次启动时会根据 Windows 语言环境选择，之后会单独记住语言设置。
2. 填写 **Base URL** 和 **API Key**。Base URL 可以是 `https://api.example.com`、`https://api.example.com/v1` 或完整的 `/responses` 端点。仅填写域名时，程序使用 `/v1/responses`。
3. 手动输入模型 ID，也可以点击 **读取模型**获取列表。选好测试后点击 **开始测试**。

默认使用 **标准 Responses API**。服务商支持时，可以切换至 **Codex Responses Lite**，发送与原插件相同的 Codex 上下文。测试会使用服务商的额度。SIWC 检测需要 CPA 的 Codex OAuth 绑定与路由，可在原插件中使用。

### 本地设置

**记住 API 设置**默认开启。程序使用当前 Windows 账户加密 Base URL、API Key、模型 ID 与请求模式，并保存在 `%LOCALAPPDATA%\CodexCandyEval\api-settings.dat`。取消勾选可清除已保存的连接信息。遇到 HTTP 401 时，请确认 Base URL 和密钥由同一家服务商提供。

### 指纹参考库更新

程序内置 2026-12-18 的 Dubias 参考库与新版短名单重排。切换到 **指纹检测** 后，点击 **更新参考库** 可向 Dubias 官方来源检查更新；下载后会验证数据结构、SHA-256、模型列表与校准参数，再保存到 `%LOCALAPPDATA%\CodexCandyEval\fingerprint-data.bin`。离线时仍使用内置版本，更新过程不会发送 API Key 或 Base URL。

## 开发与反馈

- `cmd/candy-eval` 包含 Windows 桌面程序和仪表板。
- `internal/eval` 实现 Responses API 请求、题组和评分。
- `internal/fingerprint` 包含指纹归因算法和参考数据。

提交变更前可运行 `go test ./...` 和 `go vet ./...`。开发流程见[贡献指南](../CONTRIBUTING.md)。一般问题请通过 [Issues](https://github.com/M24VC/codex-candy-eval-desktop/issues/new/choose) 提交，安全问题请使用[私密报告](../SECURITY.md)。

## 来源与许可

题组、评分和桌面改编基于 [haowang02/cpa-plugin-codex-candy-eval](https://github.com/haowang02/cpa-plugin-codex-candy-eval/tree/33d580559423cb0f2a6cf35bc2f3e0b1b5863416)。指纹算法和数据来自 [Ikaleio/dubias](https://github.com/Ikaleio/dubias/tree/9db0f219503bbad738f98d26624992486e47108a)。许可和原始版权声明见 [MIT License](../LICENSE) 与[指纹数据许可](../internal/fingerprint/data/LICENSE)。
