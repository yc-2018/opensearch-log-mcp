(function () {
  "use strict";
  const $ = (selector) => document.querySelector(selector);
  let state = null;
  let initialized = false;

  // 多源配置状态
  let cfgSources = [];
  let cfgDefault = null;     // 默认源名称
  let activeIdx = 0;

  function api() {
    if (!window.pywebview || !window.pywebview.api) throw new Error("MCP 配置窗口尚未准备好");
    return window.pywebview.api;
  }

  function notice(message, error) {
    const node = $("#notice");
    node.textContent = message || "";
    node.className = "notice" + (error ? " error" : "");
  }

  function cfgState(message, kind) {
    const node = $("#cfgState");
    node.textContent = message || "";
    node.className = "scan-state" + (kind === "ok" ? " ok" : "");
    node.style.color = kind === "err" ? "#b42318" : (kind === "ok" ? "" : "");
  }

  function esc(value) {
    return String(value == null ? "" : value).replace(/[&<>\"']/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]));
  }

  async function nAlert(message, title) {
    try { await api().alert(String(message == null ? "" : message), title || "提示"); }
    catch (e) { window.alert(message); }
  }

  async function nConfirm(message, title) {
    try { return await api().confirm(String(message == null ? "" : message), title || "确认"); }
    catch (e) { return window.confirm(message); }
  }

  async function openUrl(url) {
    try { await api().open_url(url); }
    catch (e) { try { window.open(url, "_blank"); } catch (e2) {} }
  }

  async function checkUpdate() {
    try {
      const r = await api().check_update();
      if (!r || !r.ok) { openUrl("https://github.com/yc-2018/opensearch-log-mcp/releases/latest"); return; }
      if (r.is_newer) {
        const go = await nConfirm(`当前 v${r.current}，发现新版本 v${r.latest}，是否前往查看？`, "检查更新");
        if (go) openUrl(r.latest_url || "https://github.com/yc-2018/opensearch-log-mcp/releases/latest");
      } else {
        await nAlert(`已是最新版本（v${r.current}）`, "检查更新");
      }
    } catch (e) { await nAlert(String(e), "检查更新"); }
  }

  function loadVersion() {
    try {
      api().get_version().then((v) => { if (v && v.version) $("#appVersion").textContent = "v" + v.version; }).catch(() => {});
    } catch (e) {}
  }

  // ---------- data sources (multi) ----------
  function newSource(name) {
    return { name: name || ("项目" + (cfgSources.length + 1)), url: "http://localhost:5601", user: "",
             password: "", index: "ucien-wms-server-prod2-*", default_window: "3h", enabled: true };
  }

  function isDefault(s) {
    return !!(cfgDefault && s && s.name && cfgDefault.toLowerCase() === s.name.toLowerCase());
  }

  function renderTabs() {
    const box = $("#srcTabs");
    box.innerHTML = "";
    cfgSources.forEach((s, i) => {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "src-tab" + (i === activeIdx ? " active" : "") + (s.enabled === false ? " off" : "");
      b.textContent = (s.name || ("源" + (i + 1))) + (isDefault(s) ? " ★" : "") + (s.enabled === false ? "（停用）" : "");
      b.addEventListener("click", () => selectSource(i));
      box.appendChild(b);
    });
  }

  function fillForm() {
    const s = cfgSources[activeIdx] || newSource();
    $("#srcName").value = s.name || "";
    $("#cfgUrl").value = s.url || "";
    $("#cfgIndex").value = s.index || "";
    $("#cfgUser").value = s.user || "";
    $("#cfgPass").value = s.password || "";
    $("#cfgWindow").value = s.default_window || "3h";
    $("#srcEnabled").checked = s.enabled !== false;
    $("#srcDefault").checked = isDefault(s);
    $("#srcDel").disabled = cfgSources.length <= 1;
    renderTabs();
  }

  function commitForm() {
    const s = cfgSources[activeIdx];
    if (!s) return;
    const oldName = s.name;
    s.name = $("#srcName").value.trim() || s.name || ("源" + (activeIdx + 1));
    s.url = $("#cfgUrl").value.trim();
    s.index = $("#cfgIndex").value.trim();
    s.user = $("#cfgUser").value.trim();
    s.password = $("#cfgPass").value;
    s.default_window = $("#cfgWindow").value.trim() || "3h";
    s.enabled = $("#srcEnabled").checked;
    if (cfgDefault && oldName && cfgDefault.toLowerCase() === oldName.toLowerCase()) cfgDefault = s.name;
  }

  function selectSource(i) {
    commitForm();
    activeIdx = i;
    fillForm();
  }

  async function loadConfig() {
    try {
      const res = await api().get_config();
      if (!res || !res.ok) { cfgState(res && res.msg || "读取配置失败", "err"); return; }
      const c = res.config || {};
      cfgSources = (c.sources && c.sources.length) ? c.sources : [newSource("default")];
      cfgDefault = c.default_source || null;
      activeIdx = 0;
      if (cfgDefault) {
        const di = cfgSources.findIndex((s) => s.name && s.name.toLowerCase() === cfgDefault.toLowerCase());
        if (di >= 0) activeIdx = di;
      }
      fillForm();
      cfgState("已加载 " + cfgSources.length + " 个数据源：" + (res.path || ""), "ok");
    } catch (error) { cfgState(String(error), "err"); }
  }

  function addSource() {
    commitForm();
    cfgSources.push(newSource());
    activeIdx = cfgSources.length - 1;
    if (!cfgDefault && cfgSources.length === 1) cfgDefault = cfgSources[0].name;
    fillForm();
  }

  function delSource() {
    if (cfgSources.length <= 1) { nAlert("至少保留一个数据源", "提示"); return; }
    commitForm();
    const removed = cfgSources[activeIdx];
    cfgSources.splice(activeIdx, 1);
    if (cfgDefault && removed && removed.name && cfgDefault.toLowerCase() === removed.name.toLowerCase()) cfgDefault = null;
    activeIdx = Math.max(0, activeIdx - 1);
    fillForm();
  }

  async function saveConfig() {
    commitForm();
    const payload = {
      default_source: cfgDefault,
      sources: cfgSources.map((s) => ({
        name: s.name, url: s.url, index: s.index, user: s.user,
        password: s.password, default_window: s.default_window, enabled: s.enabled !== false,
      })),
    };
    try {
      const res = await api().save_config(payload);
      cfgState(res && res.msg || (res && res.ok ? "已保存" : "保存失败"), res && res.ok ? "ok" : "err");
      if (!res || !res.ok) await nAlert((res && res.msg) || "保存失败", "保存");
    } catch (error) { cfgState(String(error), "err"); }
  }

  async function testConn() {
    commitForm();
    const s = cfgSources[activeIdx];
    cfgState("测试中…");
    try {
      const res = await api().test_connection(s.url, s.user, s.password, s.index, s.default_window);
      cfgState(res && res.msg || (res && res.ok ? "连接成功" : "连接失败"), res && res.ok ? "ok" : "err");
    } catch (error) { cfgState(String(error), "err"); }
  }

  // ---------- agent install grid ----------
  function render() {
    const project = state && state.project || "";
    const projectInput = $("#projectPath");
    if (document.activeElement !== projectInput) projectInput.value = project;
    $("#scanState").textContent = state ? "扫描完成" : "正在扫描…";
    $("#scanState").className = "scan-state" + (state ? " ok" : "");
    const grid = $("#agents");
    if (!state) { grid.className = "agents-grid empty-grid"; grid.innerHTML = '<div class="empty-state">正在扫描本机 agent…</div>'; return; }
    grid.className = "agents-grid";
    grid.innerHTML = state.agents.map((agent) => {
      const detected = agent.installed;
      const projectSupported = agent.project_supported !== false;
      const globalText = agent.global_installed ? "关闭全局" : "全局安装";
      const globalClass = agent.global_installed ? "button-danger" : "button-primary";
      const globalTitle = agent.global_installed ? "移除所有项目共用的 oslogs 全局配置，不影响其他 MCP" : "安装到该 agent 的用户配置，对所有项目生效";
      const projectText = agent.project_installed ? "已项目安装" : "项目安装";
      const globalDisabled = !agent.global_installed && !detected;
      const projectDisabled = !projectSupported || !project || agent.global_installed || agent.project_installed || !detected;
      let projectState = "未安装";
      let projectClass = "";
      if (agent.global_installed) { projectState = projectSupported ? "已全局安装，项目安装不可用" : "已全局安装"; projectClass = "installed"; }
      else if (!projectSupported) { projectState = "仅支持全局安装"; }
      else if (agent.project_installed) { projectState = "当前项目已安装"; projectClass = "installed"; }
      else if (!detected) { projectState = "未检测到客户端"; projectClass = "warn"; }
      else if (!project) { projectState = "选择项目后可安装"; }
      const target = agent.binary || agent.global_config || "未找到命令";
      return `<article class="agent-card">
        <div class="agent-head"><div class="agent-identity"><span class="agent-icon"><img src="icons/${esc(agent.id)}.svg" alt="" width="22" height="22"></span><div class="agent-name">${esc(agent.name)}</div></div><span class="agent-status ${detected ? "detected" : ""}">${detected ? "已检测" : "未检测到"}</span></div>
        <div class="agent-binary" title="${esc(target)}">${esc(target)}</div>
        <div class="install-row"><div><span class="install-label">所有项目</span><button class="button ${globalClass} install-global" data-agent="${esc(agent.id)}" data-installed="${agent.global_installed ? "1" : "0"}" title="${esc(globalTitle)}" ${globalDisabled ? "disabled" : ""}>${globalText}</button></div>
          <div><span class="install-label">当前项目</span><button class="button button-secondary install-project" data-agent="${esc(agent.id)}" ${projectDisabled ? "disabled" : ""}>${projectText}</button></div></div>
        <div class="install-state ${projectClass}">${esc(projectState)}</div>
      </article>`;
    }).join("");
    grid.querySelectorAll("button.install-global").forEach((button) => button.addEventListener("click", () => {
      if (button.dataset.installed === "1") uninstallGlobal(button.dataset.agent);
      else install(button.dataset.agent, "global");
    }));
    grid.querySelectorAll("button.install-project").forEach((button) => button.addEventListener("click", () => install(button.dataset.agent, "project")));
  }

  async function scan() {
    $("#scanState").textContent = "正在检查…";
    try { state = await api().scan($("#projectPath").value.trim()); render(); notice(""); }
    catch (error) { notice(String(error), true); }
  }

  async function install(agent, scope) {
    const scopeText = scope === "global" ? "全局配置（所有项目）" : "当前项目";
    if (!(await nConfirm(`确认将 oslogs 写入${scopeText}？`, "安装确认"))) return;
    try {
      const result = await api().install(agent, scope, $("#projectPath").value);
      const msg = result.msg || (result.ok ? "安装完成" : "安装失败");
      notice(msg, !result.ok);
      await nAlert(msg, result.ok ? "已完成" : (result.already ? "提示" : "未完成"));
      if (result.state) { state = result.state; render(); }
      else await scan();
    } catch (error) { notice(String(error), true); await nAlert(String(error), "出错"); }
  }

  async function uninstallGlobal(agentId) {
    const agent = state && state.agents.find((item) => item.id === agentId);
    const name = agent ? agent.name : agentId;
    if (!(await nConfirm(`确认关闭 ${name} 的 oslogs 全局配置？\n只会移除全局配置，其他 MCP 配置不会改动。`, "关闭确认"))) return;
    try {
      const result = await api().uninstall(agentId, "global", $("#projectPath").value);
      if (result.state) { state = result.state; render(); }
      else await scan();
      const msg = result.msg || (result.ok ? "已关闭全局配置" : "关闭失败");
      notice(msg, !result.ok);
      await nAlert(msg, result.ok ? "已完成" : (result.already ? "提示" : "未完成"));
    } catch (error) { notice(String(error), true); await nAlert(String(error), "出错"); }
  }

  async function chooseProject() {
    try {
      const result = await api().choose_project();
      if (result.ok && result.path) { $("#projectPath").value = result.path; await scan(); }
      else if (!result.ok) await nAlert(result.msg || "未选择目录", "提示");
    } catch (error) { await nAlert(String(error), "出错"); }
  }

  function init() {
    if (initialized) return;
    initialized = true;
    $("#refresh").addEventListener("click", scan);
    $("#chooseProject").addEventListener("click", chooseProject);
    $("#clearProject").addEventListener("click", async () => { $("#projectPath").value = ""; await scan(); });
    $("#projectPath").addEventListener("change", scan);
    $("#projectPath").addEventListener("keydown", (event) => { if (event.key === "Enter") scan(); });
    $("#saveConfig").addEventListener("click", saveConfig);
    $("#testConn").addEventListener("click", testConn);
    $("#srcAdd").addEventListener("click", addSource);
    $("#srcDel").addEventListener("click", delSource);
    $("#linkUpdate").addEventListener("click", (event) => { event.preventDefault(); checkUpdate(); });
    $("#linkFeedback").addEventListener("click", (event) => { event.preventDefault(); openUrl("https://github.com/yc-2018/opensearch-log-mcp/issues/new"); });
    $("#srcEnabled").addEventListener("change", () => { commitForm(); renderTabs(); });
    $("#srcDefault").addEventListener("change", () => {
      commitForm();
      const s = cfgSources[activeIdx];
      if ($("#srcDefault").checked) cfgDefault = s.name;
      else if (isDefault(s)) cfgDefault = null;
      renderTabs();
    });
    loadConfig();
    loadVersion();
    scan();
  }

  window.addEventListener("pywebviewready", init);
  if (window.pywebview && window.pywebview.api) init();
})();
