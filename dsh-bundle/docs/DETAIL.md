# OpenSearch 日志查询 MCP

只读地连接 OpenSearch Dashboards（标准 `_search`），把下列工具提供给 Agent：

- `by_request_id` — 按 requestId/trace 拉全链路日志（报错首选）
- `by_bill_no` — 按业务单号/任务号检索
- `by_product_bin` — 按商品码 + 货位码检索（看库存类型/数量不匹配）
- `recent_errors` — 最近 ERROR/WARN/500，发现失败 requestId
- `search_logs` — 自由 Lucene 查询

实现：`D:\wms2\opensearch-log-mcp\server.py`（stdio，纯标准库无依赖）。
配置：`config.local.json`（含账号口令，本地 .gitignore，不随包分发）。请使用只读账号。

![日志检索示意图](preview.svg)
