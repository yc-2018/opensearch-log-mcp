# opensearch-log-mcp

为 AI Agent 提供只读 OpenSearch Dashboards 日志查询的 MCP Server，通过 stdio 通信。Go 标准库实现，无 Python、Node.js 或额外运行时依赖。Windows 发行包包含单文件配置中心和 MCP 服务端。

## Windows 发行包

下载 `oslogs-<tag>-windows-x64.zip` 并解压，双击 `配置中心.exe`。首次启动会安装到 `%LOCALAPPDATA%\opensearch-log-mcp`，保留原有配置，然后打开配置中心。

1. 在“数据源”页面填写 Dashboards 地址、只读账号、口令、索引 pattern 和默认时间窗，保存并测试连接。
2. 在“MCP 接入”页面选择已识别的 Agent，选择全局或当前项目安装。
3. 配置后重新加载或重启 Agent。未知 Agent 可以复制页面里的安装提示词，让 Agent 按自己的官方配置格式添加 MCP。

配置中心与服务端都由 Go 编译为 Windows 可执行文件。服务器配置保存在 `%LOCALAPPDATA%\opensearch-log-mcp\server\config.local.json`。

## 从源码运行

需要 Go 1.22 或更新版本。

```powershell
go test ./...
go build -o oslogs-mcp.exe ./cmd/oslogs-mcp
go build -ldflags "-H=windowsgui" -o 配置中心.exe ./cmd/oslogs-config
```

直接运行 MCP 服务端：

```powershell
.\oslogs-mcp.exe
.\oslogs-mcp.exe --list-tools
.\oslogs-mcp.exe --selftest
```

配置中心从可执行文件所在目录读取 `config.local.json`，如果目录下存在 `server` 子目录则优先读取 `server\config.local.json`。设置 `OSB_CONFIG` 可指定另一配置文件。

## 配置格式

```json
{
  "default_source": "生产环境",
  "sources": [
    {
      "name": "生产环境",
      "url": "http://localhost:5601",
      "user": "readonly",
      "password": "替换为只读账号口令",
      "index": "ucien-wms-server-prod2-*",
      "default_window": "3h",
      "enabled": true
    }
  ]
}
```

支持旧版扁平单源配置，升级会保留已存在的 `config.local.json`。环境变量可以覆盖默认源对应字段，优先级高于文件。

| 变量 | 含义 |
|---|---|
| `OSB_CONFIG` | 配置文件路径 |
| `OSB_URL` | Dashboards 地址 |
| `OSB_USER`、`OSB_USERNAME` | 用户名 |
| `OSB_PASS`、`OSB_PASSWORD` | 密码 |
| `OSB_INDEX` | 索引 pattern |
| `OSB_DEFAULT_WINDOW` | 默认时间窗 |
| `OSB_TIMEOUT` | 请求超时秒数 |
| `OSB_VERIFY_TLS` | TLS 验证，`false`、`0`、`no`、`off` 关闭 |

配置中心在本机随机端口启动短时 HTTP 服务，只监听 `127.0.0.1`，关闭页面后空闲一段时间自动退出。MCP Server 使用 stdio，不向 stdout 输出日志。

## MCP 工具

- `search_logs`：Lucene 查询
- `by_request_id`：按 requestId 或 trace 查询调用链
- `by_bill_no`：按业务单号或任务号查询
- `by_product_bin`：按商品码和货位查询
- `recent_errors`：查询最近 WARN、ERROR 和 HTTP 500
- `http_5xx_summary`：统计 HTTP 500 并汇总高频 URL
- `list_sources`：列出已启用数据源

时间参数支持 `now`、`now-3h`、`now-24h`、`today`、`yesterday`、`YYYY-MM-DD` 和 ISO8601。日期按本机时区解释。

## Agent 配置

配置中心支持 Codex、Claude Code、OpenCode、Qoder、Qoder CN、WorkBuddy/CodeBuddy、Pi、DeepSeek Harness、Cursor、Trae、VS Code Copilot、Gemini CLI 和 Qwen Code。格式适配依据各客户端 MCP 配置结构，写入时保留其他配置项；Codex 使用 TOML，DeepSeek Harness 使用 patch YAML，其他客户端按其 JSON 格式处理。可安装到全局配置或当前项目。未知客户端可用一键复制的 Agent 提示词手动配置。

## 发布

推送 `v*` 标签或在 GitHub Actions 手动运行，会构建 Windows x64 单包。`.github/workflows/release.yml` 仅使用 Go 工具链。

## License

MIT
