# opensearch-log-mcp

一个**只读**的 OpenSearch Dashboards 日志查询 MCP 服务器（stdio 协议，纯 Python 标准库，无第三方依赖）。
给 Agent 用：按 `requestId / 单号 / 商品+货位 / 最近报错` 一句话拉出日志现场，替代“翻代码 + 扫大表”的低效排障。

> 现放到项目根目录 `D:\wms2\opensearch-log-mcp`，**已安装进 DSH profile（profile=desktop，bundle=`@local/opensearch-log-mcp`，link 指向本目录）**，MCP 连接名 `oslogs`。

## 目录

```
opensearch-log-mcp/
├── server.py              # MCP stdio 服务器（核心，无依赖）
├── config.local.json      # 本机真实配置（含账号口令，已在 .gitignore，勿提交）
├── config.example.json    # 配置模板
├── .gitignore
├── README.md
└── dsh-bundle/            # 可直接安装到 DSH 的“仅配置”bundle
    ├── package.json
    └── cordis.patch.yml
```

## 工作方式

对接 OpenSearch Dashboards 的 HTTP API（与浏览器里点 Discover 等价）：

1. `POST {OSB_URL}/auth/login` —— 换取 `security_authentication` Cookie；
2. `POST {OSB_URL}/api/console/proxy?path=<index>/_search&method=POST` —— 执行 `_search` DSL。

- 单次登录、Cookie 复用；遇 401/403 自动重登一次。
- 只读：只调用 `_search`，不写任何数据。

## 配置

优先级：**环境变量 > `OSB_CONFIG` 指向文件 > `config.local.json`**。

| 变量 | 说明 | 默认 |
|---|---|---|
| `OSB_URL` | Dashboards 地址 | `http://localhost:5601` |
| `OSB_USER` / `OSB_USERNAME` | 账号 | —（必填，或用配置文件） |
| `OSB_PASS` / `OSB_PASSWORD` | 口令 | — |
| `OSB_INDEX` | 默认索引 pattern | `ucien-wms-server-prod2-*` |
| `OSB_TIMEOUT` | 请求超时秒 | `30` |
| `OSB_VERIFY_TLS` | https 校验（`false` 关闭） | `true` |
| `OSB_CONFIG` | 本地配置文件路径 | `<同目录>/config.local.json` |

`config.local.json` 示例见 `config.example.json`。

### 安全建议
- 生产建议用**只读账号**（限 `*-prod2-*` 读权限），不要长期用 `admin` 超级账号。
- `config.local.json` 已加入 `.gitignore`，**不要提交**；口令曾出现在聊天中的，请尽快轮换。

## 内置工具

| 工具 | 用途 |
|---|---|
| `search_logs` | 自由 Lucene 查询（`query_string`），可指定时间范围/字段/条数 |
| `by_request_id` | 按 requestId/trace 拉全链路日志（匹配 `mdc_rqid`、`mdc_parent_rqid`、消息内 id）——**报错首选** |
| `by_bill_no` | 按业务单号/任务号（如 `ASR261127000001`、`CPK...`）查日志 |
| `by_product_bin` | 按商品码 + 货位码查（如 `28020297` + `01100111`），适合看 `StockOperateUtil` 的库存类型/数量不匹配 |
| `recent_errors` | 列最近 ERROR/WARN/HTTP-500 日志（可按 `appname` 过滤），用于发现失败 requestId |

通用参数：`from`/`to` 支持 `now`、`now-3h`、`now-24h`、ISO8601（如 `2026-11-27T06:00:00Z`）；`size` ≤ 200；`message_max` 默认 4000（0 = 最多 50000），防止把上 MB 的响应体灌进上下文。

## 手动运行 / 自检

```powershell
$py = 'C:\Users\you\.dsh\dsh-runtimes\dsh-primary-runtime\dependencies\python\python.exe'
$srv = 'D:\wms2\opensearch-log-mcp\server.py'

# 1) 列出工具
& $py $srv --list-tools

# 2) 连通性 + 查询自检（会真查一次日志）
& $py $srv --selftest

# 3) 直接跑 MCP（stdio，通常由客户端拉起，无需手动）
& $py $srv
```

## 注册到 DSH（配置型 bundle）

`dsh-bundle/` 已按 DSH 的“仅配置 bundle”写好：`package.json`（`dsh.bundle.patch`）+ `cordis.patch.yml`（`transport: stdio` 拉起 `server.py`）。
**已用 `plugin_manager` 安装进 profile（desktop）**，profile `package.json` 的 `dsh.profile.bundles` 已含 `@local/opensearch-log-mcp`，依赖为 `link:D:/wms2/opensearch-log-mcp/dsh-bundle`。装好后出现 `mcp__oslogs__by_request_id` 等工具（当前会话的工具清单在下一轮/新会话生效）。

`dsh-bundle/cordis.patch.yml` 关键内容：

```yaml
- insert:
    - id: opensearch-logs-mcp
      name: '@deepseek-ai/dsh-mcp-client'
      config:
        serverName: oslogs
        transport: stdio
        command: 'C:/Users/you/.dsh/dsh-runtimes/dsh-primary-runtime/dependencies/python/python.exe'
        args: ['D:/wms2/opensearch-log-mcp/server.py']
        env:
          OSB_URL: 'http://localhost:5601'
          OSB_INDEX: 'ucien-wms-server-prod2-*'
          OSB_CONFIG: 'D:/wms2/opensearch-log-mcp/config.local.json'
        failOnStartupError: true
```

装好后应出现 `mcp__oslogs__by_request_id` 等工具。

### 其他 MCP 客户端（通用 `mcpServers` 写法）

```json
{
  "mcpServers": {
    "oslogs": {
      "command": "C:/Users/you/.dsh/dsh-runtimes/dsh-primary-runtime/dependencies/python/python.exe",
      "args": ["D:/wms2/opensearch-log-mcp/server.py"],
      "env": {
        "OSB_URL": "http://localhost:5601",
        "OSB_INDEX": "ucien-wms-server-prod2-*",
        "OSB_USER": "<readonly-user>",
        "OSB_PASS": "<password>"
      }
    }
  }
}
```

## 典型用法（本次故障为例）

```
by_request_id  request_id=3057869775344060449  from=now-24h
```
即可看到：`POST /wms/api/task/storeReturnTask/finishByType` → 生成 `STORE_RTN_RECEIVE/LACK` → `STOCK_DEC` 占货时 `StockOperateUtil` 打印
「库存 `stockType=STOCK_TYPE:RTN` vs 占货要求 `STOCK_TYPE:NORMAL`」→ `500 商品code为:28020297...货位code为:01100111的库存信息不存在`。

配合数据库（`dbsync` 的 `wms_prod_2` 等）一次核对，即可定位“哪条数据错、怎么修”。

## 配置中心（图形界面，参考 `D:\myData\数据库同步\mcp`）

双击 `配置中心.bat` 打开桌面“配置中心”（pywebview）：
- **连接配置**：填 Dashboards 地址 / 账号 / 口令 / 索引 / 默认时间窗，点“保存配置”写入同目录 `config.local.json`，点“测试连接”验证；`server.py` 启动时自动读取该文件（无需在客户端里塞 env）。
- **agent 安装**：自动探测本机 Codex / Claude / Cursor / VS Code / OpenCode / Gemini / Qwen / Qoder / Trae 等，一键全局/项目安装或卸载 `oslogs`。
- **DSH**：本项目已用插件 bundle（`@local/opensearch-log-mcp`）接入；配置中心检测到该 bundle 时会把 DSH 显示为“已安装”，不会重复写入，启停/卸载请在 DSH 的 Plugins 里操作。

> 图形界面依赖 `pywebview`：若 `python -c "import webview"` 失败，请 `pip install pywebview`（或让 `配置中心.bat` 使用一个已装的 Python / 本地 `.venv`）。后端逻辑（配置读写、测试连接、各客户端安装）不依赖 webview，可用 Python 直接调用 `ConfiguratorApi`。

## 降噪与 500 汇总

- `recent_errors` 支持 `min_level`（DEBUG/INFO/WARN/ERROR）、`only_http_5xx`、`include_http_5xx`，用于降噪。
- `http_5xx_summary`：汇总时间窗内 HTTP 500 —— 总数、不同 URL、Top URL 计数（从响应日志 `URL=...` 解析），快速定位哪个接口在报错。
- 默认时间窗由 `config.local.json` 的 `default_window`（如 `3h`）控制，可被单次调用的 `from/to` 覆盖。

## 发布（GitHub Actions）

`.github/workflows/release.yml`：打 `v*` 标签（或手动运行并填 tag）即触发，在 **windows-latest** 上：
1. `PyInstaller` 构建 `oslogs-mcp`（onedir，主产物）与 `oslogs-mcp-onefile`（单文件 exe）；
2. 尽力构建 `oslogs-configurator`（pywebview 配置中心 exe，失败不影响主产物）；
3. 打包为 `*-<tag>-windows-x64.zip`；
4. 用 `softprops/action-gh-release` 创建/更新 **GitHub Release** 并上传这些 zip。

用法：
```bash
git tag v1.0.0
git push origin v1.0.0
```
> 约定仓库根目录即本项目（`server.py` 在根）。若项目在子目录，给各 step 加 `working-directory`。
> 发行包内的 `config.example.json` 复制为 `config.local.json` 并填好即可用；exe 会读取**同级**的 `config.local.json`。
