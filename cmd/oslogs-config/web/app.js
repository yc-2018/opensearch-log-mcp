(() => {
  "use strict";
  const state = { page: "overview", config: { default_source: "", sources: [] }, configPath: "", runtime: { command: "oslogs-mcp.exe", args: [] }, agents: [], project: "", activeSource: 0, bootstrap: null };
  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));
  const esc = (value) => String(value == null ? "" : value).replace(/[&<>"']/g, ch => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]));
  let toastTimer = null;

  function notice(message, error = false) {
    const node = $("#toast"); node.textContent = message || "";
    node.className = "toast" + (error ? " error" : "") + (message ? " show" : "");
    if (toastTimer) clearTimeout(toastTimer);
    if (message) toastTimer = setTimeout(() => { node.className = "toast" + (error ? " error" : ""); }, 3300);
  }
  function loading(visible) { $("#loading").classList.toggle("show", visible); }
  async function request(path, options = {}) {
    loading(true);
    try {
      const response = await fetch(path, { ...options, headers: { "Accept": "application/json", ...(options.body ? { "Content-Type": "application/json" } : {}), ...(options.headers || {}) } });
      const text = await response.text(); let data;
      try { data = text ? JSON.parse(text) : {}; } catch (_) { throw new Error(`服务返回了无效 JSON（HTTP ${response.status}）`); }
      if (!response.ok || data.ok === false) throw new Error(data.msg || `请求失败（HTTP ${response.status}）`);
      return data;
    } finally { loading(false); }
  }
  function setPage(page) {
    state.page = page;
    const meta = { overview: ["工作台", "总览"], sources: ["数据连接", "数据源"], agents: ["MCP 接入", "配置 Agent"] }[page] || ["工作台", "总览"];
    $("#pageEyebrow").textContent = meta[0]; $("#pageTitle").textContent = meta[1];
    $$(".nav-item").forEach(button => button.classList.toggle("active", button.dataset.page === page));
    $$(".page").forEach(section => section.classList.toggle("active", section.dataset.pageContent === page));
    if (page === "sources") renderSources();
    if (page === "agents" && !state.agents.length) scanAgents();
  }
  function sourceTemplate(index) { return { name: `数据源 ${index + 1}`, url: "http://localhost:5601", user: "", password: "", index: "ucien-wms-server-prod2-*", default_window: "3h", timeout: 30, verify_tls: true, enabled: true }; }
  function currentSource() { return state.config.sources[state.activeSource] || null; }
  function isDefault(source) { return !!(state.config.default_source && source && source.name && state.config.default_source.toLowerCase() === source.name.toLowerCase()); }
  function renderSources() {
    if (!state.config.sources.length) state.config.sources = [sourceTemplate(0)];
    state.activeSource = Math.max(0, Math.min(state.activeSource, state.config.sources.length - 1));
    const active = currentSource(); const sources = state.config.sources;
    $("#sourceListHint").textContent = `${sources.length} 个数据源 · ${sources.filter(source => source.enabled !== false).length} 个已启用`;
    $("#sourceList").innerHTML = sources.map((source, index) => `<button type="button" class="source-item ${index === state.activeSource ? "active " : ""}${source.enabled === false ? "off" : "enabled"}" data-source-index="${index}"><span class="source-dot"></span><span><strong>${esc(source.name || `数据源 ${index + 1}`)}</strong><small>${esc(source.url || "未填写地址")}</small></span>${isDefault(source) ? '<span class="source-default">默认</span>' : ""}</button>`).join("");
    $$(".source-item").forEach(button => button.addEventListener("click", () => { readSourceForm(); state.activeSource = Number(button.dataset.sourceIndex); renderSources(); }));
    $("#sourceEditorTitle").textContent = `编辑 ${active.name || "数据源"}`;
    $("#sourceName").value = active.name || ""; $("#sourceUrl").value = active.url || ""; $("#sourceIndex").value = active.index || "";
    $("#sourceUser").value = active.user || ""; $("#sourcePassword").value = active.password || ""; $("#sourceWindow").value = active.default_window || "3h";
    $("#sourceEnabled").checked = active.enabled !== false; $("#sourceDefault").checked = isDefault(active); $("#deleteSource").disabled = sources.length <= 1;
    $("#sourceStatus").textContent = active.enabled === false ? "已停用" : "已启用"; $("#sourceStatus").className = "status-label" + (active.enabled === false ? "" : " ok");
  }
  function readSourceForm() {
    const source = currentSource(); if (!source) return;
    const oldName = source.name;
    source.name = $("#sourceName").value.trim() || oldName || `数据源 ${state.activeSource + 1}`;
    source.url = $("#sourceUrl").value.trim(); source.index = $("#sourceIndex").value.trim(); source.user = $("#sourceUser").value.trim();
    source.password = $("#sourcePassword").value; source.default_window = $("#sourceWindow").value.trim() || "3h"; source.enabled = $("#sourceEnabled").checked;
    if (state.config.default_source && state.config.default_source.toLowerCase() === String(oldName || "").toLowerCase()) state.config.default_source = source.name;
    if ($("#sourceDefault").checked) state.config.default_source = source.name;
    else if (isDefault(source)) state.config.default_source = "";
  }
  function sourcePayload(source) { return { name: source.name, url: source.url, user: source.user, password: source.password, index: source.index, default_window: source.default_window, timeout: Number(source.timeout) || 30, verify_tls: source.verify_tls !== false, enabled: source.enabled !== false }; }
  async function saveConfig(showNotice = true) {
    readSourceForm();
    const result = await request("/api/config/save", { method: "POST", body: JSON.stringify({ config: { default_source: state.config.default_source || null, sources: state.config.sources.map(sourcePayload) } }) });
    state.config = result.config || state.config; if (showNotice) notice(result.msg || "数据源已保存"); renderSources(); renderOverview();
  }
  async function testSource() {
    readSourceForm(); const source = currentSource(); if (!source) return;
    $("#sourceStatus").textContent = "测试中…";
    try {
      const result = await request("/api/config/test", { method: "POST", body: JSON.stringify({ source: sourcePayload(source) }) });
      $("#sourceStatus").textContent = result.msg || `连接成功${result.ms ? ` · ${result.ms} ms` : ""}`; $("#sourceStatus").className = "status-label ok"; notice(result.msg || "连接成功");
    } catch (error) { $("#sourceStatus").textContent = "连接失败"; $("#sourceStatus").className = "status-label error"; notice(error.message, true); }
  }
  async function scanAgents() {
    state.project = $("#projectPath").value.trim(); $("#scanText").textContent = "正在扫描…"; $("#scanDot").className = "dot";
    try { const result = await request(`/api/agents?project=${encodeURIComponent(state.project)}`); state.agents = result.agents || []; renderAgents(); notice("Agent 状态已更新"); }
    catch (error) { $("#scanText").textContent = "扫描失败"; $("#scanDot").className = "dot error"; notice(error.message, true); }
  }
  function renderAgents() {
    const all = state.agents; const query = $("#agentFilter").value.trim().toLowerCase();
    const agents = all.filter(agent => !query || `${agent.id} ${agent.name}`.toLowerCase().includes(query));
    const installed = all.filter(agent => agent.global_installed || agent.project_installed).length;
    $("#scanText").textContent = `${all.length} 个 Agent 已检查`; $("#scanDot").className = "dot ok";
    $("#agentCountHint").textContent = `${installed} 个已接入 · ${all.filter(agent => agent.installed).length} 个已识别`;
    const grid = $("#agentGrid"); if (!agents.length) { grid.innerHTML = '<div class="empty-state">没有匹配的 Agent</div>'; return; }
    grid.innerHTML = agents.map(agent => {
      const installedState = agent.global_installed ? "全局已安装" : (agent.project_installed ? "当前项目已安装" : "未安装");
      const canProject = agent.project_supported !== false && state.project && !agent.global_installed;
      const stateText = (agent.installed ? installedState : "未检测到客户端或配置目录") + (agent.global_installed && agent.project_supported !== false ? " · 项目安装已跳过" : "");
      return `<article class="agent-card"><div class="agent-head"><div class="agent-id"><span class="agent-icon"><img src="/icons/${esc(agent.id)}.svg" alt=""></span><h4>${esc(agent.name)}</h4></div><span class="agent-badge ${agent.global_installed || agent.project_installed ? "installed" : (agent.installed ? "detected" : "")}">${agent.global_installed || agent.project_installed ? "已接入" : (agent.installed ? "已识别" : "未发现")}</span></div><div class="agent-path" title="${esc(agent.binary || agent.global_config || "")}">${esc(agent.binary || agent.global_config || "未找到配置路径")}</div><div class="agent-actions"><button class="button ${agent.global_installed ? "button-quiet" : "button-primary"} agent-global" data-agent="${esc(agent.id)}" ${!agent.installed && !agent.global_installed ? "disabled" : ""}>${agent.global_installed ? "卸载全局" : "全局安装"}</button><button class="button button-quiet agent-project" data-agent="${esc(agent.id)}" ${canProject ? "" : "disabled"}>${agent.project_installed ? "卸载项目" : "项目安装"}</button></div><div class="agent-state ${agent.global_installed || agent.project_installed ? "ok" : (!agent.installed ? "warn" : "")}">${esc(stateText)}</div></article>`;
    }).join("");
    $$(".agent-global", grid).forEach(button => button.addEventListener("click", () => agentAction(button.dataset.agent, "global")));
    $$(".agent-project", grid).forEach(button => button.addEventListener("click", () => agentAction(button.dataset.agent, "project")));
  }
  async function agentAction(id, scope) {
    const agent = state.agents.find(item => item.id === id); if (!agent) return;
    const uninstall = scope === "global" ? agent.global_installed : agent.project_installed; const verb = uninstall ? "卸载" : "安装";
    if (!window.confirm(`确认${verb} ${agent.name} 的 oslogs 配置吗？`)) return;
    try { const endpoint = uninstall ? "/api/agents/uninstall" : "/api/agents/install"; const result = await request(endpoint, { method: "POST", body: JSON.stringify({ id, scope, project: state.project }) }); notice(result.msg || `${agent.name} 已${verb}`); await scanAgents(); }
    catch (error) { notice(error.message, true); }
  }
  function runtimeCommand() { return { command: state.runtime && state.runtime.command || "oslogs-mcp.exe", args: Array.isArray(state.runtime && state.runtime.args) ? state.runtime.args : [] }; }
  function buildPrompt() {
    const runtime = runtimeCommand();
    return `请帮我把名为 "oslogs" 的本地 MCP Server 添加到你自己的配置中。\n\n要求：\n1. 这是 stdio MCP。command 使用 ${JSON.stringify(runtime.command)}，args 使用 ${JSON.stringify(runtime.args)}。\n2. 先识别你当前 Agent 的官方 MCP 配置文件和字段格式。不要猜测格式，也不要覆盖整个配置文件。\n3. 只新增或更新 oslogs 这一项，保留其他 MCP、模型和设置。写入前先备份原文件，写回时保持 UTF-8 和原有格式。\n4. 不要把 OpenSearch 地址、账号或口令写进 MCP 配置。连接信息由 oslogs 同目录的 config.local.json 管理。\n5. 完成后告诉我实际修改的文件、使用的配置字段，并说明是否需要重启或重新加载 Agent。\n6. 最后用配置内容检查 oslogs 的 command、args 和 stdio 传输方式。若无法安全修改，请告诉我你需要的官方配置示例，不要删除已有设置。\n\n请现在执行配置并报告结果。`;
  }
  async function copyText(text) {
    try { await navigator.clipboard.writeText(text); return true; }
    catch (_) { const area = document.createElement("textarea"); area.value = text; document.body.appendChild(area); area.select(); const ok = document.execCommand("copy"); area.remove(); return ok; }
  }
  function openPrompt() { $("#promptText").value = buildPrompt(); $("#promptModal").hidden = false; $("#promptText").focus(); }
  function closePrompt() { $("#promptModal").hidden = true; }
  function renderOverview() {
    const sources = state.config.sources || []; const enabled = sources.filter(source => source.enabled !== false);
    const installed = state.agents.filter(agent => agent.global_installed || agent.project_installed).length;
    $("#statSources").textContent = enabled.length; $("#statSourceNote").textContent = sources.length ? `${sources.length} 个已保存` : "还没有数据源";
    $("#statAgents").textContent = installed; $("#statAgentNote").textContent = state.agents.length ? `${state.agents.length} 个 Agent 已扫描` : "打开 MCP 接入页扫描";
    $("#statDefault").textContent = state.config.default_source || (enabled.length === 1 ? enabled[0].name : "未设置");
    $("#checkSource").classList.toggle("done", enabled.length > 0); $("#checkSource").textContent = enabled.length > 0 ? "✓" : "1";
    $("#checkAgent").classList.toggle("done", installed > 0); $("#checkAgent").textContent = installed > 0 ? "✓" : "2";
  }
  function bind() {
    $$(".nav-item").forEach(button => button.addEventListener("click", () => setPage(button.dataset.page)));
    $$('[data-go-page]').forEach(button => button.addEventListener("click", () => setPage(button.dataset.goPage)));
    $("#quickAgentButton").addEventListener("click", () => setPage("agents")); $("#refreshButton").addEventListener("click", bootstrap);
    $("#sourceForm").addEventListener("submit", event => { event.preventDefault(); saveConfig().catch(error => notice(error.message, true)); });
    $("#saveSources").addEventListener("click", () => saveConfig().catch(error => notice(error.message, true)));
    $("#testSource").addEventListener("click", testSource);
    $("#addSource").addEventListener("click", () => { readSourceForm(); state.config.sources.push(sourceTemplate(state.config.sources.length)); state.activeSource = state.config.sources.length - 1; renderSources(); });
    $("#deleteSource").addEventListener("click", () => { if (state.config.sources.length <= 1) return notice("至少保留一个数据源", true); readSourceForm(); const removed = currentSource(); if (!window.confirm(`确认删除 ${removed.name || "这个数据源"}？`)) return; const wasDefault = isDefault(removed); state.config.sources.splice(state.activeSource, 1); if (wasDefault) state.config.default_source = ""; state.activeSource = Math.max(0, state.activeSource - 1); renderSources(); });
    $("#scanAgents").addEventListener("click", scanAgents); $("#clearProject").addEventListener("click", () => { $("#projectPath").value = ""; scanAgents(); });
    $("#projectPath").addEventListener("change", scanAgents); $("#agentFilter").addEventListener("input", renderAgents);
    $("#copyAgentPrompt").addEventListener("click", async () => { const ok = await copyText(buildPrompt()); notice(ok ? "安装提示词已复制" : "复制失败，请点击查看内容", !ok); if (!ok) openPrompt(); });
    $("#showAgentPrompt").addEventListener("click", openPrompt); $("#closePrompt").addEventListener("click", closePrompt); $("#modalClosePrompt").addEventListener("click", closePrompt);
    $("#modalCopyPrompt").addEventListener("click", async () => { const ok = await copyText($("#promptText").value); notice(ok ? "已复制到剪贴板" : "复制失败", !ok); });
    $("#promptModal").addEventListener("click", event => { if (event.target === $("#promptModal")) closePrompt(); });
  }
  async function bootstrap() {
    try {
      const data = await request("/api/bootstrap"); state.bootstrap = data; state.config = data.config || state.config; state.configPath = data.config_path || ""; state.runtime = data.runtime || state.runtime; state.agents = data.agents || [];
      $("#runtimeDot").className = "dot ok"; $("#runtimeText").textContent = "本地服务已连接"; $("#versionText").textContent = data.version ? `v${data.version}` : ""; $("#configPath").textContent = state.configPath || "由服务决定";
      renderOverview(); renderSources(); renderAgents();
    } catch (error) { $("#runtimeDot").className = "dot error"; $("#runtimeText").textContent = "本地服务未连接"; notice(error.message, true); }
  }
  bind(); bootstrap();
})();
