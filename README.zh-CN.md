# GOFREELLMAPI

[![Release](https://img.shields.io/github/v/release/isozone/gofreellmapi?label=release&color=blue)](https://github.com/isozone/gofreellmapi/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

**[English](README.md) | 简体中文**

从零实现、完全可自托管的 **OpenAI 兼容多厂商 LLM 网关**，后端 **Go**、前端 **Vue 3**。
无付费墙、无功能限制、无遥测——目录、厂商、密钥与路由都由你自己掌控。

它在众多上游厂商（OpenAI 兼容、Anthropic、Gemini、Ollama 方言）之前统一暴露一个网关密钥，
并内置签名多源模型目录、按密钥配额、健康检查、请求日志/分析与可视化管理后台。

## 功能特性
- **统一 OpenAI 兼容接口**：`POST /v1/chat/completions`（流式 + 非流式）、`GET /v1/models`，以及多种方言：
  Anthropic（`/v1/messages`）、OpenAI Responses（`/v1/responses`）、旧版 Completions（`/v1/completions`）、
  Gemini（`/v1beta`）、Ollama（`/api/*`），还有 MCP 端点（`/mcp`）。
- **多模态**：向量（embeddings）、图像生成、异步视频任务、语音合成（TTS）与语音转写。
- **智能路由**：按厂商冷却/屏蔽、首字节看门狗、重试预算、按密钥的月度请求/Token 配额，
  以及按模型质量排序的 `model:"auto"` 自动选择。
- **融合（Fusion）**：虚拟模型 `model:"fusion"` 将同一请求并行分发给一组模型，再综合（或择优）为
  一个答案——支持非流式与流式。
- **签名目录**：多源 Ed25519 签名的模型目录按优先级合并；运营者的编辑与墓碑优先；上游 EOL 下架可逆。
- **模型发现**：探测某厂商的 `/models` 并注册发现的对话模型。
- **密钥管理**：静态加密（AES-256-GCM）的厂商密钥、一键健康检测、按密钥出口代理、
  需密码校验的导出（JSON/ENV/CSV）与导入。
- **运维**：请求日志、数据分析、响应缓存、配置备份、客户端分组、多语言。
- **管理后台**：自托管 Vue 3 界面（Stripe 亮色主题），默认中文。

## 下载即运行（单文件）
预编译二进制**完全自包含**——管理后台已内嵌，无需安装、无需附带任何文件。到
[最新 Release](https://github.com/isozone/gofreellmapi/releases) 下载对应平台的文件：

| 平台 | 文件 |
|---|---|
| Linux x86_64 | `gofreellmapi-0.0.1-linux-amd64` |
| Linux arm64 | `gofreellmapi-0.0.1-linux-arm64` |
| macOS Intel | `gofreellmapi-0.0.1-darwin-amd64` |
| macOS Apple 芯片 | `gofreellmapi-0.0.1-darwin-arm64` |
| Windows x86_64 | `gofreellmapi-0.0.1-windows-amd64.exe` |

```bash
# Linux / macOS
chmod +x gofreellmapi-0.0.1-<os>-<arch>
./gofreellmapi-0.0.1-<os>-<arch>

# Windows
gofreellmapi-0.0.1-windows-amd64.exe
```

随后打开 **http://localhost:8080**，完成初始化（设置邮箱 + 密码），添加厂商密钥即可开始路由。
可用 Release 页的 `sha256sum -c SHA256SUMS.txt` 校验下载完整性。

> 首次运行会在当前目录创建数据库与签名密钥，并打印一次性初始化验证码。设置 `ENCRYPTION_KEY`
> 可让加密的密钥在不同机器间迁移。

## 从源码构建
需要 Go 1.24+ 与 Node。`go:embed` 会把后台一并打包，产物即单个二进制：

```bash
cd web && npm install && npm run build && cd ..   # 生成 web/dist（被下面内嵌）
go build -trimpath -ldflags="-s -w" -o gofreellmapi ./cmd/gofreellmapi
./gofreellmapi
```

交叉编译任意平台：`CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go build ...`（SQLite 为纯 Go 实现，无需 cgo）。

## Docker
多阶段构建产出小巧的 distroless 镜像（已含管理后台）：

```bash
docker build -t gofreellmapi .
docker run -p 8080:8080 \
  -v gofreellmapi-data:/data \
  -e DB_PATH=/data/gofreellmapi.db \
  -e ENCRYPTION_KEY=<64位十六进制> \
  gofreellmapi
```

随后打开 http://localhost:8080。请**持久化**数据库并设置固定的 `ENCRYPTION_KEY`（32 字节十六进制），
这样加密的厂商密钥才能在容器重启后保留；不挂数据卷时默认 `DB_PATH=/tmp/...` 是临时的。

## 配置
所有配置项都有安全默认值，详见 `.env.example`。重点：

| 变量 | 默认值 | 用途 |
|---|---|---|
| `ADDR` | `:8080` | 监听地址 |
| `STATIC_DIR` | 内嵌 | 从磁盘提供后台，覆盖内嵌副本 |
| `ENCRYPTION_KEY` | 自动生成 | 静态加密密钥（32 字节） |
| `ADMIN_PASSWORD` | 初始化流程 | 首个管理员密码 |
| `UPSTREAM_TIMEOUT_MS` | `60000` | 单厂商上游超时 |
| `FIRST_BYTE_BUDGET_MS` | `12000` | 首字节超时后故障转移 |
| `RETRY_BUDGET_MS` | `60000` | 跨候选的总选路预算 |
| `ATTEMPT_BUDGET_MS` | `30000` | 非流式单次尝试上限 |

## 架构与文档
- `docs/ARCHITECTURE.md` — 包结构与请求流程。
- `docs/FEATURE_PARITY.md` — 能力对照矩阵。
- `docs/ROADMAP.md` — 规划路线。

## 开发
```bash
go test ./...
cd web && npm run dev   # Vite 开发服务器 + vue-tsc 类型检查
```

## 许可证
见 [LICENSE](LICENSE)（MIT）。
