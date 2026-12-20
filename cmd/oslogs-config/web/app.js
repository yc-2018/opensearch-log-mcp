"use strict";
const $ = (id) => document.getElementById(id);
const token = location.hash.slice(1) || sessionStorage.getItem("oslogs");
if (token) sessionStorage.setItem("oslogs", token);
history.replaceState(null, "", location.pathname);
let state,
  page = "agents",
  scope = "global",
  project = "",
  current = 0,
  primary = -1,
  dirty = false,
  timer;
function el(tag, content, cls) {
  const node = document.createElement(tag);
  if (content != null) node.textContent = content;
  if (cls) node.className = cls;
  return node;
}
function toast(msg, failed = false) {
  clearTimeout(timer);
  const box = $("toast");
  box.className = failed ? "error" : "";
  box.textContent = msg;
  box.hidden = false;
  timer = setTimeout(() => (box.hidden = true), failed ? 6000 : 3000);
}
async function api(path, body) {
  const opts = { headers: { Authorization: "Bearer " + token } };
  if (body !== undefined) {
    opts.method = "POST";
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  let res;
  try {
    res = await fetch("/api/" + path, opts);
  } catch {
    throw Error("本地服务连接已断开，请重新打开配置中心。");
  }
  if (res.status === 403) throw Error("此窗口已失效，请从配置中心重新打开。");
  const data = await res.json();
  if (!data.ok) throw Error(data.msg || "操作失败");
  return data;
}
async function busy(button, fn) {
  if (button.disabled) return;
  button.disabled = true;
  try {
    await fn();
  } catch (err) {
    toast(err.message, true);
  } finally {
    button.disabled = false;
  }
}
function navigate(next) {
  if (!state) return;
  page = next;
  document.body.dataset.page = page;
  for (const btn of document.querySelectorAll("[data-page]")) {
    const active = btn.dataset.page === page;
    btn.classList.toggle("active", active);
    btn.setAttribute("aria-current", active ? "page" : "false");
    $(btn.dataset.page).hidden = !active;
  }
  heading();
  window.scrollTo(0, 0);
}
function heading() {
  const items = state.agents;
  const count = items.filter(
    (a) => a[scope + "_installed"] && !a[scope + "_mismatch"],
  ).length;
  const enabled = state.config.sources.filter((s) => s.enabled).length;
  $("title").textContent = {
    agents: "Agent 接入",
    sources: "数据源",
    guide: "使用指南",
  }[page];
  $("description").textContent = {
    agents: `检测到 ${items.filter((a) => a.installed).length} 个客户端 · ${scope === "global" ? "全局" : "项目"}已接入 ${count} 个`,
    sources: `共 ${state.config.sources.length} 个 · 已启用 ${enabled} 个${dirty ? " · 更改未保存" : ""}`,
    guide: "配置连接后，通过 Agent 查询 OpenSearch 日志。",
  }[page];
}
for (const btn of document.querySelectorAll("[data-go],[data-page]"))
  btn.onclick = () => navigate(btn.dataset.go || btn.dataset.page);
function markDirty(changed) {
  dirty = changed;
  $("dirty").hidden = !changed;
  heading();
}
window.addEventListener("beforeunload", (e) => {
  if (dirty) {
    e.preventDefault();
    e.returnValue = true;
  }
});
let confirmResolve = null;
function askConfirm({
  title,
  message = "",
  detail = "",
  confirmText = "确定",
  danger = false,
}) {
  const dialog = $("confirmDialog");
  $("confirmTitle").textContent = title;
  $("confirmMessage").textContent = message;
  $("confirmMessage").hidden = !message;
  $("confirmDetail").textContent = detail;
  $("confirmDetail").hidden = !detail;
  $("confirmOk").textContent = confirmText;
  $("confirmOk").className = danger ? "danger" : "primary";
  dialog.returnValue = "cancel";
  return new Promise((resolve) => {
    confirmResolve = resolve;
    dialog.showModal();
    $("confirmCancel").focus();
  });
}
$("confirmCancel").onclick = () => $("confirmDialog").close("cancel");
$("confirmOk").onclick = () => $("confirmDialog").close("confirm");
$("confirmDialog").addEventListener("close", () => {
  const resolve = confirmResolve;
  confirmResolve = null;
  if (resolve) resolve($("confirmDialog").returnValue === "confirm");
});
async function confirmDiscard() {
  if (!dirty) return true;
  return askConfirm({
    title: "放弃未保存的修改？",
    message: "数据源还有未保存的更改。确定放弃吗？",
    confirmText: "放弃修改",
    danger: true,
  });
}
function acceptConfig(data) {
  Object.assign(state, data);
  const cfg = state.config;
  primary = cfg.sources.findIndex(
    (s) =>
      s.enabled && s.name.toLowerCase() === cfg.default_source.toLowerCase(),
  );
  current = Math.min(current, cfg.sources.length - 1);
  $("firstRun").hidden = data.saved;
  markDirty(false);
  showSource(current);
}
async function load() {
  if (!(await confirmDiscard())) return;
  $("content").inert = true;
  $("error").hidden = true;
  try {
    const data = await api(
      "bootstrap" + (project ? "?project=" + encodeURIComponent(project) : ""),
    );
    state = data;
    $("runtimeText").textContent = "本地服务运行中";
    document.querySelector(".connection").classList.add("connected");
    $("version").textContent = "v" + data.version;
    $("configPath").textContent = data.config_path;
    $("json").textContent = JSON.stringify(
      { mcpServers: { oslogs: data.runtime } },
      null,
      2,
    );
    acceptConfig(data);
    drawAgents();
    navigate(page);
    $("content").hidden = false;
  } catch (err) {
    $("error").textContent = err.message;
    $("error").hidden = false;
    $("runtimeText").textContent = "读取失败";
    document.querySelector(".connection").classList.remove("connected");
  } finally {
    $("loading").hidden = true;
    $("content").inert = false;
  }
}
$("refreshButton").onclick = (e) => busy(e.currentTarget, load);

const availableIcons = new Set(
  "antigravity claude codebuddy codex copilot cursor dsh gemini kiro opencode pi qoder qodercn qwen trae vscode workbuddy".split(
    " ",
  ),
);
function avatar(a) {
  const box = el("div", a.name[0], "avatar");
  const id = { "claude-desktop": "claude", "workbuddy-ai": "workbuddy" }[a.id] || a.id;
  if (availableIcons.has(id)) {
    const img = el("img");
    img.src = "/icons/" + id + ".svg";
    img.alt = "";
    box.replaceChildren(img);
  }
  return box;
}
const projectInput = () =>
  $("projectPath")
    .value.trim()
    .replace(/^"(.*)"$/, "$1");
function drawAgents() {
  const local = scope === "project",
    ready = !local || (!!project && projectInput() === project);
  for (const id of ["global", "project"])
    $(id).setAttribute("aria-pressed", String(id === scope));
  $("projectBar").hidden = !local;
  $("copyAgentPrompt").disabled = $("showAgentPrompt").disabled = !ready;
  const grid = $("agentGrid");
  grid.replaceChildren();
  heading();
  $("scopeNote").textContent = local
    ? "项目配置使用本机路径。提交到版本库前，请检查是否适合团队共享。"
    : "接入后请重新加载 Agent。移除仅删除所选配置中的 oslogs 条目。";
  if (!ready) {
    grid.append(
      el("div", "选择项目文件夹，或输入完整路径并点击“应用”。", "empty"),
    );
    return;
  }
  const query = $("agentFilter").value.trim().toLowerCase();
  const key = scope + "_installed";
  const rank = (a) => (a[key] ? 0 : a.installed ? 1 : 2);
  const list = state.agents
    .filter(
      (a) =>
        (!local || a.project_supported) &&
        (a.name + " " + a.id).toLowerCase().includes(query),
    )
    .sort((a, b) => rank(a) - rank(b));
  for (const a of list) {
    const row = el("div", null, "row");
    const details = el("div");
    const path = a[scope + "_config"];
    const installed = a[key];
    const inherited = local && !installed && a.global_installed;
    const mismatch = inherited ? a.global_mismatch : a[scope + "_mismatch"];
    const problem = local
      ? a.project_error || (!installed && a.error)
      : a.error;
    const note = el(
      "small",
      problem ||
        (a.managed
          ? "请在 DSH 的 Plugins 中管理"
          : mismatch
            ? inherited
              ? "请在全局配置中核对 oslogs"
              : "已有 oslogs 指向其他程序或参数 · " + path
            : path),
    );
    note.title = note.textContent;
    details.append(el("strong", a.name), note);
    const status = problem
      ? "配置异常"
      : mismatch
        ? "命令不同"
        : installed
          ? "已接入"
          : inherited
            ? "全局已接入"
            : a.installed
              ? "已检测"
              : "未检测到";
    const button = el(
      "button",
      a.managed
        ? "插件管理"
        : installed
          ? "移除"
          : inherited
            ? "全局管理"
            : "一键接入",
      installed ? "" : "install",
    );
    button.title = path;
    button.disabled = !!problem || inherited || a.managed;
    button.onclick = () =>
      busy(button, async () => {
        const remove = installed;
        const request = { id: a.id, scope, project: local ? project : "" };
        const extra =
          (a.id === "dsh" ? "\n将同步处理已有的 DSH 配置档。" : "") +
          (mismatch
            ? "\n这个同名条目的启动命令与当前版本不同。确认移除后，可重新接入新版。"
            : "");
        if (remove) {
          const ok = await askConfirm({
            title: `移除 ${a.name} 的 oslogs？`,
            message: `从${local ? "项目" : "全局"}配置中移除 oslogs。`,
            detail: `${path}${extra}\n其他服务将保留。`,
            confirmText: "移除",
            danger: true,
          });
          if (!ok) return;
        } else if (!a.installed || a.id === "dsh") {
          const ok = await askConfirm({
            title: `接入 ${a.name}？`,
            message: `将为 ${a.name} 添加 oslogs，保留已有服务。`,
            detail: `${path}${extra}`,
            confirmText: "一键接入",
          });
          if (!ok) return;
        }
        await api("agents/" + (remove ? "uninstall" : "install"), request);
        await scan(project);
        toast(
          remove
            ? "已移除 oslogs，请重新加载 Agent"
            : "已接入 " + a.name + "，请重新加载 Agent",
        );
      });
    row.append(
      avatar(a),
      details,
      el(
        "span",
        status,
        "status " +
          (problem || mismatch ? "warn" : installed || inherited ? "ok" : ""),
      ),
      button,
    );
    grid.append(row);
  }
  if (!list.length)
    grid.append(
      el("div", "未找到匹配的 Agent。可以复制上方安装提示词。", "empty"),
    );
}
let scanId = 0;
async function scan(path) {
  const id = ++scanId;
  const data = await api("agents?project=" + encodeURIComponent(path));
  if (id !== scanId) return;
  project = path;
  state.agents = data.agents;
  drawAgents();
}
for (const id of ["global", "project"])
  $(id).onclick = () => {
    scope = id;
    drawAgents();
  };
$("agentFilter").oninput = drawAgents;
$("projectPath").oninput = drawAgents;
$("projectPath").onkeydown = (e) => {
  if (e.key === "Enter") $("applyProject").click();
};
$("applyProject").onclick = (e) =>
  busy(e.currentTarget, async () => {
    if (!projectInput()) throw Error("请先输入项目文件夹路径");
    await scan(projectInput());
  });
$("chooseProject").onclick = (e) =>
  busy(e.currentTarget, async () => {
    const { path } = await api("choose", {});
    if (!path) return;
    $("projectPath").value = path;
    drawAgents();
    await scan(path);
  });

function promptText() {
  const target =
    scope === "global"
      ? "当前用户的全局配置"
      : `这个项目的配置（目录为 ${JSON.stringify(project)}）`;
  return `请在你自己所在的 Agent 客户端中添加本机只读 OpenSearch 日志 MCP 服务 oslogs。只修改${target}。

1. 确认当前客户端、版本和官方 MCP 配置方式，优先使用官方 CLI 或受支持的配置文件。若不支持本地 stdio、指定范围或无法访问此程序，请停止并说明原因，不要更改其他客户端或范围。
2. 按本客户端格式添加以下服务。传输方式为 stdio，command 是可执行文件的绝对路径，args 是独立参数数组。将路径作为普通数据处理，不要通过 shell 拼接执行。
${$("json").textContent}
3. 修改前备份已有配置，保留其他服务、设置和注释。oslogs 已相同则跳过，同名但内容不同先征求我确认。不要读取、修改或输出 config.local.json 的内容，不要索取、复制或写入日志账号及密码。
4. 通过 MCP tools/list 验证工具是否加载，可调用 list_sources 验证服务。若暂时只能用 --list-tools 检查程序，请告知我重启或重新加载的方法，并区分已完成与待验证的步骤。
5. 告诉我修改的文件、验证结果以及如何仅移除 oslogs 回滚。`;
}
function preview() {
  $("promptText").value = promptText();
  $("copyResult").textContent = "";
  $("promptModal").showModal();
}
async function copy(prompt) {
  const value = prompt ? promptText() : $("json").textContent;
  const modal = $("promptModal");
  try {
    await navigator.clipboard.writeText(value);
    if (modal.open) $("copyResult").textContent = "已复制";
    else toast(prompt ? "已复制安装提示词，粘贴给 Agent 即可" : "已复制 JSON");
  } catch {
    if (prompt) {
      if (!modal.open) preview();
      $("promptText").select();
      $("copyResult").textContent = "请按 Ctrl+C 复制选中文本";
    } else {
      window.getSelection().selectAllChildren($("json"));
      toast("请按 Ctrl+C 复制选中的 JSON");
    }
  }
}
$("showAgentPrompt").onclick = preview;
$("closePrompt").onclick = () => $("promptModal").close();
$("copyAgentPrompt").onclick = $("modalCopyPrompt").onclick = () => copy(true);
$("copyJSON").onclick = () => copy(false);

const fields = {
  Name: "name",
  Url: "url",
  User: "user",
  Password: "password",
  Index: "index",
  Window: "default_window",
  Timeout: "timeout",
  TLS: "verify_tls",
  Enabled: "enabled",
};
const form = $("sourceForm");
function sourceList() {
  const list = $("sourceList");
  list.replaceChildren();
  state.config.sources.forEach((s, i) => {
    const button = el(
      "button",
      null,
      "source-item" + (i === current ? " active" : ""),
    );
    const name = el("div", s.name || "未命名");
    name.append(el("small", s.index));
    button.append(
      name,
      el("span", i === primary ? "默认" : s.enabled ? "启用" : "停用"),
    );
    button.onclick = () => showSource(i);
    list.append(button);
  });
  $("deleteSource").disabled = state.config.sources.length === 1;
}
function showSource(i) {
  current = i;
  const s = state.config.sources[i];
  for (const [id, k] of Object.entries(fields)) {
    const input = $("source" + id);
    if (input.type === "checkbox") input.checked = s[k];
    else input.value = s[k];
  }
  $("sourceDefault").checked = primary === i;
  $("sourceDefault").disabled = !s.enabled;
  $("sourcePassword").placeholder =
    state.keep[i] != null ? "留空保留已存密码" : "请输入密码";
  $("forget").checked = !!s.forget;
  $("forget").disabled = state.keep[i] == null;
  $("sourceStatus").textContent = "";
  $("indexPicker").hidden = true;
  $("indexPicker").replaceChildren();
  sourceList();
}
form.oninput = (e) => {
  const s = state.config.sources[current];
  for (const [id, k] of Object.entries(fields)) {
    const input = $("source" + id);
    s[k] = input.type === "checkbox" ? input.checked : input.value;
  }
  if (e.target === $("forget") && e.target.checked)
    s.password = $("sourcePassword").value = "";
  if (s.password) $("forget").checked = false;
  s.forget = $("forget").checked;
  $("sourceDefault").disabled = !s.enabled;
  if (!s.enabled) $("sourceDefault").checked = false;
  if ($("sourceDefault").checked) primary = current;
  else if (primary === current) primary = -1;
  $("sourceStatus").textContent = "";
  markDirty(true);
  sourceList();
};
$("addSource").onclick = () => {
  const items = state.config.sources;
  items.push({
    name: "",
    url: "",
    user: "",
    password: "",
    index: "logs-*",
    default_window: "3h",
    timeout: 30,
    verify_tls: true,
    enabled: true,
  });
  state.keep.push(null);
  markDirty(true);
  showSource(items.length - 1);
  $("sourceName").focus();
};
$("deleteSource").onclick = async () => {
  const items = state.config.sources;
  if (items.length < 2) return;
  const ok = await askConfirm({
    title: "删除这个数据源？",
    message: `将从列表中删除“${items[current].name || "未命名"}”。`,
    detail: "点击“保存全部”后才会生效。",
    confirmText: "删除",
    danger: true,
  });
  if (!ok) return;
  items.splice(current, 1);
  state.keep.splice(current, 1);
  if (current === primary) primary = -1;
  else if (current < primary) primary--;
  markDirty(true);
  showSource(Math.min(current, items.length - 1));
};
function draft(test) {
  const indexes = test ? [current] : state.config.sources.map((_, i) => i);
  const sources = indexes.map((i) => {
    const { forget, ...s } = state.config.sources[i];
    for (const k of ["name", "index", "url", "default_window"])
      s[k] = s[k].trim();
    s.timeout = Number(s.timeout);
    if (!Number.isInteger(s.timeout) || s.timeout < 1 || s.timeout > 3600)
      throw Error((s.name || "未命名") + " 的超时须为 1 至 3600 秒的整数");
    return s;
  });
  const keep = indexes.map((i) =>
    state.config.sources[i].forget ? null : state.keep[i],
  );
  return {
    config: {
      sources,
      default_source: test ? "" : sources[primary]?.name || "",
    },
    keep,
    revision: state.revision,
  };
}
async function submit(test) {
  if (!form.reportValidity() || $("content").inert) return;
  const label = $("sourceStatus");
  label.className = "";
  label.textContent = test ? "正在验证账号和索引访问权限…" : "正在保存…";
  $("content").inert = true;
  $("refreshButton").disabled = true;
  try {
    const data = await api("config/" + (test ? "test" : "save"), draft(test));
    if (!test) acceptConfig(data);
    label.className = "ok";
    label.textContent = test
      ? `连接成功，用时 ${data.ms} 毫秒`
      : "已保存全部数据源，请重新加载 Agent 的 MCP 服务。";
  } catch (err) {
    label.className = "warn";
    label.textContent = err.message;
  } finally {
    $("content").inert = false;
    $("refreshButton").disabled = false;
  }
}
form.onsubmit = (e) => {
  e.preventDefault();
  submit(false);
};
$("testSource").onclick = () => submit(true);
function fillIndex(value) {
  $("sourceIndex").value = value;
  $("sourceIndex").dispatchEvent(new Event("input", { bubbles: true }));
}
$("indexPicker").onchange = (e) => fillIndex(e.target.value);
$("loadIndexes").onclick = () =>
  busy($("loadIndexes"), async () => {
    if (!form.reportValidity()) return;
    const label = $("sourceStatus");
    label.className = "";
    label.textContent = "正在读取索引列表…";
    try {
      const data = await api("config/indices", draft(true));
      const picker = $("indexPicker");
      picker.replaceChildren();
      const placeholder = el("option", "选择索引");
      placeholder.value = "";
      picker.append(placeholder);
      for (const name of data.indices) {
        const option = el("option");
        option.value = name;
        option.textContent = name;
        picker.append(option);
      }
      picker.hidden = !data.indices.length;
      if (data.indices.length && !$("sourceIndex").value) {
        fillIndex(data.indices[0]);
        picker.value = data.indices[0];
      }
      label.className = "ok";
      label.textContent = data.indices.length
        ? `已读取 ${data.indices.length} 个索引，选择一个即可填入`
        : "该账号没有可读取的索引，请手动填写索引模式";
    } catch (err) {
      label.className = "warn";
      label.textContent = err.message;
    }
  });
$("update").onclick = (e) =>
  busy(e.currentTarget, async () => {
    if (!state) throw Error("请等待配置加载完成");
    const { latest } = await api("update");
    const newer =
      latest
        .replace(/^v/, "")
        .localeCompare(state.version, undefined, { numeric: true }) > 0;
    $("updateText").textContent = newer
      ? "有可用更新 " + latest
      : `当前版本 v${state.version}，已是最新版本。`;
    $("updates").showModal();
  });
$("dismiss").onclick = () => $("updates").close();
$("quit").onclick = (e) =>
  busy(e.currentTarget, async () => {
    if (!(await confirmDiscard())) return;
    await api("quit", {});
    dirty = false;
    sessionStorage.removeItem("oslogs");
    const done = el("div", null, "empty");
    done.append(
      el("h2", "配置中心已退出"),
      el("p", "可以关闭此窗口。已配置的 Agent 可继续使用 oslogs。"),
    );
    document.body.replaceChildren(done);
  });
$("removeMCP").onclick = (e) =>
  busy(e.currentTarget, async () => {
    if (!state) throw Error("请等待配置加载完成");
    const first = await askConfirm({
      title: "移除 MCP 功能？",
      message: "将清除所有 Agent 中的 oslogs 接入，并删除本机 MCP 的全部数据。",
      detail:
        "会删除：\n• 全部数据源、账号和密码\n• Agent 全局配置及当前项目中的 oslogs 条目\n• 已安装的 MCP 服务、备份、配置和缓存" +
        (dirty ? "\n\n当前未保存的更改也会被丢弃。" : ""),
      confirmText: "继续",
      danger: true,
    });
    if (!first) return;
    const second = await askConfirm({
      title: "最后确认：永久清除所有 MCP 数据？",
      message: "此操作不可恢复。确认后将立即删除所有本机 MCP 数据，并关闭配置中心。",
      detail: "删除后 Agent 将无法再调用 oslogs。如需使用，可以重新打开配置中心并保存数据源。",
      confirmText: "确认全部清除",
      danger: true,
    });
    if (!second) return;
    await api("remove-all", { project: project || "" });
    dirty = false;
    sessionStorage.removeItem("oslogs");
    const done = el("div", null, "empty");
    done.append(
      el("h2", "MCP 已移除"),
      el("p", "所有 MCP 数据已清除，窗口即将自动关闭。"),
    );
    document.body.replaceChildren(done);
  });
load();
