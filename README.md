# OpenSearch 日志 MCP

[![CI](https://github.com/yc-2018/opensearch-log-mcp/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yc-2018/opensearch-log-mcp/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/yc-2018/opensearch-log-mcp)](https://github.com/yc-2018/opensearch-log-mcp/releases/latest)

通过本机 stdio 给 Agent 提供 7 个只读日志工具。MCP 服务端和配置中心均由 Go 编译，配置中心内嵌 HTML、CSS、JavaScript 与图标。发行包无需安装 Go、Python 或 Node.js。

![OpenSearch 日志 MCP 配置中心的 Agent 接入页面](docs/images/config-center-agent-setup.png)

## Windows 快速开始

下载并解压 `oslogs-<tag>-windows-x64.zip`，双击唯一的 `配置中心.exe`。首次启动会把 MCP 服务安装到 `%LOCALAPPDATA%\opensearch-log-mcp\server`，之后配置中心的更新不会替换未变化的 MCP 服务。

Windows 可能弹出“Windows 已保护你的电脑”或“打开文件 - 安全警告”，两者都是未签名程序的常规提示，不是病毒。成因是 Windows 给下载文件打上“来自互联网”的标记，而未签名程序没有可信发布者信誉。核对发布页上的 SHA-256 后，在“更多信息”中选择“仍要运行”即可。配置中心启动后会自行删除该标记，因此第二次双击不会再出现提示。彻底消除提示需要给程序做代码签名。本项目使用 [SignPath Foundation](https://signpath.org) 提供的免费开源代码签名，证书由 SignPath Foundation 颁发，发行包由 GitHub Actions 构建后签名，详见 [签名说明](docs/SIGNING.md)。

1. **添加数据源**。双击后直接在进程内的 WebView2 窗口中打开配置中心。填写 OpenSearch Dashboards 的 URL、只读账号、密码、索引模式和默认时间窗。填写账号密码后可点击“加载索引”，从集群里读取可用索引并在下拉框中选择，也可以手动填写索引模式。点击“测试连接”检查登录及索引读取权限，再点击“保存全部”。关闭窗口不会修改已保存的配置。

   ![配置中心的数据源设置页面](docs/images/config-center-data-sources.png)

2. **接入 Agent**。选择“全局”或“当前项目”，找到客户端并点击“一键接入”。项目范围需要先选择文件夹。未检测到的客户端也可确认后写入。
3. **验证**。重载 MCP 或重启 Agent，按客户端要求信任项目或批准服务。检查工具列表，询问“用 oslogs 列出可用数据源”。之后可以尝试“查昨天的错误日志”。
4. **其他客户端**。选择目标范围，点击“复制安装提示词”发给该 Agent。提示词包含当前可执行文件的绝对路径、参数、范围、验证和回滚步骤，要求先备份、保留同名冲突。它不包含日志密码。也可在“使用指南”复制通用 `mcpServers` JSON。客户端需要支持本机 stdio。

### 安装与迁移

- MCP 服务默认安装到 `%LOCALAPPDATA%\opensearch-log-mcp\server`。配置文件保存在 `%LOCALAPPDATA%\..\LocalLow\opensearch-log-mcp\config.local.json`；首次启动会把旧安装目录里的配置复制到这里，旧文件保留作为备份。启动时按 MCP 版本检查服务，同版本直接复用已安装的 MCP。若 Windows 锁定了正在运行的 MCP，配置中心会暂存更新并继续打开。下次启动时完成替换。配置窗口是 Go 进程内嵌的 WebView2，使用系统自带运行时，不读取或写入注册表，不创建窗口地址文件，也不占用单实例锁；再次双击会直接打开新的窗口。窗口只连接本机回环地址，关闭窗口后配置服务退出；Agent 自己启动 MCP 进程。
- 沿用旧版 Windows 发行包的服务程序路径。过去从源码运行的 Agent 若显示“命令不同”，先核对同名条目。确认不再需要后点击“移除”，再用“一键接入”指向新版。原始数据源文件可以通过 `OSB_CONFIG` 指定。
- 便携运行使用 `.\配置中心.exe --portable`，此时请保持程序位置不变。移动目录后需要同步更新 Agent 的启动路径。
- 需要彻底移除时，点击侧栏“一键移除 MCP”并连续确认两次。它会移除已检测 Agent 的全局配置和当前项目中的 oslogs 条目，并删除全部数据源、账号和密码、已安装的 MCP 服务、备份、配置及 WebView2 缓存，完成后自动关闭窗口。其他 MCP 服务、无关文件以及配置中心程序本身保留。
- 密码以明文保存在本机配置文件。请使用只读账户和 HTTPS，限制文件访问权限，勿在聊天中粘贴本机配置。配置中心不会将已保存的密码返回给页面。更换地址或账号时需重新输入密码。

### 常见问题

| 现象 | 原因与处理 |
| --- | --- |
| 双击后弹出“Windows 已保护你的电脑”或“打开文件 - 安全警告” | 未签名程序被 Windows 的下载标记拦截。核对 SHA-256 后选择“仍要运行”，或先右键文件 →“属性”→勾选“解除锁定”，或运行发行包内的 `Unblock.bat`。配置中心启动后会自动清除标记。 |
| 点击“仍要运行”后没有窗口 | 1.1.0 起使用进程内嵌的 WebView2 窗口，不需要外部浏览器。请确认运行的是更新后的 `配置中心.exe`（当前版本的 `--version` 应为 1.1.1），且系统已有 Microsoft Edge WebView2 Runtime。 |
| 提示“配置中心已启动，但没能读取到它的窗口地址” | 1.0.9 及以前版本会这样提示；1.1.0 已移除窗口地址交接，升级后直接双击即可。 |
| 提示“Edge 未响应，因为现有实例正在以提升的权限运行” | 系统里已有管理员权限的 Edge。配置中心已改用独立配置目录，一般不再出现该提示。 |

## Agent 支持

| 可用范围 | 客户端 |
| --- | --- |
| 全局和项目 | Codex、Claude Code、Cursor、VS Code、OpenCode、Gemini CLI、Antigravity、Qwen Code、Qoder、Qoder CN、CodeBuddy Code、Trae、Pi |
| 仅全局 | Claude Desktop、GitHub Copilot CLI、Kiro CLI、WorkBuddy、WorkBuddy AI、DeepSeek Harness |

接入页显示将修改的实际配置文件。配置中心根据客户端分别处理 JSON、JSONC、TOML 和 YAML，保留其他服务。已全局接入时不重复写入项目。项目配置含本机绝对路径，提交前请检查。移除只操作所选范围内的 `oslogs`。

- Codex 写入 `[mcp_servers.oslogs]`。无法安全编辑的内联表会报错并保留原文件。VS Code 使用 `servers`，Copilot CLI 使用 `mcpServers`，OpenCode 使用 `mcp` 的本地命令数组。
- Claude Code 和 CodeBuddy Code 可共享项目根目录的 `.mcp.json`。Qoder 和 Qoder CN 共用项目级 `.qoder/settings.json`。编辑共享文件会影响读取它的其他客户端。
- Pi 使用原生 MCP 的 `mcp.json`。Trae 可能需要启用项目 MCP。DeepSeek Harness 处理现有配置档的 YAML 补丁，可能重新缩进。已由插件管理的条目，请在 DSH 的 Plugins 中处理。
- “已接入”表示本机配置匹配程序路径和参数。服务是否实际加载须在 Agent 内确认。

## 数据源配置

Windows 默认使用 `%LOCALAPPDATA%\..\LocalLow\opensearch-log-mcp\config.local.json`，也可用 `OSB_CONFIG` 或 `--config` 指定其他路径。支持旧版扁平单源配置及下方多源格式。多源时可设置 `default_source`，只有一个启用源时会自动选中。多个启用源且未设置默认时，查询需指定 `source`。修改后请重启 MCP 进程。

```json
{
  "default_source": "生产环境",
  "sources": [
    {
      "name": "生产环境",
      "url": "https://logs.example.com",
      "user": "readonly",
      "password": "REPLACE_PASSWORD",
      "index": "logs-*",
      "default_window": "3h",
      "timeout": 30,
      "verify_tls": true,
      "enabled": true
    }
  ]
}
```

`--config` 优先于 `OSB_CONFIG`。从配置中心指定 `OSB_CONFIG` 后，接入命令也会带上绝对路径。其余环境变量只覆盖 MCP 进程中默认源的字段，未选定默认源时覆盖首项，不写回文件。

| 环境变量 | 用途 |
| --- | --- |
| `OSB_CONFIG` | 本地配置文件路径 |
| `OSB_URL` | Dashboards 基础地址 |
| `OSB_USER`、`OSB_USERNAME` | 用户名 |
| `OSB_PASS`、`OSB_PASSWORD` | 密码 |
| `OSB_INDEX` | 索引模式 |
| `OSB_DEFAULT_WINDOW` | 时间窗，例如 `30m`、`3h`、`7d` |
| `OSB_TIMEOUT` | 请求超时秒数 |
| `OSB_VERIFY_TLS` | 默认校验证书，`false`、`0`、`no`、`off` 关闭 |

## 只读工具

| 工具 | 用途 |
| --- | --- |
| `list_sources` | 列出已启用的数据源及默认源 |
| `search_logs` | Lucene 查询 |
| `by_request_id` | 按 requestId 或 trace 查询调用链 |
| `by_bill_no` | 按业务单号或任务号查询 |
| `by_product_bin` | 按商品码、货位码查询 |
| `recent_errors` | 查询最近 WARN、ERROR 和 HTTP 500 |
| `http_5xx_summary` | 汇总 HTTP 500 及高频 URL |

时间参数支持 `now`、`now-3h`、`today`、`yesterday`、`YYYY-MM-DD` 和 ISO 8601。日期按本机时区解释。

## 源码构建

需要 Go 1.22 或更新版本。配置编辑器使用 go-toml、hujson 和 go.yaml.in/yaml；Windows 窗口使用进程内的 WebView2 绑定 go-webview2，系统需有 WebView2 Runtime。Windows PowerShell 中运行以下命令。

```powershell
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$OutputEncoding = [System.Text.Encoding]::UTF8
go test ./...
go vet ./...
go build -o build/dev/配置中心.exe ./cmd/oslogs-config
.\build\dev\配置中心.exe --portable
```

配置中心 EXE 同时提供 MCP stdio 服务，Agent 接入配置使用同一个 `配置中心.exe`。`--mcp-version` 打印内置 MCP 版本，`--version` 打印配置中心版本。使用 `--mcp --list-tools` 离线列出工具，`--mcp --selftest` 验证默认源的访问权限，使用 `--mcp` 启动 stdio 服务，诊断信息发往 stderr。

GitHub Actions 根据 `vX.Y.Z` 标签或手动指定的版本构建 Windows x64 ZIP，发布构建固定使用已修复安全公告的 Go 1.26.12。提交和每周计划任务会运行跨平台测试、竞态检测及 `govulncheck` 源码扫描。发行 ZIP 附 SHA-256 校验文件。详见 [CI 工作流](.github/workflows/ci.yml) 与 [发行工作流](.github/workflows/release.yml)。

## 参与开发与安全报告

提交问题或改动前，请阅读[贡献指南](CONTRIBUTING.md)。安全漏洞请使用 [GitHub 私密漏洞报告](https://github.com/yc-2018/opensearch-log-mcp/security/advisories/new)。

| 文档 | 内容 |
| --- | --- |
| [CHANGELOG.md](CHANGELOG.md) | 每个版本的功能与修复记录 |
| [CONTRIBUTING.md](CONTRIBUTING.md) | 本地校验方式、图标生成与发布流程 |
| [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) | 社区行为准则与举报方式 |
| [SECURITY.md](SECURITY.md) | 漏洞报告渠道与需要提供的信息 |
| [PRIVACY.md](PRIVACY.md) | 隐私政策 |
| [CODE_SIGNING.md](CODE_SIGNING.md) | 代码签名策略 |
| [docs/SIGNING.md](docs/SIGNING.md) | 签名方案对比与配置步骤 |

问题反馈使用[缺陷报告](.github/ISSUE_TEMPLATE/bug_report.yml)或[功能建议](.github/ISSUE_TEMPLATE/feature_request.yml)模板，使用方法类问题可以发到 [Discussions](https://github.com/yc-2018/opensearch-log-mcp/discussions)。

## 许可证

[MIT](LICENSE)
