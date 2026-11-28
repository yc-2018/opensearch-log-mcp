# opensearch-log-mcp

只读的 OpenSearch Dashboards 日志查询 MCP（stdio）。给 Agent 用：按 `requestId / 单号 / 商品+货位 / 最近报错` 一键拉日志现场。服务器纯 Python 标准库（无第三方依赖），配置中心基于 pywebview。

## 用发行包（推荐，无需装 Python）
下载 Releases 的 `oslogs-<tag>-windows-x64.zip`，解压后：
```
配置中心.exe              # 双击配置（单文件）
使用说明.txt
config.example.json
server\oslogs-mcp.exe     # MCP 服务器，客户端自动拉起
```
1. 双击 `配置中心.exe`，填 地址/账号/口令/索引/默认时间窗 → 保存（自动写入 `server\config.local.json`）。
2. 在配置中心选客户端（Cursor / Claude 等）点“安装”，MCP 指向 `server\oslogs-mcp.exe`。

## 安装 / 升级（推荐）
- 首次双击 `配置中心.exe`：自动安装到固定目录 `%LOCALAPPDATA%\opensearch-log-mcp` 并从那里启动；配置与客户端都指向该固定目录，**不受解压文件夹名不同影响**。
- 升级：解压新版本、双击其中的 `配置中心.exe` 即可——版本不同则自动覆盖安装（保留 `config.local.json`）再启动，版本相同直接启动。
- 客户端 MCP 指向固定目录的 `%LOCALAPPDATA%\opensearch-log-mcp\server\oslogs-mcp.exe`，无需 Python。

## 从源码
```
初始化环境.bat                              # 建 .venv 并装 pywebview（没装 Python 会提示安装/便携/用 exe）
配置中心.bat                                # 打开配置中心
.venv\Scripts\python.exe server.py          # 运行 MCP 服务器（通常由客户端拉起）
```
> 没有 Python：直接用发行包 exe 即可。`.venv/`、`config.local.json` 已在 `.gitignore`。

## 配置（config.local.json，多数据源）
```json
{
  "default_source": "彩华-生产",
  "sources": [
    {"name":"彩华-生产","url":"http://host:5601","user":"readonly","password":"***","index":"ucien-wms-server-prod2-*","default_window":"3h","enabled":true},
    {"name":"X项目-生产","url":"http://host2:5601","user":"readonly","password":"***","index":"x-*","enabled":false}
  ]
}
```
- `sources[]` 每项：`name / url / user / password / index / default_window / enabled`。
- `default_source`：未指定 `source` 时使用；所有工具都可带可选 `source`（数据源名称）；另有 `list_sources` 列出“已启用”的源。
- 多源且未指定 `source`、又无默认源时，工具返回“请指定 source（可选…）”，AI 会据此询问用户。
- 旧单源扁平配置（仅 `url/user/...`）自动兼容为名为 `default` 的源。
- 优先级：环境变量（作用到默认源）> 文件 > 默认。`config.local.json` 已 gitignore，口令泄露请轮换。

## 工具
| 工具 | 用途 |
|---|---|
| `search_logs` | 自由 Lucene 查询 |
| `by_request_id` | 按 requestId/trace 拉全链路（报错首选） |
| `by_bill_no` | 按单号/任务号 |
| `by_product_bin` | 按商品码+货位码（看库存类型/数量不匹配） |
| `recent_errors` | 最近 ERROR/WARN/500（`min_level`/`only_http_5xx` 降噪） |
| `http_5xx_summary` | 汇总 500：总数 / Top URL |
| `list_sources` | 列出已启用数据源(项目)与默认源；多源时用于确定 `source` |

> 所有工具支持可选 `source`（数据源名称）；不填用默认源。时间参数 `from`/`to` 支持：`now`、`now-3h`、`now-24h`、**`today`**、**`yesterday`**、**`YYYY-MM-DD`（按本地时区整天）**、ISO8601。默认窗口由 `default_window` 决定，可被单次调用覆盖。

## 其它客户端（通用 mcpServers）
```json
{"mcpServers":{"oslogs":{"command":"<path>\\server\\oslogs-mcp.exe","args":[]}}}
```
源码版：`command` 指 `python`，`args` 指 `server.py`。DSH 可用 `@deepseek-ai/dsh-mcp-client` 配置型 bundle（`transport: stdio`）接入。

## 发布
`.github/workflows/release.yml`：打 `v*` 标签即构建并发布单包 `oslogs-<tag>-windows-x64.zip`（含 `server/`、根目录配置中心 exe 等）。

## License
MIT
