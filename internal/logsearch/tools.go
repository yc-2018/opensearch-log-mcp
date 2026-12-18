package logsearch

import "encoding/json"

var tools = []map[string]any{
	{"name": "search_logs", "description": "Run a free-form Lucene/query_string search against the OpenSearch log index within a time range. Returns timestamp/level/logger/requestId/message hits.", "inputSchema": schema(map[string]any{
		"query":         prop("string", "Lucene query_string, e.g. 'level:ERROR AND \"库存信息不存在\"' or '28020297'"),
		"from":          prop("string", "start, e.g. 'now-3h', 'today', or '2026-11-27T06:00:00Z'. Default from source default_window"),
		"to":            prop("string", "end, e.g. 'now' or ISO time. Default now"),
		"index_pattern": prop("string", "index pattern, default from config"),
		"size":          prop("integer", "max hits (<=200), default 50"),
		"sort":          enumProp("string", []string{"asc", "desc"}, "time order, default desc"),
		"fields":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "OpenSearch _source fields. Defaults to timestamp, level, logger, requestId, app and message fields"},
		"message_max":   prop("integer", "truncate message length, default 4000; 0 = up to 50000")}, "query")},
	{"name": "by_request_id", "description": "Fetch log lines for one requestId / trace (matches mdc_rqid, mdc_parent_rqid or the id in messages). Sorted ascending. Best first call for a reported error.", "inputSchema": schema(map[string]any{"request_id": prop("string", "requestId / trace id"), "rqid": prop("string", "Alias for request_id"), "from": prop("string", "default now-24h"), "to": prop("string", "default now"), "index_pattern": prop("string", "override index pattern"), "size": prop("integer", "max hits"), "message_max": prop("integer", "truncate length")}, "request_id")},
	{"name": "by_bill_no", "description": "Find log lines mentioning a business bill/task number (e.g. ASR261127000001, CPK..., SET...).", "inputSchema": schema(map[string]any{"bill_no": prop("string", "business bill/task number"), "bill_number": prop("string", "Alias for bill_no"), "from": prop("string", "default now-72h"), "to": prop("string", "default now"), "index_pattern": prop("string", "override index pattern"), "size": prop("integer", "max hits"), "message_max": prop("integer", "truncate length")}, "bill_no")},
	{"name": "by_product_bin", "description": "Find log lines mentioning a product code and/or bin code (e.g. product 28020297 + bin 01100111). Useful to see stock-type / quantity mismatches in StockOperateUtil diagnostics.", "inputSchema": schema(map[string]any{"product_code": prop("string", "product code"), "bin_code": prop("string", "bin/location code"), "from": prop("string", "default now-24h"), "to": prop("string", "default now"), "index_pattern": prop("string", "override index pattern"), "size": prop("integer", "max hits"), "message_max": prop("integer", "truncate length")})},
	{"name": "recent_errors", "description": "List recent error lines to discover failing requestIds. By default WARN+ERROR plus HTTP-500 responses; tune with min_level / only_http_5xx / include_http_5xx and appname.", "inputSchema": schema(map[string]any{"app": prop("string", "appname, e.g. wms-server-prod2"), "from": prop("string", "default from source default_window"), "to": prop("string", "default now"), "min_level": enumProp("string", []string{"DEBUG", "INFO", "WARN", "ERROR"}, "minimum severity, default WARN"), "only_http_5xx": prop("boolean", "only HTTP 500 responses matching Internal Server Error"), "include_http_5xx": prop("boolean", "also include HTTP 500 responses, default true"), "index_pattern": prop("string", "override index pattern"), "size": prop("integer", "max hits"), "message_max": prop("integer", "truncate length")})},
	{"name": "http_5xx_summary", "description": "Summarize HTTP 500 responses in a window: total count, distinct URLs, and top URLs by count (URLs are parsed from response log 'URL=...'). Use to spot which endpoints are failing.", "inputSchema": schema(map[string]any{"app": prop("string", "appname, e.g. wms-server-prod2"), "from": prop("string", "default from source default_window"), "to": prop("string", "default now"), "index_pattern": prop("string", "override index pattern"), "sample": prop("integer", "max docs sampled for URL counts (<=3000), default 1000")})},
	{"name": "list_sources", "description": "列出已启用的数据源(项目)以及默认源；多源时用它确定 source 参数。", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}, "required": []string{}}},
}

var sourceProperty = map[string]any{"type": "string", "description": "数据源(项目)名称；不填用默认源；不确定时先调用 list_sources，或询问用户"}

func ToolDefinitions() []map[string]any {
	encoded, err := json.Marshal(tools)
	if err != nil {
		return nil
	}
	var cloned []map[string]any
	if json.Unmarshal(encoded, &cloned) != nil {
		return nil
	}
	return cloned
}
func schema(properties map[string]any, required ...string) map[string]any {
	properties["source"] = sourceProperty
	result := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		result["required"] = required
	}
	return result
}
func prop(kind, description string) map[string]any {
	return map[string]any{"type": kind, "description": description}
}
func enumProp(kind string, values []string, description string) map[string]any {
	return map[string]any{"type": kind, "enum": values, "description": description}
}
