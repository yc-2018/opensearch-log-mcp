#!/usr/bin/env python
# -*- coding: utf-8 -*-
"""
OpenSearch Dashboards log-query MCP server (stdio, dependency-free).

Exposes read-only log search tools to an MCP client so an agent can triage
WMS/DPS errors by requestId / bill number / product+bin / recent errors.

Protocol : MCP over stdio (JSON-RPC 2.0, one JSON object per line).
Transport: OpenSearch Dashboards HTTP API:
             POST {OSB_URL}/auth/login           (obtain security cookie)
             POST {OSB_URL}/api/console/proxy?... (run _search DSL)

Config precedence (high -> low):
  env  OSB_URL / OSB_USER(OSB_USERNAME) / OSB_PASS(OSB_PASSWORD) /
       OSB_INDEX / OSB_TIMEOUT / OSB_VERIFY_TLS / OSB_CONFIG
  file pointed by OSB_CONFIG (default: <this dir>/config.local.json)

Run:
  python server.py            # serve MCP over stdio
  python server.py --selftest # run one query and print result (no MCP)
  python server.py --list-tools
"""
import sys, os, io, json, re, ssl, time, datetime
import urllib.request, urllib.parse, urllib.error, http.cookiejar
from collections import Counter

VERSION = "1.0.0"
SERVER_NAME = "opensearch-logs"

DEFAULTS = {
    "url": "http://localhost:5601",
    "user": "",
    "password": "",
    "index": "ucien-wms-server-prod2-*",
    "default_window": "3h",
    "timeout": 30,
    "verify_tls": True,
}

DEFAULT_FIELDS = ["@timestamp", "level", "logger_name", "mdc_rqid", "mdc_parent_rqid", "appname", "message"]
MAX_SIZE = 200
DEFAULT_MESSAGE_MAX = 4000
MAX_MESSAGE_MAX = 50000  # absolute cap; message_max=0 => this cap


# --------------------------------------------------------------------------- #
# config
# --------------------------------------------------------------------------- #
def load_config():
    cfg = dict(DEFAULTS)
    path = os.environ.get("OSB_CONFIG")
    if not path:
        if getattr(sys, "frozen", False):
            base_dir = os.path.dirname(os.path.abspath(sys.executable))
        else:
            base_dir = os.path.dirname(os.path.abspath(__file__))
        path = os.path.join(base_dir, "config.local.json")
    if os.path.isfile(path):
        try:
            with open(path, "r", encoding="utf-8") as f:
                data = json.load(f)
            for k in ("url", "user", "password", "index", "default_window", "timeout", "verify_tls"):
                if k in data and data[k] is not None:
                    cfg[k] = data[k]
        except Exception as e:  # noqa
            log_err("warn: failed to read config file %s: %s" % (path, e))
    # env overrides
    if os.environ.get("OSB_URL"):
        cfg["url"] = os.environ["OSB_URL"]
    u = os.environ.get("OSB_USER") or os.environ.get("OSB_USERNAME")
    if u:
        cfg["user"] = u
    p = os.environ.get("OSB_PASS") or os.environ.get("OSB_PASSWORD")
    if p:
        cfg["password"] = p
    if os.environ.get("OSB_INDEX"):
        cfg["index"] = os.environ["OSB_INDEX"]
    if os.environ.get("OSB_DEFAULT_WINDOW"):
        cfg["default_window"] = os.environ["OSB_DEFAULT_WINDOW"]
    if os.environ.get("OSB_TIMEOUT"):
        cfg["timeout"] = int(os.environ["OSB_TIMEOUT"])
    if os.environ.get("OSB_VERIFY_TLS"):
        cfg["verify_tls"] = os.environ["OSB_VERIFY_TLS"].lower() not in ("0", "false", "no", "off")
    cfg["url"] = cfg["url"].rstrip("/")
    return cfg


# --------------------------------------------------------------------------- #
# http client
# --------------------------------------------------------------------------- #
class OSBClient:
    def __init__(self, cfg):
        self.cfg = cfg
        self.cj = http.cookiejar.CookieJar()
        handlers = [urllib.request.HTTPCookieProcessor(self.cj)]
        if cfg["url"].lower().startswith("https") and not cfg.get("verify_tls", True):
            ctx = ssl._create_unverified_context()
            handlers.append(urllib.request.HTTPSHandler(context=ctx))
        self.opener = urllib.request.build_opener(*handlers)
        self._logged_in = False

    def _post(self, url, obj):
        data = json.dumps(obj).encode("utf-8")
        req = urllib.request.Request(url, data=data, method="POST")
        req.add_header("Content-Type", "application/json")
        req.add_header("osd-xsrf", "true")
        with self.opener.open(req, timeout=self.cfg["timeout"]) as r:
            return r.status, r.read().decode("utf-8", "replace")

    def login(self):
        if not self.cfg["user"] or not self.cfg["password"]:
            raise RuntimeError("OpenSearch credentials missing: set OSB_USER/OSB_PASS or config.local.json")
        st, body = self._post(self.cfg["url"] + "/auth/login",
                              {"username": self.cfg["user"], "password": self.cfg["password"]})
        if st != 200:
            raise RuntimeError("login failed HTTP %s: %s" % (st, body[:200]))
        self._logged_in = True

    def search(self, index, dsl):
        if not self._logged_in:
            self.login()
        path = urllib.parse.quote(index + "/_search", safe="")
        url = self.cfg["url"] + "/api/console/proxy?path=" + path + "&method=POST"
        for attempt in (1, 2):
            try:
                st, body = self._post(url, dsl)
            except urllib.error.HTTPError as e:
                st, body = e.code, e.read().decode("utf-8", "replace")
            if st in (401, 403) and attempt == 1:
                self.login()  # stale cookie -> re-auth once
                continue
            if st != 200:
                raise RuntimeError("search failed HTTP %s: %s" % (st, body[:400]))
            return json.loads(body)
        raise RuntimeError("search failed after re-auth")


# --------------------------------------------------------------------------- #
# time helpers
# --------------------------------------------------------------------------- #
def _utcnow():
    return datetime.datetime.now(datetime.timezone.utc)


def _naive_local_to_utc_z(dt):
    # dt 视为本地时间(naive)，换成 UTC 的 Z 字符串
    return datetime.datetime.fromtimestamp(dt.timestamp(), tz=datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def parse_bound(s, default_offset_hours=3, is_end=False):
    """Accept: now / now-3h / now-24h / today / yesterday / YYYY-MM-DD[ HH:MM:SS] / ISO8601(Z或时区)。
    today/yesterday/纯日期按本地时区整天(开始或次日开始)换算为 UTC。"""
    if s is None or s == "":
        t = _utcnow() if is_end else (_utcnow() - datetime.timedelta(hours=default_offset_hours))
        return t.strftime("%Y-%m-%dT%H:%M:%SZ")
    raw = str(s).strip()
    low = raw.lower()
    if low == "now":
        return _utcnow().strftime("%Y-%m-%dT%H:%M:%SZ")
    if low in ("today", "yesterday"):
        base = datetime.datetime.now()  # 本地时间(naive)
        if low == "yesterday":
            base = base - datetime.timedelta(days=1)
        start = datetime.datetime.combine(base.date(), datetime.time.min)
        if is_end:
            start = start + datetime.timedelta(days=1)
        return _naive_local_to_utc_z(start)
    m = re.match(r"^now-(\d+)([smhdw])$", low)
    if m:
        n = int(m.group(1))
        unit = {"s": 1, "m": 60, "h": 3600, "d": 86400, "w": 604800}[m.group(2)]
        t = _utcnow() - datetime.timedelta(seconds=n * unit)
        return t.strftime("%Y-%m-%dT%H:%M:%SZ")
    if raw.endswith("Z") or re.search(r"[+-]\d\d:?\d\d$", raw):
        return raw
    if "T" in raw:
        return raw + "Z"
    # 'YYYY-MM-DD HH:MM:SS'（本地时间）
    try:
        dt = datetime.datetime.strptime(raw, "%Y-%m-%d %H:%M:%S")
        return _naive_local_to_utc_z(dt)
    except ValueError:
        pass
    # 'YYYY-MM-DD'（本地整天；end 取次日 00:00）
    try:
        d = datetime.datetime.strptime(raw, "%Y-%m-%d")
        if is_end:
            d = d + datetime.timedelta(days=1)
        return _naive_local_to_utc_z(d)
    except ValueError:
        return raw


def time_filter(frm, to):
    return {"range": {"@timestamp": {"gte": parse_bound(frm, 3, False), "lte": parse_bound(to, 3, True)}}}


# --------------------------------------------------------------------------- #
# query building / shaping
# --------------------------------------------------------------------------- #
def build_dsl(query, frm, to, size, sort, fields):
    return {
        "size": size,
        "track_total_hits": True,
        "sort": [{"@timestamp": {"order": sort}}],
        "query": {"bool": {"filter": [time_filter(frm, to)], "must": [query]}},
        "_source": fields,
    }


def shape(resp, index, size, message_max):
    hits = (resp.get("hits") or {}).get("hits") or []
    total = ((resp.get("hits") or {}).get("total") or {})
    total_val = total.get("value") if isinstance(total, dict) else total
    out = []
    for h in hits:
        s = h.get("_source") or {}
        msg = s.get("message")
        if isinstance(msg, str) and message_max and len(msg) > message_max:
            msg = msg[:message_max] + " ...[truncated %d chars]" % (len(s.get("message")) - message_max)
        out.append({
            "ts": s.get("@timestamp"),
            "level": s.get("level"),
            "logger": s.get("logger_name"),
            "rqid": s.get("mdc_rqid"),
            "parent_rqid": s.get("mdc_parent_rqid"),
            "app": s.get("appname"),
            "message": msg,
        })
    result = {"index": index, "total": total_val, "returned": len(out), "hits": out}
    if isinstance(total_val, int) and total_val > len(out):
        result["note"] = "only first %d of %s hits returned; narrow the time range or raise size (max %d)" % (len(out), total_val, MAX_SIZE)
    return result


def _norm_size(size):
    try:
        size = int(size)
    except Exception:
        size = 50
    return max(1, min(size, MAX_SIZE))


def _truthy(v):
    return v is True or str(v).lower() in ("1", "true", "yes", "on")


def _default_from(cfg):
    return "now-" + str(cfg.get("default_window") or "3h")


def run_search(client, cfg, query, args):
    index = args.get("index_pattern") or cfg["index"]
    size = _norm_size(args.get("size", 50))
    sort = "asc" if str(args.get("sort", "desc")).lower() == "asc" else "desc"
    fields = args.get("fields") or DEFAULT_FIELDS
    try:
        message_max = int(args.get("message_max", DEFAULT_MESSAGE_MAX))
    except Exception:
        message_max = DEFAULT_MESSAGE_MAX
    if message_max <= 0:
        message_max = MAX_MESSAGE_MAX
    message_max = min(message_max, MAX_MESSAGE_MAX)
    dsl = build_dsl(query, args.get("from"), args.get("to"), size, sort, fields)
    resp = client.search(index, dsl)
    return shape(resp, index, size, message_max)


# tool: query builders ------------------------------------------------------- #
def q_search_logs(args):
    q = args.get("query")
    if not q:
        raise ValueError("query is required")
    return {"query_string": {"query": q, "analyze_wildcard": True}}


def q_by_request_id(args):
    rid = str(args.get("request_id") or args.get("rqid") or "").strip()
    if not rid:
        raise ValueError("request_id is required")
    return {"bool": {"minimum_should_match": 1, "should": [
        {"term": {"mdc_rqid": rid}},
        {"term": {"mdc_parent_rqid": rid}},
        {"query_string": {"query": '"%s"' % rid}},
    ]}}


def q_by_bill_no(args):
    bn = str(args.get("bill_no") or args.get("bill_number") or "").strip()
    if not bn:
        raise ValueError("bill_no is required")
    return {"bool": {"minimum_should_match": 1, "should": [
        {"match_phrase": {"message": bn}},
        {"query_string": {"query": '"%s"' % bn}},
    ]}}


def q_by_product_bin(args):
    pc = str(args.get("product_code") or "").strip()
    bc = str(args.get("bin_code") or "").strip()
    if not pc and not bc:
        raise ValueError("at least one of product_code / bin_code is required")
    must = []
    if pc:
        must.append({"query_string": {"query": '"%s"' % pc}})
    if bc:
        must.append({"query_string": {"query": '"%s"' % bc}})
    return {"bool": {"must": must}}


def q_recent_errors(args):
    only5xx = _truthy(args.get("only_http_5xx"))
    if only5xx:
        inner = {"match_phrase": {"message": "Internal Server Error"}}
    else:
        ml = str(args.get("min_level", "WARN")).upper()
        thresh = {"TRACE": 5000, "DEBUG": 10000, "INFO": 20000, "WARN": 30000, "ERROR": 40000}.get(ml, 30000)
        should = [{"range": {"level_value": {"gte": thresh}}}]
        if _truthy(args.get("include_http_5xx", True)):
            should.append({"match_phrase": {"message": "Internal Server Error"}})
        inner = {"bool": {"minimum_should_match": 1, "should": should}}
    app = args.get("app")
    if app:
        return {"bool": {"must": [inner], "filter": [{"match_phrase": {"appname": app}}]}}
    return inner


def run_http5xx_summary(client, cfg, args):
    index = args.get("index_pattern") or cfg["index"]
    try:
        sample = int(args.get("sample", 1000))
    except Exception:
        sample = 1000
    sample = max(1, min(sample, 3000))
    filt = [time_filter(args.get("from", "now-3h"), args.get("to"))]
    app = args.get("app")
    if app:
        filt.append({"match_phrase": {"appname": app}})
    q = {"bool": {"must": [{"match_phrase": {"message": "Internal Server Error"}}], "filter": filt}}
    dsl = {"size": sample, "track_total_hits": True,
           "sort": [{"@timestamp": {"order": "desc"}}],
           "query": q, "_source": ["@timestamp", "message", "appname"]}
    resp = client.search(index, dsl)
    hits = (resp.get("hits") or {}).get("hits") or []
    total = ((resp.get("hits") or {}).get("total") or {})
    total_val = total.get("value") if isinstance(total, dict) else total
    urlc, appc = Counter(), Counter()
    recent = []
    pat = re.compile(r"URL=(\S+)")
    for h in hits:
        s = h.get("_source") or {}
        m = s.get("message") or ""
        mt = pat.search(m)
        url = mt.group(1) if mt else "(unknown)"
        urlc[url] += 1
        appc[s.get("appname") or "?"] += 1
        if len(recent) < 5:
            recent.append({"ts": s.get("@timestamp"), "url": url})
    out = {
        "index": index,
        "total_5xx": total_val,
        "sampled": len(hits),
        "distinct_urls": len(urlc),
        "top_urls": [{"url": u, "count": c} for u, c in urlc.most_common(20)],
        "top_apps": [{"app": a, "count": c} for a, c in appc.most_common(10)],
        "recent": recent,
    }
    if isinstance(total_val, int) and total_val > len(hits):
        out["note"] = "sampled first %d of %s 5xx responses; counts are within the sample" % (len(hits), total_val)
    return out


TOOLS = [
    {
        "name": "search_logs",
        "description": "Run a free-form Lucene/query_string search against the OpenSearch log index within a time range. Returns timestamp/level/logger/requestId/message hits.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "query": {"type": "string", "description": "Lucene query_string, e.g. 'level:ERROR AND \"库存信息不存在\"' or '28020297'"},
                "from": {"type": "string", "description": "start, e.g. 'now-3h' or '2026-11-27T06:00:00Z'. default now-3h"},
                "to": {"type": "string", "description": "end, e.g. 'now' or ISO time. default now"},
                "index_pattern": {"type": "string", "description": "index pattern, default from config (ucien-wms-server-prod2-*)"},
                "size": {"type": "integer", "description": "max hits (<=200), default 50"},
                "sort": {"type": "string", "enum": ["asc", "desc"], "description": "time order, default desc"},
                "message_max": {"type": "integer", "description": "truncate message length, default 4000; 0 = up to 50000"},
            },
            "required": ["query"],
        },
    },
    {
        "name": "by_request_id",
        "description": "Fetch log lines for one requestId / trace (matches mdc_rqid, mdc_parent_rqid or the id in messages). Sorted ascending. Best first call for a reported error.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "request_id": {"type": "string", "description": "requestId / trace id"},
                "from": {"type": "string", "description": "default now-24h"},
                "to": {"type": "string", "description": "default now"},
                "index_pattern": {"type": "string"},
                "size": {"type": "integer"},
                "message_max": {"type": "integer", "description": "truncate message length, default 4000; 0 = up to 50000"},
            },
            "required": ["request_id"],
        },
    },
    {
        "name": "by_bill_no",
        "description": "Find log lines mentioning a business bill/task number (e.g. ASR261127000001, CPK..., SET...).",
        "inputSchema": {
            "type": "object",
            "properties": {
                "bill_no": {"type": "string"},
                "from": {"type": "string", "description": "default now-72h"},
                "to": {"type": "string", "description": "default now"},
                "index_pattern": {"type": "string"},
                "size": {"type": "integer"},
                "message_max": {"type": "integer"},
            },
            "required": ["bill_no"],
        },
    },
    {
        "name": "by_product_bin",
        "description": "Find log lines mentioning a product code and/or bin code (e.g. product 28020297 + bin 01100111). Useful to see stock-type / quantity mismatches in StockOperateUtil diagnostics.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "product_code": {"type": "string"},
                "bin_code": {"type": "string"},
                "from": {"type": "string", "description": "default now-24h"},
                "to": {"type": "string", "description": "default now"},
                "index_pattern": {"type": "string"},
                "size": {"type": "integer"},
                "message_max": {"type": "integer"},
            },
            "required": [],
        },
    },
    {
        "name": "recent_errors",
        "description": "List recent error lines to discover failing requestIds. By default WARN+ERROR plus HTTP-500 responses; tune with min_level / only_http_5xx / include_http_5xx and appname.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "app": {"type": "string", "description": "appname, e.g. wms-server-prod2"},
                "from": {"type": "string", "description": "default now-3h"},
                "to": {"type": "string", "description": "default now"},
                "min_level": {"type": "string", "enum": ["DEBUG", "INFO", "WARN", "ERROR"], "description": "minimum severity, default WARN"},
                "only_http_5xx": {"type": "boolean", "description": "only HTTP 500 responses (match 'Internal Server Error'), default false"},
                "include_http_5xx": {"type": "boolean", "description": "when not only_http_5xx, also include HTTP 500 responses, default true"},
                "index_pattern": {"type": "string"},
                "size": {"type": "integer"},
                "message_max": {"type": "integer"},
            },
            "required": [],
        },
    },
    {
        "name": "http_5xx_summary",
        "description": "Summarize HTTP 500 responses in a window: total count, distinct URLs, and top URLs by count (URLs are parsed from response log 'URL=...'). Use to spot which endpoints are failing.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "app": {"type": "string", "description": "appname, e.g. wms-server-prod2"},
                "from": {"type": "string", "description": "default now-3h"},
                "to": {"type": "string", "description": "default now"},
                "index_pattern": {"type": "string"},
                "sample": {"type": "integer", "description": "max docs sampled for URL counts (<=3000), default 1000"},
            },
            "required": [],
        },
    },
]


def dispatch(client, cfg, name, args):
    args = args or {}
    if name == "search_logs":
        args.setdefault("from", _default_from(cfg))
        return run_search(client, cfg, q_search_logs(args), args)
    if name == "by_request_id":
        args.setdefault("from", "now-24h")
        args.setdefault("sort", "asc")
        args.setdefault("message_max", DEFAULT_MESSAGE_MAX)
        return run_search(client, cfg, q_by_request_id(args), args)
    if name == "by_bill_no":
        args.setdefault("from", "now-72h")
        args.setdefault("sort", "asc")
        return run_search(client, cfg, q_by_bill_no(args), args)
    if name == "by_product_bin":
        args.setdefault("from", "now-24h")
        args.setdefault("message_max", DEFAULT_MESSAGE_MAX)
        return run_search(client, cfg, q_by_product_bin(args), args)
    if name == "recent_errors":
        args.setdefault("from", _default_from(cfg))
        return run_search(client, cfg, q_recent_errors(args), args)
    if name == "http_5xx_summary":
        args.setdefault("from", _default_from(cfg))
        return run_http5xx_summary(client, cfg, args)
    raise ValueError("unknown tool: %s" % name)


# --------------------------------------------------------------------------- #
# MCP stdio protocol
# --------------------------------------------------------------------------- #
def log_err(msg):
    try:
        sys.stderr.write("[%s] %s\n" % (SERVER_NAME, msg))
        sys.stderr.flush()
    except Exception:
        pass


def send(obj):
    data = json.dumps(obj, ensure_ascii=False)
    sys.stdout.write(data + "\n")
    sys.stdout.flush()


def send_result(mid, result):
    send({"jsonrpc": "2.0", "id": mid, "result": result})


def send_error(mid, code, message):
    send({"jsonrpc": "2.0", "id": mid, "error": {"code": code, "message": message}})


def handle(msg, client, cfg):
    method = msg.get("method")
    mid = msg.get("id")
    params = msg.get("params") or {}
    is_request = "id" in msg

    if method == "initialize":
        proto = params.get("protocolVersion") or "2024-11-05"
        result = {
            "protocolVersion": proto,
            "capabilities": {"tools": {"listChanged": False}},
            "serverInfo": {"name": SERVER_NAME, "version": VERSION},
        }
        if is_request:
            send_result(mid, result)
        return
    if method in ("notifications/initialized", "initialized", "notifications/cancelled"):
        return
    if method == "ping":
        if is_request:
            send_result(mid, {})
        return
    if method == "tools/list":
        if is_request:
            send_result(mid, {"tools": TOOLS})
        return
    if method == "tools/call":
        name = params.get("name")
        arguments = params.get("arguments") or {}
        try:
            data = dispatch(client, cfg, name, arguments)
            send_result(mid, {"content": [{"type": "text", "text": json.dumps(data, ensure_ascii=False)}], "isError": False})
        except Exception as e:  # noqa
            log_err("tool error %s: %s" % (name, e))
            send_result(mid, {"content": [{"type": "text", "text": "ERROR: %s" % e}], "isError": True})
        return
    if method in ("resources/list",):
        if is_request:
            send_result(mid, {"resources": []})
        return
    if method in ("prompts/list",):
        if is_request:
            send_result(mid, {"prompts": []})
        return
    if is_request:
        send_error(mid, -32601, "Method not found: %s" % method)


def serve():
    try:
        sys.stdin.reconfigure(encoding="utf-8")
        sys.stdout.reconfigure(encoding="utf-8")
    except Exception:
        pass
    cfg = load_config()
    client = OSBClient(cfg)
    log_err("ready (url=%s, index=%s)" % (cfg["url"], cfg["index"]))
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            msg = json.loads(line)
        except Exception as e:  # noqa
            log_err("bad json: %s" % e)
            continue
        try:
            handle(msg, client, cfg)
        except Exception as e:  # noqa
            log_err("handler error: %s" % e)
            if "id" in msg:
                send_error(msg.get("id"), -32603, str(e))


# --------------------------------------------------------------------------- #
# CLI helpers
# --------------------------------------------------------------------------- #
def selftest():
    cfg = load_config()
    client = OSBClient(cfg)
    log_err("selftest: url=%s index=%s user=%s" % (cfg["url"], cfg["index"], cfg["user"] or "<empty>"))
    res = run_search(client, cfg, {"query_string": {"query": "28020297", "analyze_wildcard": True}},
                     {"from": "now-6h", "size": 2, "sort": "desc"})
    sys.stdout.write(json.dumps({"ok": True, "sample": res}, ensure_ascii=False, indent=1) + "\n")
    return 0


def main(argv):
    try:
        sys.stdout.reconfigure(encoding="utf-8")
    except Exception:
        pass
    if "--version" in argv:
        print(VERSION)
        return 0
    if "--list-tools" in argv:
        print(json.dumps(TOOLS, ensure_ascii=False, indent=1))
        return 0
    if "--selftest" in argv:
        return selftest()
    serve()
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
