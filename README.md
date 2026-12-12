# M365 Copilot2API

<p align="center">
  <img src="https://img.shields.io/github/license/ekinsun1/M365-Copilot2API" alt="License">
  <img src="https://img.shields.io/badge/Go-1.23%2B-00ADD8?logo=go" alt="Go Version">
  <img src="https://img.shields.io/badge/Docker-GHCR%20Multi--Arch-2496ED?logo=docker" alt="Docker GHCR">
  <img src="https://img.shields.io/badge/API-OpenAI%20Compatible-412991?logo=openai" alt="OpenAI Compatible">
  <img src="https://img.shields.io/badge/API-Anthropic%20Compatible-FF6B6B?logo=anthropic" alt="Anthropic Compatible">
</p>

<p align="center">
  <strong>Microsoft 365 Copilot → OpenAI / Anthropic 兼容 API 网关</strong>
</p>

<p align="center">
  <a href="README.md"><b>简体中文</b></a>
  ·
  <a href="README.en.md"><b>English</b></a>
</p>

M365 Copilot2API 是一个用 Go 编写的自托管网关，把微软 365 Copilot 商业订阅背后的 **ChatHub 私有协议**（WebSocket）翻译成标准的 **OpenAI / Anthropic 兼容 API**。Claude Code、OpenCode、Cursor、Codex、CherryStudio 以及任何 OpenAI 客户端都可以直接用熟悉的格式调用 M365 Copilot。

> 本仓库基于 [`HEXUXIU/M365-Copilot2API`](https://github.com/HEXUXIU/M365-Copilot2API) Fork 维护，重点针对 **Agent 工具链稳定性、沙盒脱困、在线联网检索、多账号每日限额容灾、防 504 流式保活、私有标签清洗、Docker 多架构镜像与控制台体验** 进行了持续加固。

工作原理概括：**ChatHub 私有协议 ⇄ OpenAI / Anthropic 兼容 API**。连接握手、心跳保活、事件流解析、工具调用转换全部封装在 `internal/chathub` 层，对外只暴露 `/v1/chat/completions`、`/v1/messages` 等标准端点。

项目自带完整 Web 管理控制台，覆盖账号授权（OAuth/PKCE）、API Key 管理、代理池、云端对话管理、用量统计与模型测试，适合个人自部署、自托管使用。

> ⚠️ **免责声明（请务必阅读）**
>
> - 本项目**不是微软官方产品**，与 Microsoft、OpenAI、Anthropic 及其关联公司**均无任何从属或合作关系**。
> - 使用第三方账号池、代理转发等方式接入 M365 服务**可能违反服务商服务条款**，由此产生的一切后果由使用者自行承担。
> - 请遵守当地法律法规与目标平台的服务条款（ToS）。
> - 本项目**仅供个人学习与研究**，**禁止用于商业转售或规模化运营**。
> - 账号被封禁、数据丢失等任何损失，本项目维护者与贡献者**概不负责**。

## 界面预览

<p align="center"><img src="docs/screenshots/02-dashboard.png" alt="仪表盘" style="max-width:860px;border-radius:12px;box-shadow:0 8px 32px rgba(0,0,0,.18)"></p>

<table>
  <tr>
    <td align="center" width="33%"><img src="docs/screenshots/01-login.png" alt="登录页" style="border-radius:10px;box-shadow:0 4px 16px rgba(0,0,0,.12)"><br><sub><b>登录</b></sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/03-usage.png" alt="用量统计" style="border-radius:10px;box-shadow:0 4px 16px rgba(0,0,0,.12)"><br><sub><b>用量统计</b></sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/04-accounts.png" alt="账号管理" style="border-radius:10px;box-shadow:0 4px 16px rgba(0,0,0,.12)"><br><sub><b>账号管理</b></sub></td>
  </tr>
  <tr>
    <td align="center" width="33%"><img src="docs/screenshots/05-apikeys.png" alt="API Keys" style="border-radius:10px;box-shadow:0 4px 16px rgba(0,0,0,.12)"><br><sub><b>API Keys</b></sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/06-conversations.png" alt="对话管理" style="border-radius:10px;box-shadow:0 4px 16px rgba(0,0,0,.12)"><br><sub><b>对话管理</b></sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/07-proxies.png" alt="代理池" style="border-radius:10px;box-shadow:0 4px 16px rgba(0,0,0,.12)"><br><sub><b>代理池</b></sub></td>
  </tr>
  <tr>
    <td align="center" width="33%"><img src="docs/screenshots/08-settings.png" alt="设置" style="border-radius:10px;box-shadow:0 4px 16px rgba(0,0,0,.12)"><br><sub><b>设置</b></sub></td>
    <td align="center" width="33%"><img src="docs/screenshots/02-dashboard.png" alt="仪表盘" style="border-radius:10px;box-shadow:0 4px 16px rgba(0,0,0,.12)"><br><sub><b>仪表盘</b></sub></td>
  </tr>
</table>

## 功能特性

| 功能 | 说明 |
|------|------|
| OpenAI 兼容 `/v1/chat/completions` | 支持流式输出与 function calling |
| OpenAI Responses `/v1/responses` | 兼容 Responses 协议（Codex 等客户端） |
| Anthropic 兼容 `/v1/messages` | Claude Code / Cursor 直连 |
| SSE 流式输出 | 逐字实时返回，`stream: true` |
| 工具调用转换 | OpenAI / Anthropic / Responses 工具协议 ⇄ M365 工具协议（紧凑 `router` 模式：自动禁用工具轮次上游沙盒、保留 `BingWebSearch` / `web_search` 在线检索，并禁止回答阶段误劫持 Markdown 代码块） |
| 内容键会话复用 | 以对话上下文为键复用云端对话，命中时只发送增量消息；当 `TTL=0` 或 `after_response` 时自动关闭 `convCache` 进入完全无状态模式，杜绝旧会话沙盒污染 |
| 会话显式绑定 | `X-M365-Session-Id` 请求头精确指定要继续的会话 |
| 自动清理 | 按闲置时间（默认 2h）、保留数量或响应后即时回收云端对话 |
| 多账号管理与容灾 | PKCE 授权 + 轮询 + 连接池预热 + 前置故障静默切号；自动识别**每日聊天限额**并进入可配置多小时冷却（默认 12h），到期自动释放 |
| 流式保活与输出清洗 | `router` 阶段早期 SSE keepalive 心跳防反代 504 超时；流式/非流式统一剥离上游引用控制符与多词/多语言私有实体标签（如 `<Vals AI>`、`<Responses API>`、`<人物>` 等） |
| API Key 管理 | 控制台创建 / 撤销（创建时仅展示一次明文，落盘仅存前缀与 SHA-256 哈希） |
| 代理池 | HTTP / HTTPS / SOCKS5 代理轮换、健康检查、失败冷却 |
| 用量与 SLA 统计 | 按 key / 账号 / 模型 / 端点聚合（`usage.jsonl`），并提供 `/api/metrics` SLA 指标 |
| 缓存命中统计 | 命中率、节省 token 仪表盘 |
| 多模态输入 | 支持图片等附件（base64 data URL / https URL），自动完成 M365 上传与消息注解注入 |
| 图像生成 | `/v1/images/generations`、`/v1/images/edits` 与异步任务 `/v1/images/tasks`（默认关闭直接提示不支持生图，避免空耗上游；可通过 `M365_ENABLE_IMAGE_GENERATION=true` 按需开启） |
| Web 控制台 | 现代化 React 控制台（亮/暗主题切换、实时版本/Commit 显示），一屏管理账号冷却、密钥、代理池、模型、对话与日志 |

## 近期核心修复与加固（Fork 增强）

相对于上游基线，当前版本已完成以下关键稳定性与工程修复：

1. **彻底解决工具沙盒被困与联网检索失效**：
   - 在 `router` 与工具调用轮次自动禁用 M365 上游沙盒，防止模型被限制在云端沙盒内无法调用客户端本地工具；
   - 修复工具声明与 `BingWebSearch` 的冲突，保留工具调用期间的在线联网能力，并支持服务端 `web_search` 声明与扁平化 tool schema；
   - 默认单次工具结果注入上限由 `4000` 字节提升至可配置的 `40000` 字节（`M365_TOOL_RESULT_LIMIT`），并将路由器证据账本与最终回答上下文安全隔离。
2. **消除工具循环劫持与长思考 504 超时**：
   - 当 `router` 已明确输出 `NO_TOOL_NEEDED` 或无可用工具/`tool_choice: "none"` 时，回答阶段不再通过 `fencedToolCalls` 劫持正文里的说明性 ```` ```bash ```` / ```` ```powershell ```` 代码块，避免客户端无限重复执行示例命令；
   - `router` 规划与深度推理期间定期发送 SSE keepalive 注释帧，防止 Cloudflare / Nginx 等反向代理触发 504 超时；
   - 修复未向客户端输出内容前的上游失败容灾逻辑，并精简路由 Prompt 降低超时概率。
3. **每日聊天限额识别、多级冷却与连接池加固**：
   - 自动识别微软“已达到每日聊天限制 / daily chat limit”提示，将对应账号转入 `1–48` 小时可配置长冷却（`M365_DAILY_LIMIT_COOLDOWN_HOURS`，默认 `12` 小时）并无缝切换下一个健康账号，到期自动释放（亦可在控制台手动清除冷却）；
   - 修复 WebSocket 读超时对连接池的污染问题，增加后台连接池预热与周期性恢复探测。
4. **完全无状态反污染与长上下文边界**：
   - 当 `M365_SESSION_TTL_MINUTES=0`、`M365_CONTEXT_TTL_MINUTES=0` 或 `M365_CLEANUP_MODE=after_response` 时自动禁用 `conversation_cache`（`convCache`），避免复用已关闭或被污染的云端会话；
   - 经 `gpt-5.6-reasoning` 头/中/尾埋针实测，`128K`–`512K` 上下文可稳定无损通过，而 `1M`（单帧约 `4.9 MB`）会触发微软 WebSocket 入口拒收秒断，推荐将 `M365_CONTEXT_WINDOW` 设在 `128000`–`512000` 之间。
5. **私有标签与引用控制符全链路清洗**：
   - 修复多词带空格/符号标签（如 `<Vals AI>...</Vals AI>`、`<Responses API>...</Responses API>`、`<Agents API>...</Agents API>`）、非 ASCII 标签（如 `<影剧>`、`<人物>`）以及流式跨分片拆解和长段落冲洗时的漏剥问题，同时保留代码泛型（`List<String>`）、URL（`<https://...>`）与比较运算符不被误伤。
6. **模型目录精简、异步生图与 CI/CD 容器化**：
   - 内置模型目录聚焦为 `gpt-5.6-reasoning`（仍支持控制台自定义 `modelMappings`）；
   - 新增 `/v1/images/tasks` 异步图像任务接口与 `/api/metrics` 指标端点；
   - 补齐 `Dockerfile`、`docker-compose.yml` 与 GitHub Actions 自动测试及 GHCR 多架构镜像构建（`linux/amd64`、`linux/arm64`）。

## 架构

```
┌──────────────┐    OpenAI / Anthropic    ┌──────────────────┐    ChatHub    ┌──────────────┐
│ Claude Code  │ ───────────────────────► │      网关         │ ────────────► │ M365 Copilot │
│ OpenCode     │   /v1/chat/completions   │ (Go, m365-copilot2api) │  WebSocket    │  (云端对话)   │
│ 任意 OpenAI  │   /v1/messages           │  internal/web     │  internal/    │              │
│ 客户端        │   /v1/responses          │                   │  chathub      │              │
└──────────────┘                          └──────────────────┘               └──────────────┘
```

- **协议层（`internal/chathub`）**：封装 M365 Copilot ChatHub 的 WebSocket 私有协议——连接建立、心跳保活、事件流解析（流式 token、工具调用、多模态输入）。对上层只暴露统一的事件接口。
- **会话解析（`internal/web/session_resolver.go`）**：多账号场景下把每个客户端请求稳定解析到固定账号与云端对话，并实现内容键会话复用（见下文原理）。
- **账号轮询与故障转移**：多账号间轮询均衡流量；账号故障（鉴权失效、连接断开等）自动切换到下一个可用账号重试。

## 快速开始

### 环境要求

- Go 1.23+（`go.mod` 声明的最低版本）
- Windows / Linux 均可；Windows 上推荐用仓库自带的 `manage.py` 管理生命周期

### 预编译二进制

从 [GitHub Releases](https://github.com/ekinsun1/M365-Copilot2API/releases) 下载对应平台的二进制：

| 平台 | 架构 | 文件 |
|------|------|------|
| Linux | x86_64 / arm64 / i386 | `m365-copilot2api-linux-{amd64,arm64,386}` |
| Windows | x86_64 / arm64 / i386 | `m365-copilot2api-windows-{amd64,arm64,386}.exe` |
| macOS | x86_64 / arm64 | `m365-copilot2api-darwin-{amd64,arm64}` |

```bash
# Linux / macOS 示例
chmod +x m365-copilot2api-linux-amd64
./m365-copilot2api-linux-amd64
```

```powershell
# Windows 示例
.\m365-copilot2api-windows-amd64.exe
```

### 源码编译

```powershell
git clone https://github.com/ekinsun1/M365-Copilot2API.git
cd M365-Copilot2API

# 设置管理员密码（可选，默认 admin123），生产环境务必设置强密码
$env:M365_ADMIN_PASSWORD = "your_strong_password"

go build -o m365-copilot2api.exe ./cmd/server
```

```bash
# Linux / macOS
export M365_ADMIN_PASSWORD=your_strong_password
go build -o m365-copilot2api ./cmd/server
```

### 启动

Windows 上用 `manage.py` 启动（默认后台上运行，日志写入 `server.log` / `server-error.log`）：

```powershell
python manage.py start    # 后台运行，默认监听 0.0.0.0:4141
python manage.py status   # 查看运行状态
python manage.py logs     # 查看最近日志（可加参数 N 指定行数）
python manage.py err      # 查看错误日志
python manage.py stop     # 停止服务
```

> `manage.py` 内部硬编码了仓库绝对路径（`D:\M365-Copilot2API\m365-copilot2api.exe` 等），克隆到其他目录时请先修改脚本顶部的路径常量，并确保先完成编译。

直接运行二进制则默认只监听内网 `http://127.0.0.1:4141`，可通过环境变量 `M365_LISTEN` 覆盖。

### Docker 部署（推荐）

仓库已内置 `Dockerfile`、`docker-compose.yml`，并通过 GitHub Actions 自动构建多架构镜像（`linux/amd64`、`linux/arm64`）推送到 GHCR：

```yaml
services:
  m365-copilot2api:
    image: ghcr.io/ekinsun1/m365-copilot2api:latest
    container_name: m365-copilot2api
    restart: unless-stopped
    ports:
      - "127.0.0.1:4141:4141"
    environment:
      M365_LISTEN: 0.0.0.0:4141
      M365_DATA_DIR: /data
      M365_CONFIG: /data/accounts.json
      M365_TOKEN_CACHE: /data/token-cache.json
      M365_SESSION_CACHE: /data/sessions.json
      M365_API_KEYS: /data/api-keys.json
      M365_ADMIN_PASSWORD_FILE: /data/admin-password
      M365_ADMIN_PASSWORD_BOOTSTRAP_FILE: /run/secrets/m365_admin_password
      M365_CHAT_TIMEOUT_SECONDS: "300"
      M365_FIRST_TOKEN_TIMEOUT_SECONDS: "40"
      M365_IMAGE_TIMEOUT_SECONDS: "150"
      # 推荐生产配置：开启身份与输出清洗、固定 router 模式并禁用内置沙盒劫持
      M365_PUBLIC_IDENTITY_POLICY: "${M365_PUBLIC_IDENTITY_POLICY:-true}"
      M365_TOOL_PLANNING_MODE: "router"
      M365_DISABLE_CODE_INTERPRETER: "true"
      M365_MAX_TOOL_CALLS_PER_TURN: "4"
      # 无宿主机 IPv6 路由时设为 1
      M365_FORCE_IPV4: "${M365_FORCE_IPV4:-0}"
      # 完全无状态防串话/防沙盒污染（配合多账号每日限额容灾切号）
      M365_SESSION_TTL_MINUTES: "0"
      M365_CONTEXT_TTL_MINUTES: "0"
      M365_CONTEXT_SIMILARITY: "1.0"
      M365_CLEANUP_MODE: "after_response"
      M365_AUTO_CLEANUP: "true"
      M365_AUTO_CLEANUP_INTERVAL_MINUTES: "10"
      M365_AUTO_CLEANUP_MAX_AGE_HOURS: "1"
      M365_AUTO_CLEANUP_KEEP_N: "20"
    volumes:
      - ./data:/data
      - ./secrets/m365_admin_password:/run/secrets/m365_admin_password:ro
```

> 容器内默认以非 root 用户 `m365`（`uid=100, gid=101`）运行，请确保宿主机挂载的 `./data` 目录及其中的 JSON 文件属主为 `100:101`。如宿主机无可用 IPv6 路由，可追加 `M365_FORCE_IPV4: "1"`。

### 初始化与第一次调用

浏览器打开控制台（默认 `http://127.0.0.1:4141`）：

1. 用管理员密码登录（首次登录**强制要求修改密码**，默认密码 `admin123`）。
2. 在「账号」页点击**开始授权**：
   - 浏览器会弹出新窗口，跳转到 Microsoft 登录页。
   - 用你的 M365 账号完成登录。
   - 登录完成后弹出窗口会显示空白页或错误页——**这是正常的**，因为回调端点不是真正的网站，授权**尚未完成**。
   - 从弹出窗口的**地址栏**复制完整 URL（包含 `code=...&state=...` 参数）。
   - 回到控制台，将 URL 粘贴到「Callback URL」输入框，点击「Confirm and add」。
   - 如果浏览器拦截了弹窗，请允许本站弹窗后重试。
3. 授权成功后，在「API Key」页**创建第一个 API Key**。
4. 用下面的 API 示例验证调用。

> 有多个 M365 账号时可以重复授权，网关会以轮询 + 故障转移的方式自动调度全部账号。

## 配置说明

全部通过环境变量配置，也可以用 `.env.example` 作为起点。应用启动时会优先读取显式设置的环境变量。

### 核心

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `M365_LISTEN` | `127.0.0.1:4141` | 监听地址（`manage.py` 与 Docker 内置为 `0.0.0.0:4141`） |
| `M365_ADMIN_PASSWORD` | `admin123` | 管理员密码（首次登录强制修改；容器环境亦可用 `M365_ADMIN_PASSWORD_BOOTSTRAP_FILE`） |
| `M365_DATA_DIR` | `~/.config/m365-copilot2api` | 数据目录（token、密钥、用量等集中存储；`manage.py` 内置为 `data/`，Docker 内置为 `/data`） |
| `M365_CONFIG` | `~/.config/m365-copilot2api/accounts.json` | 账号配置文件路径 |
| `M365_SESSION_TTL_MINUTES` | `120` | 会话绑定存活时间（分钟），设为 `0` 时同步禁用 `convCache` 进入无状态模式 |
| `M365_CONTEXT_TTL_MINUTES` | `120` | 上下文指纹复用窗口（分钟），设为 `0` 时禁用复用 |
| `M365_CONTEXT_SIMILARITY` | `0.6` | 上下文相似度复用阈值（0~1，Jaccard 相似度；设 `1.0` 可禁止模糊匹配） |
| `M365_LOG_LEVEL` | `info` | 日志级别（`silent` / `error` / `warn` / `info` / `debug`） |
| `M365_ACCOUNT_CONCURRENCY_LIMIT` / `M365_ACCOUNT_DEFAULT_CONCURRENCY` | `8` | 每个账号同时进行的上游调用上限；其余账号仍可继续接收请求 |
| `M365_PUBLIC_IDENTITY_POLICY` | `false` | 公开身份策略总开关；设 `true` 时启用身份预设及推理/正文全面脱敏（引用标记与实体标签清洗始终开启） |
| `M365_FORCE_IPV4` | 空 | 设为 `1` / `true` 强制使用 IPv4 访问微软端点（适合无 IPv6 路由的 VPS） |
| `M365_STRICT_MODEL` | `false` | 设为 `true` / `1` 时严格拒绝未在目录或映射中登记的模型 ID |

### 自动清理

云端对话被视为「缓存条目」：会话命中时自动刷新存活时间，长期闲置或超出数量上限的对话由后台循环回收。

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `M365_AUTO_CLEANUP` | 开启 | 云端对话自动清理开关（设为 `0` / `false` / `no` / `off` 关闭） |
| `M365_AUTO_CLEANUP_INTERVAL_MINUTES` | `30` | 扫描周期（分钟） |
| `M365_AUTO_CLEANUP_MAX_AGE_HOURS` | `2` | 闲置超过即回收（小时） |
| `M365_AUTO_CLEANUP_KEEP_N` | `100` | 最多保留的云端对话数 |

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `M365_CLEANUP_MODE` | `after_response` | 本地对话索引清理模式（`after_response` / `keep_n` / `max_age`） |
| `M365_CLEANUP_KEEP_N` | `5` | `keep_n` 模式的保留量 |
| `M365_CLEANUP_MAX_AGE_HOURS` | `24` | `max_age` 模式的时限 |

### 工具、推理与冷却容灾

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `M365_TOOL_PLANNING_MODE` | `router` | 工具规划模式：`router`（网关紧凑路由规划）/ `native`（云端原生规划） |
| `M365_DISABLE_CODE_INTERPRETER` | `false` | 设为 `true` 时全局禁用上游内置 Code Interpreter / 沙盒（Agent 场景强烈建议开启） |
| `M365_MAX_TOOL_CALLS_PER_TURN` | `32`（未设置时读控制台配置） | 单轮最多并行工具调用数（1–64；有副作用操作自动降为串行；Agent 建议 4） |
| `M365_MAX_TOOL_ROUNDS` | `512` | 单次请求最大工具轮次（1–512） |
| `M365_TOOL_RESULT_LIMIT` | `40000` | 单次工具返回结果注入上限（字节，防止大文件或命令输出被过度截断） |
| `M365_CONTEXT_WINDOW` | `128000` | 上下文窗口（建议 `128000`–`512000`，实测 `1M` 会触发上游 WebSocket 秒断） |
| `M365_MAX_OUTPUT_TOKENS` | `16384` | 最大输出 Token |
| `M365_CHAT_TIMEOUT_SECONDS` | `120` | 聊天超时（秒；深度推理或长链路 Agent 建议 `300`） |
| `M365_FIRST_TOKEN_TIMEOUT_SECONDS` | `40` | 首字超时（秒，15–600；超时自动触发单次容灾切号重试） |
| `M365_IMAGE_TIMEOUT_SECONDS` | `150` | 图片处理超时（秒） |
| `M365_ENABLE_IMAGE_GENERATION` | `false` | 生图开关；默认关闭（`/v1/images/*` 与生图模型直接返回 400 不支持生图），若账号具备上游生图权限可设为 `true` |
| `M365_RATE_LIMIT_COOLDOWN_SECONDS` | `30` | 通用 429 限流冷却时间（秒，5–3600） |
| `M365_TRANSIENT_THROTTLED_COOLDOWN_SECONDS` | `15` | 瞬时网络/WS 抖动冷却时间（秒，5–600） |
| `M365_DAILY_LIMIT_COOLDOWN_HOURS` | `12` | 每日聊天限额冷却时间（小时，1–48，到期自动释放） |

### 代理池与认证

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `M365_PROXY_POOL` | 空 | 代理列表（逗号或换行分隔，支持 http / https / socks5） |
| `M365_PROXY_INSECURE_TLS` | — | 信任自签代理证书（`1` / `true`） |
| `M365_PROXY_HEALTH_URL` | 默认探测地址 | 代理健康检查目标 |
| `M365_BROWSER_CLIENT_ID` / `M365_BROWSER_AUTHORITY` / `M365_BROWSER_REDIRECT_URI` / `M365_BROWSER_SCOPE` | 内置 | 浏览器 PKCE 的 OAuth 配置 |
| `M365_DEVICE_CLIENT_ID` / `M365_DEVICE_AUTHORITY` / `M365_DEVICE_SCOPE` | 内置 | Device Code 的 OAuth 配置 |
| `M365_CLIENT_ID` / `M365_AUTHORITY` / `M365_REDIRECT_URI` / `M365_SCOPE` | 内置 | 兼容旧配置；流程专用变量未设置时作为回退 |

### 数据文件

| 变量 | 说明 |
|------|------|
| `M365_TOKEN_CACHE` | Token 缓存文件（未设置时落到数据目录） |
| `M365_SESSION_CACHE` | 会话绑定缓存文件（默认 `sessions.json`） |
| `M365_CONVERSATION_CACHE` | 本地对话索引（默认 `conversations.json`） |
| `M365_API_KEYS` | API Key 存储文件 |
| `M365_USAGE_LOG` | 用量统计日志（默认 `{data_dir}/usage.jsonl`） |
| `M365_DEBUG_LOG` | 调试日志文件（请求 / 响应元数据） |

### 推荐生产设置（已验证稳定方案）

以下是一套面向多账号池 + Agent 工具调用 + `gpt-5.6-reasoning` 的现网稳定配置建议，可直接结合上方 `docker-compose.yml` 与控制台「设置」页使用：

#### 1. 控制台「设置」页建议值

| 设置项 | 建议值 | 说明 |
|------|--------|------|
| **上下文窗口 (`contextWindow`)** | **`512000`**（或 `128000`–`256000`） | 经 `gpt-5.6-reasoning` 头/中/尾埋针实测，`256K`（~9.5s）与 `512K`（~14.8s）均可全中无截断；**切勿设到 `1050000`（1M）**，超 ~4.9 MB 单帧会触发微软 WebSocket 秒断。日常兼顾速度与限额可用 `128000`–`256000`，大上下文刚需可设 `512000` |
| **最大输出 (`maxOutputTokens`)** | **`16384`** | 足够生成完整工程代码文件，且不过度挤占输入预算 |
| **工具规划模式 (`toolPlanningMode`)** | **`router`** | 走网关紧凑工具路由，支持本地工具与 `BingWebSearch` 在线检索共存 |
| **每轮工具调用数 (`maxToolCallsPerTurn`)** | **`4`** | 建议通过环境变量 `M365_MAX_TOOL_CALLS_PER_TURN=4` 锁定，避免模型单轮并发过多写/执行工具 |
| **最大工具轮次 (`maxToolRounds`)** | **`512`** | 满足长链路代码开发与多步排查 |
| **对话消息上限 (`maxConversationMessages`)** | **`600`** | 对齐微软单会话 `600` 轮硬上限（无状态模式下不会撞上限） |
| **聊天超时 / 首字超时 (`chatTimeoutSeconds` / `firstTokenTimeoutSeconds`)** | **`300`** / **`40`** | 适配深度推理慢思考；若高峰期首字偏慢可调至 `60` |
| **限流 / 瞬时 / 每日限额冷却** | **`30` 秒 / `15` 秒 / `12`–`24` 小时** | 默认每日限额冷却 `12` 小时；若账号池充足且想减少次日探活开销，可调至 `18`–`24` 小时 |
| **账号并发上限 (`accountConcurrencyLimit`)** | **`8`** | 单账号最大并发上游请求数 |
| **场景与许可 (`scenario` / `licenseType`)** | `OfficeWebIncludedCopilot` / `Starter` | 对应标准 M365 订阅附带 Copilot；如有独立付费完整版许可证可按实际调整 |
| **协议特性开关** | 建议开启：`enableSystemPromptOverride`、`enableDesignerImageGen4o`、`enableSydneyReconnect`、`disableCodeInterpreter`<br>建议关闭：`enableMemoryV2`、`enableDeepWork`、`enableComputerUse`、`enableRealtimeVoice`、`enableCodeCanvas` | 避免上游试验性沙盒/画布状态干扰网关工具路由与输出格式 |
| **日志级别 (`logLevel`)** | `info`（稳定后可改 `silent` / `error`） | 排障期保留 `info`，长期运行可降低磁盘 I/O |

#### 2. 无状态防串话与激进清理策略

对于重度 Agent 工具调用或多账号自动切号场景，建议在 `docker-compose.yml` 中保持完全无状态模式：
- `M365_SESSION_TTL_MINUTES=0` + `M365_CONTEXT_TTL_MINUTES=0` + `M365_CONTEXT_SIMILARITY=1.0`：自动禁用 `convCache` 与模糊匹配，每次请求新建干净云端会话，彻底避免旧会话沙盒状态串号，并确保单账号触发每日限额时可无缝切号续跑。
- `M365_CLEANUP_MODE=after_response` + `M365_AUTO_CLEANUP=true` + `M365_AUTO_CLEANUP_INTERVAL_MINUTES=10` + `M365_AUTO_CLEANUP_MAX_AGE_HOURS=1` + `M365_AUTO_CLEANUP_KEEP_N=20`：及时回收无状态模式下产生的云端临时对话，避免账号内对话数量堆积。

#### 3. 反向代理与客户端搭配建议

- **反向代理（Nginx / OpenResty / Caddy）**：开启 `proxy_buffering off`，将读写超时设至 `>= 300s`，防止长思考 SSE 流被反代提前切断。
- **客户端（CherryStudio / Telegram 桥等）**：日常问答携带历史消息 `10–20` 条即可；不同编程任务尽量新开会话，减少无效上下文和每日推理配额消耗。

## 使用示例

### 基础聊天（OpenAI 格式）

```bash
curl http://127.0.0.1:4141/v1/chat/completions \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-5.6-reasoning",
    "messages": [{"role": "user", "content": "你好"}]
  }'
```

### 流式输出

```bash
curl http://127.0.0.1:4141/v1/chat/completions \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-5.6-reasoning",
    "messages": [{"role": "user", "content": "1+1=?"}],
    "stream": true
  }'
```

### 显式指定会话（内容键复用 + 增量发送）

携带同一 `X-M365-Session-Id` 的请求会被绑定到同一条云端对话，命中时网关只把新增历史部分发送给上游：

```bash
curl http://127.0.0.1:4141/v1/chat/completions \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -H "X-M365-Session-Id: my-project-session" \
  -d '{"model":"gpt-5.6-reasoning","messages":[{"role":"user","content":"继续我们刚才的讨论"}]}'
```

### 多模态图片输入（OpenAI 格式）

客户端用标准的 OpenAI `image_url` 格式传图即可，网关会自动把图片上传到 M365 的 `UploadFile` 端点，并在 ChatHub 消息里注入文件注解（无需客户端感知上游细节）：

```bash
# base64 data URL 方式
curl http://127.0.0.1:4141/v1/chat/completions \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-5.6-reasoning",
    "messages": [{
      "role": "user",
      "content": [
        {"type": "text", "text": "这张图里是什么颜色？"},
        {"type": "image_url", "image_url": {"url": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB..."}}
      ]
    }]
  }'
```

也可以直接传 https 图片 URL（仅公网地址，带 SSRF 防护；本地图请用 data URL）。Responses 协议的 `input_image` / `input_file` 同样支持。

### Anthropic 格式（Claude Code / Cursor）

```bash
curl http://127.0.0.1:4141/v1/messages \
  -H "x-api-key: YOUR_API_KEY" \
  -H "anthropic-version: 2023-06-01" \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-5.6-reasoning","max_tokens":1024,"messages":[{"role":"user","content":"你好"}]}'
```

上游返回的推理内容（ChainOfThought）会映射为 Anthropic `thinking` block，Claude Code 中可正常显示与使用。

## 对接 Claude Code

在 `~/.claude/settings.json` 的 `env` 中指向网关：

```json
{
  "env": {
    "ANTHROPIC_BASE_URL": "http://127.0.0.1:4141",
    "ANTHROPIC_MODEL": "gpt-5.6-reasoning",
    "ANTHROPIC_API_KEY": "m365_你的密钥"
  }
}
```

其他任何支持 OpenAI / Anthropic `base_url` 配置的客户端（OpenCode、Cursor、Codex 等）同理，把 `BASE_URL` 指向网关即可。

> 作者不针对任何第三方 Agent 框架的兼容性提供适配与排查。如有需要，自行适配。

控制台「API Keys」页的「使用 API 密钥」弹窗可直接生成 Claude Code 的 `settings.json` 配置与终端环境变量，复制即可。

> ⚠️ **认证冲突提醒**：如果系统环境变量残留了 `ANTHROPIC_API_KEY`，或同时配置了 `ANTHROPIC_AUTH_TOKEN`，Claude Code 会告警「认证可能不工作」。请二选一：让 `settings.json` 的 `env` 覆盖系统级变量，或删除系统级 `ANTHROPIC_*`。

## 可用模型

网关默认内置模型映射（可在控制台「设置」页增删与调整默认推理级别）：

| 模型 | 默认推理级别 | 说明 |
|------|-------------|------|
| `gpt-5.6-reasoning` | `medium` | GPT-5.6 Reasoning 推理模型 |

- 模型映射把公开模型名翻译成上游 tone；控制台可增删映射、调整默认推理级别。
- 推理强度通过 OpenAI 兼容的 `reasoning_effort` 参数调整（`none/minimal/low/medium/high/xhigh`），不再用虚假模型名区分档位。
- M365 订阅会上线的新模型名以实际目录为准，可在控制台配置导入。

## 内容键会话复用原理

多账号场景下，网关会用「内容键（context key）」把请求复用到已有云端对话上，机制对标 DeepSeek 式上下文缓存：**同一个对话上下文只维护一条云端会话，命中时只把增量新消息发给上游**，不仅省去重建上下文的开销，也更贴近多轮工具的体验。核心实现在 `internal/web/session_resolver.go`。

客户端请求到达后，`.Resolve()` 按以下优先级决定重用哪个会话：

1. **显式会话（`X-M365-Session-Id`）**：请求头显式指定的会话 ID 优先级最高，不参与任何身份判定，由调用方主动决定要连接到哪条云端对话。
2. **内容键前缀命中**：当请求的消息序列与某条已记录会话的历史**完全一致**（按最近 3 条消息计算内容指纹）时，直接复用该会话及其云端对话。此时返回的 `HistoryLen` 表示「云端对话已包含的消息条数」，上层据此只发送 `messages[HistoryLen:]` 增量。
3. **相似度兜底**：若消息不是严格前缀，但与某条最近活跃（`M365_CONTEXT_TTL_MINUTES` 窗口内）会话的最后消息相似度超过阈值（`M365_CONTEXT_SIMILARITY`，默认 0.6），仍复用该会话（此时增量边界未知，发送全量）。
4. **兜底新建**：都未命中时，按 `user` 字段 / IP+UA 指纹或轮询绑到合适的账号与轮询逻辑新建会话。

几个特性由此而来：

- **跨 IP / 跨账号复用**：内容指纹作为键全局唯一主键，不关心发起方是谁——换一台机器、换一个 M365 账号，只要对话上下文一致就能接上同一条云端会话。
- **只发增量**：严格前缀命中时上层只补发新消息，等价于把云端对话当作上下文缓存用。
- **线程与清理联动**：会话绑定持久化在 `sessions.json`（0600），过期时间由 `M365_SESSION_TTL_MINUTES` 控制；长期无命中的会话会随自动清理按同一窗口（默认 2 小时）被回收。

## 内容自动清理

云端对话被视作「缓存条目」：**会话命中 = 刷新存活时间；空闲 = 过期**。后台循环默认每 30 分钟回收：

- 空闲超过 `M365_AUTO_CLEANUP_MAX_AGE_HOURS`（默认 2 小时）的云端对话；
- 或超出数量上限 `M365_AUTO_CLEANUP_KEEP_N`（默认 100）的最老对话。

**以下对话永不回收**：白名单对话、有活跃会话绑定正在引用的对话、最近使用过的用户会话。删除云端对话时会联动清理本地索引与会话绑定，杜绝幽灵会话，防止后续请求复用已删除的对话导致串号或报错。详见 `internal/web/auto_cleanup.go`。

## API 端点参考

### 对外兼容端点（`/v1/*`）

| 端点 | 方法 | 说明 |
|------|------|------|
| `/v1/models` | GET | 模型目录 |
| `/v1/chat/completions` | POST | 聊天补全（流式 / 工具调用） |
| `/v1/responses` | POST | OpenAI Responses 协议 |
| `/v1/messages` | POST | Anthropic Messages（需 `x-api-key` + `anthropic-version`） |
| `/v1/images/generations` | POST | 同步图像生成 |
| `/v1/images/edits` | POST | 图像编辑 |
| `/v1/images/tasks` | POST | 创建异步图像生成任务（规避反代超时） |
| `/v1/images/tasks/{id}` | GET | 查询异步图像任务状态与结果 |
| `/v1/sessions` | GET / POST | 查询会话绑定 / 按 `session_id` 查询或创建 |
| `/v1/sessions/{id}` | DELETE | 解除会话绑定 |

### 管理 API（`/api/*`，需管理员登录态）

| 端点 | 说明 |
|------|------|
| `/api/admin/login` · `/logout` · `/session` | 管理端登录态 |
| `/api/admin/change-password` | 修改管理员密码（首次登录强制） |
| `/api/admin/keys` | API Key 管理（创建 / 列表 / 撤销） |
| `/api/admin/models` · `/models/test` · `/models/sync` | 模型目录 / 单模型连通测试 / 模型同步 |
| `/api/admin/settings` | 运行时设置查看与修改 |
| `/api/admin/proxy-pool` | 代理池管理 |
| `/api/metrics` | 网关 SLA 与请求健康指标 |
| `/api/accounts` · `/refresh` · `/clear-cooldown` · `/delete` | 账号管理与手动清除冷却 |
| `/api/auth/start` · `status` · `callback` | PKCE 授权流程 |
| `/api/conversations` · `/api/m365/conversations` | 本地 / 云端对话列表、删除、清理、白名单 |
| `/api/stats` · `/stats/reset` | 缓存命中统计 |
| `/api/usage` · `/usage/logs` | 用量统计仪表盘与明细 |
| `/api/chat` · `/chat/stream` | 控制台内即时对话 |
| `/api/health` · `/api/version` | 健康检查 / 版本与构建 Commit |

## 测试

仓库自带完整单元测试（会话解析、自动清理、工具路由、协议兼容、用量统计等），运行：

```bash
go test ./...
```

例如会验证：默认自动清理闲置窗口为 2 小时（`internal/web/auto_cleanup_test.go`）、内容键前缀命中只发送增量（`session_resolver_test.go`）、Responses / Anthropic 协议事件序列等。

## 目录结构

```
M365-Copilot2API/
├── cmd/server/            # 入口，HTTP 服务启动
├── internal/
│   ├── web/               # HTTP 路由、会话解析器、自动清理、管理 API、用量统计
│   │   ├── session_resolver.go   # 内容键会话复用（四重指纹）
│   │   ├── auto_cleanup.go        # 云端对话自动清理
│   │   ├── usage.go               # usage.jsonl 用量统计
│   │   └── ...                    # 工具调用、协议转换、代理池、密钥管理等
│   ├── chathub/           # M365 Copilot ChatHub WebSocket 客户端
│   ├── auth/              # OAuth / PKCE
│   ├── mcp/               # MCP 工具网关（SSE / JSON-RPC）
│   └── outbound/          # HTTP 代理池
├── webapp/                # 管理控制台前端源码（React + Vite，构建产物嵌入 internal/web/web/webapp）
├── .github/workflows/     # CI 测试、Release 打包与 Docker GHCR 多架构镜像构建
├── scripts/               # 运维脚本
│   ├── e2e_test.py        # 端到端测试
│   ├── chathub_probe.py   # ChatHub 协议探针
│   ├── genprobe.py        # 图像生成协议探针（原始帧 dump）
│   ├── multimodal_probe.py # 多模态图片输入探针（上传 + 注解流程）
│   ├── test-recorder.ps1  # Windows 测试录制
│   └── m365-upload-forensic-trace.user.js  # 上传取证脚本
├── docs/screenshots/      # 界面截图
├── manage.py              # start / stop / status / logs / err 进程管理
├── docker-compose.yml · Dockerfile
└── data/                  # 运行数据（由 M365_DATA_DIR 指定）
```

## 安全说明

- **默认仅监听内网**：直接运行二进制默认 `M365_LISTEN=127.0.0.1:4141`；对外提供服务务必通过 TLS 终泄反向代理（Nginx / Caddy），并为 SSE 与 WebSocket 开启长连接与 `proxy_buffering off`。
- **首次登录强制改密**：使用默认密码或引导密码完成首次登录后必须修改管理员密码。
- **密钥最小暴露**：API Key 仅在创建时返回一次明文，落盘仅保存前缀与 SHA-256 哈希；请妥善保管已生成密钥与控制台访问权限。
- **数据落盘权限**：账号凭据、Token 缓存、会话绑定、API Key 等数据文件以 `0600` 权限写入，数据目录建议 `0700`。请定期备份数据目录。

## 常见问题

**Q1：为什么云端对话越来越多？**

后台每 30 分钟自动清理一次：回收闲置超过 2 小时（`M365_AUTO_CLEANUP_MAX_AGE_HOURS`，默认 2）或超出数量上限（`M365_AUTO_CLEANUP_KEEP_N`，默认 100）的云端对话；被活跃会话引用、白名单中的对话永不回收。调低这两个值可以清理得更激进；彻底关闭用 `M365_AUTO_CLEANUP=0`（不推荐，云端对话会无限膨胀，可能触发风控）。

**Q2：如何切换 M365 账号？**

不需要切换。多账号场景下网关自动轮询所有可用账号，单账号故障自动转移到下一个。要增加账号，直接在控制台发起新的 PKCE 授权即可。

**Q3：Claude Code 提示「认证可能不工作」怎么办？**

通常是系统环境变量残留了 `ANTHROPIC_API_KEY`，或同时配置了 `ANTHROPIC_AUTH_TOKEN` 导致两种认证方式冲突。只保留 `~/.claude/settings.json` 中的 `ANTHROPIC_API_KEY`（settings 会覆盖系统级变量），并删除系统级残留或 `AUTH_TOKEN`。

**Q4：X-M365-Session-Id 是什么？**

网关默认按内容（上下文前缀 / 相似度）自动复用会话；当你希望在客户端侧显式控制会话与云端对话的对应关系时，携带 `X-M365-Session-Id` 请求头，网关直接绑定到该 ID（本地内容指纹不再参与优先级判定）。

**Q5：对话出现串号 / 沙盒污染 / 上下文错乱？**

会话绑定在到期后会自动清除。若本地缓存与云端不同步，可在控制台「对话」页手动删除该云端对话，网关会连同本地绑定一起清理重建。如果使用多账号池或重度 Agent 工具链，建议直接配置 `M365_SESSION_TTL_MINUTES=0`、`M365_CONTEXT_TTL_MINUTES=0`、`M365_CONTEXT_SIMILARITY=1.0`、`M365_CLEANUP_MODE=after_response` 启用完全无状态模式。

**Q6：某个账号触发「每日聊天限额」怎么办？**

网关会自动捕获上游的每日限额提示，将该账号置入多小时冷却（默认 `12` 小时，可在控制台「设置」页调整 `1–48` 小时），并立即无感切换到账号池中的下一个可用账号继续完成请求；冷却到期后账号会自动恢复可用，也可在控制台「账号」页手动清除冷却。

**Q7：上下文窗口（`contextWindow`）设多大合适？**

默认 `128000`（128K）。经 `gpt-5.6-reasoning` 头/中/尾埋针实测，`256000`（256K）和 `512000`（512K）均可稳定无损通过；但 `1050000`（1M，约 4.9 MB WebSocket 帧）会触发微软上游秒断。日常推荐 `128000`–`512000`。

## 贡献指南

PRs Welcome！提交前请留意：

1. Fork 仓库并创建独立分支，一个 PR 聚焦一个问题。
2. 切勿提交任何凭据、cookie、账号缓存、日志或构建产物。
3. 改动 Go 文件前先 `gofmt -w`，提交前跑完 `go test ./...`、`go vet ./...` 与 `go build ./...`。
4. 描述行为变化，涉及新逻辑时附上对应测试。

详见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证

[AGPL-3.0 with Non-Commercial API Relay Restriction](LICENSE)。

**本项目禁止作为付费 API 中继服务使用。** 请勿将本项目用于任何形式的商业 API 转售、付费代理、按量计费服务等。如果你有大量生产级需求，请直接订阅 [Azure OpenAI](https://azure.microsoft.com/en-us/products/ai-services/openai-service) —— 那才是正途。

这条限制纯粹是为了项目存活。一旦出现商业转售，极易引来法律风险导致项目被下架。我不想看到这个项目 GG，希望大家理解并遵守。
