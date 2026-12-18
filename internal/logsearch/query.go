package logsearch

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yc-2018/opensearch-log-mcp/internal/config"
)

const (
	MaxSize           = 200
	DefaultMessageMax = 4000
	MaxMessageMax     = 50000
)

var DefaultFields = []string{"@timestamp", "level", "logger_name", "mdc_rqid", "mdc_parent_rqid", "appname", "message"}

func BuildDSL(query map[string]any, from, to string, size int, sortOrder string, fields []string) (map[string]any, error) {
	if size < 1 {
		size = 1
	}
	if size > MaxSize {
		size = MaxSize
	}
	if sortOrder != "asc" {
		sortOrder = "desc"
	}
	filter, err := TimeFilter(from, to, 3, time.Now(), time.Local)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		fields = DefaultFields
	}
	return map[string]any{"size": size, "track_total_hits": true,
		"sort":    []any{map[string]any{"@timestamp": map[string]any{"order": sortOrder}}},
		"query":   map[string]any{"bool": map[string]any{"filter": []any{filter}, "must": []any{query}}},
		"_source": fields}, nil
}

func NormalizeSize(v any) int {
	n, ok := asInt(v)
	if !ok {
		n = 50
	}
	if n < 1 {
		return 1
	}
	if n > MaxSize {
		return MaxSize
	}
	return n
}
func messageLimit(v any) int {
	n, ok := asInt(v)
	if !ok {
		n = DefaultMessageMax
	}
	if n <= 0 {
		n = MaxMessageMax
	}
	if n > MaxMessageMax {
		n = MaxMessageMax
	}
	return n
}
func asInt(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	case json.Number:
		n, e := strconv.Atoi(string(x))
		return n, e == nil
	case string:
		n, e := strconv.Atoi(x)
		return n, e == nil
	}
	return 0, false
}

func Shape(resp map[string]any, index string, messageMax int) map[string]any {
	hitsObj, _ := resp["hits"].(map[string]any)
	rawHits, _ := hitsObj["hits"].([]any)
	var total any
	switch t := hitsObj["total"].(type) {
	case map[string]any:
		total = t["value"]
	default:
		total = t
	}
	out := make([]map[string]any, 0, len(rawHits))
	for _, raw := range rawHits {
		h, _ := raw.(map[string]any)
		s, _ := h["_source"].(map[string]any)
		msg := s["message"]
		if text, ok := msg.(string); ok && messageMax > 0 && len(text) > messageMax {
			if runes := []rune(text); len(runes) > messageMax {
				msg = string(runes[:messageMax]) + fmt.Sprintf(" ...[truncated %d chars]", len(runes)-messageMax)
			}
		}
		out = append(out, map[string]any{"ts": s["@timestamp"], "level": s["level"], "logger": s["logger_name"], "rqid": s["mdc_rqid"], "parent_rqid": s["mdc_parent_rqid"], "app": s["appname"], "message": msg})
	}
	result := map[string]any{"index": index, "total": total, "returned": len(out), "hits": out}
	if n, ok := asInt(total); ok && n > len(out) {
		result["note"] = fmt.Sprintf("only first %d of %s hits returned; narrow the time range or raise size (max %d)", len(out), strconv.Itoa(n), MaxSize)
	}
	return result
}

func truthy(v any) bool {
	if v == nil {
		return false
	}
	if b, ok := v.(bool); ok {
		return b
	}
	s := strings.ToLower(fmt.Sprint(v))
	return s == "1" || s == "true" || s == "yes" || s == "on"
}
func strArg(args map[string]any, keys ...string) string {
	for _, k := range keys {
		if args[k] == nil {
			continue
		}
		if v := strings.TrimSpace(fmt.Sprint(args[k])); v != "" {
			return v
		}
	}
	return ""
}
func querySearchLogs(args map[string]any) (map[string]any, error) {
	q := strArg(args, "query")
	if q == "" {
		return nil, fmt.Errorf("query is required")
	}
	return map[string]any{"query_string": map[string]any{"query": q, "analyze_wildcard": true}}, nil
}
func queryRequest(args map[string]any) (map[string]any, error) {
	rid := strArg(args, "request_id", "rqid")
	if rid == "" {
		return nil, fmt.Errorf("request_id is required")
	}
	return map[string]any{"bool": map[string]any{"minimum_should_match": 1, "should": []any{map[string]any{"term": map[string]any{"mdc_rqid": rid}}, map[string]any{"term": map[string]any{"mdc_parent_rqid": rid}}, map[string]any{"query_string": map[string]any{"query": fmt.Sprintf("\"%s\"", rid)}}}}}, nil
}
func queryBill(args map[string]any) (map[string]any, error) {
	bn := strArg(args, "bill_no", "bill_number")
	if bn == "" {
		return nil, fmt.Errorf("bill_no is required")
	}
	return map[string]any{"bool": map[string]any{"minimum_should_match": 1, "should": []any{map[string]any{"match_phrase": map[string]any{"message": bn}}, map[string]any{"query_string": map[string]any{"query": fmt.Sprintf("\"%s\"", bn)}}}}}, nil
}
func queryProductBin(args map[string]any) (map[string]any, error) {
	pc, bc := strArg(args, "product_code"), strArg(args, "bin_code")
	if pc == "" && bc == "" {
		return nil, fmt.Errorf("at least one of product_code / bin_code is required")
	}
	must := []any{}
	if pc != "" {
		must = append(must, map[string]any{"query_string": map[string]any{"query": fmt.Sprintf("\"%s\"", pc)}})
	}
	if bc != "" {
		must = append(must, map[string]any{"query_string": map[string]any{"query": fmt.Sprintf("\"%s\"", bc)}})
	}
	return map[string]any{"bool": map[string]any{"must": must}}, nil
}
func queryRecent(args map[string]any) map[string]any {
	only := truthy(args["only_http_5xx"])
	var inner map[string]any
	if only {
		inner = map[string]any{"match_phrase": map[string]any{"message": "Internal Server Error"}}
	} else {
		ml := strings.ToUpper(strArg(args, "min_level"))
		if ml == "" {
			ml = "WARN"
		}
		threshold := map[string]int{"TRACE": 5000, "DEBUG": 10000, "INFO": 20000, "WARN": 30000, "ERROR": 40000}[ml]
		if threshold == 0 {
			threshold = 30000
		}
		should := []any{map[string]any{"range": map[string]any{"level_value": map[string]any{"gte": threshold}}}}
		if truthy(args["include_http_5xx"]) || args["include_http_5xx"] == nil {
			should = append(should, map[string]any{"match_phrase": map[string]any{"message": "Internal Server Error"}})
		}
		inner = map[string]any{"bool": map[string]any{"minimum_should_match": 1, "should": should}}
	}
	if app := strArg(args, "app"); app != "" {
		return map[string]any{"bool": map[string]any{"must": []any{inner}, "filter": []any{map[string]any{"match_phrase": map[string]any{"appname": app}}}}}
	}
	return inner
}

func RunSearch(client *Client, src config.Source, query map[string]any, args map[string]any) (map[string]any, error) {
	index := strArg(args, "index_pattern")
	if index == "" {
		index = src.Index
	}
	size := NormalizeSize(args["size"])
	order := strings.ToLower(strArg(args, "sort"))
	if order != "asc" {
		order = "desc"
	}
	fields := DefaultFields
	switch raw := args["fields"].(type) {
	case []any:
		fields = []string{}
		for _, v := range raw {
			fields = append(fields, fmt.Sprint(v))
		}
	case []string:
		fields = append([]string(nil), raw...)
	}
	from := strArg(args, "from")
	if from == "" {
		from = defaultFrom(src)
	}
	to := strArg(args, "to")
	dsl, err := BuildDSL(query, from, to, size, order, fields)
	if err != nil {
		return nil, err
	}
	resp, err := client.Search(index, dsl)
	if err != nil {
		return nil, err
	}
	return Shape(resp, index, messageLimit(args["message_max"])), nil
}

func RunHTTP5xx(client *Client, src config.Source, args map[string]any) (map[string]any, error) {
	index := strArg(args, "index_pattern")
	if index == "" {
		index = src.Index
	}
	sample, validSample := asInt(args["sample"])
	if !validSample {
		sample = 1000
	}
	if sample < 1 {
		sample = 1
	}
	if sample > 3000 {
		sample = 3000
	}
	from := strArg(args, "from")
	if from == "" {
		from = defaultFrom(src)
	}
	filter, err := TimeFilter(from, strArg(args, "to"), 3, time.Now(), time.Local)
	if err != nil {
		return nil, err
	}
	filters := []any{filter}
	if app := strArg(args, "app"); app != "" {
		filters = append(filters, map[string]any{"match_phrase": map[string]any{"appname": app}})
	}
	dsl := map[string]any{"size": sample, "track_total_hits": true, "sort": []any{map[string]any{"@timestamp": map[string]any{"order": "desc"}}}, "query": map[string]any{"bool": map[string]any{"must": []any{map[string]any{"match_phrase": map[string]any{"message": "Internal Server Error"}}}, "filter": filters}}, "_source": []string{"@timestamp", "message", "appname"}}
	resp, err := client.Search(index, dsl)
	if err != nil {
		return nil, err
	}
	h, _ := resp["hits"].(map[string]any)
	raw, _ := h["hits"].([]any)
	var total any
	if t, ok := h["total"].(map[string]any); ok {
		total = t["value"]
	} else {
		total = h["total"]
	}
	var urls, apps counter
	recent := []map[string]any{}
	re := regexp.MustCompile(`URL=(\S+)`)
	for _, r := range raw {
		hit, _ := r.(map[string]any)
		s, _ := hit["_source"].(map[string]any)
		m, _ := s["message"].(string)
		u := "(unknown)"
		if x := re.FindStringSubmatch(m); len(x) > 1 {
			u = x[1]
		}
		urls.add(u)
		a := strArg(s, "appname")
		if a == "" {
			a = "?"
		}
		apps.add(a)
		if len(recent) < 5 {
			recent = append(recent, map[string]any{"ts": s["@timestamp"], "url": u})
		}
	}
	out := map[string]any{
		"index": index, "total_5xx": total, "sampled": len(raw),
		"distinct_urls": len(urls.keys), "top_urls": urls.top("url", 20),
		"top_apps": apps.top("app", 10), "recent": recent,
	}
	if n, ok := asInt(total); ok && n > len(raw) {
		out["note"] = fmt.Sprintf("sampled first %d of %s 5xx responses; counts are within the sample", len(raw), strconv.Itoa(n))
	}
	return out, nil
}
func defaultFrom(src config.Source) string {
	window := strings.TrimSpace(src.DefaultWindow)
	if window == "" {
		window = config.DefaultWindow
	}
	return "now-" + window
}

// Ties follow the first occurrence in the newest-first OpenSearch sample.
type counter struct {
	counts map[string]int
	keys   []string
}

func (c *counter) add(key string) {
	if c.counts == nil {
		c.counts = make(map[string]int)
	}
	if c.counts[key] == 0 {
		c.keys = append(c.keys, key)
	}
	c.counts[key]++
}

func (c counter) top(field string, limit int) []map[string]any {
	sort.SliceStable(c.keys, func(i, j int) bool {
		return c.counts[c.keys[i]] > c.counts[c.keys[j]]
	})
	items := make([]map[string]any, 0, min(limit, len(c.keys)))
	for _, k := range c.keys[:cap(items)] {
		items = append(items, map[string]any{field: k, "count": c.counts[k]})
	}
	return items
}
