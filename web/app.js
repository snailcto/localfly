"use strict";
const $ = (id) => document.getElementById(id);
const hasDesktop = !!window.webkit?.messageHandlers?.native;
document.documentElement.classList.toggle("browser-host", !hasDesktop);
const icon = (name, cls = "") =>
  `<svg class="${cls}" aria-hidden="true"><use href="#i-${name}"/></svg>`;
const esc = (s) =>
  String(s ?? "").replace(
    /[&<>"']/g,
    (c) =>
      ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[
        c
      ],
  );
let state = null,
  active = "",
  revision = -1,
  items = new Map(),
  hasMore = false,
  loading = false,
  timer = null,
  toastTimer = null,
  modalMode = "",
  modalPending = "",
  dismissed = new Set(),
  drafts = new Map(),
  dragDepth = 0,
  fetchGeneration = 0,
  messageSignature = null,
  sendBusy = false,
  pendingRefresh = false,
  fetchFailures = 0,
  focusLatestPeer = "";
const statusLabel = {
  queued: t("准备发送"),
  sending: t("发送中"),
  receiving: t("接收中"),
  sent: t("已发送"),
  received: t("已接收"),
  failed: t("传输失败"),
  cancelled: t("已取消"),
};
const byte = (n) => {
  if (!Number.isFinite(n) || n < 0) return "0 B";
  if (n < 1024) return n + " B";
  const i = Math.min(Math.floor(Math.log(n) / Math.log(1024)), 4);
  return (
    (n / 1024 ** i).toFixed(i > 1 ? 1 : 0) +
    " " +
    ["B", "KB", "MB", "GB", "TB"][i]
  );
};
const peerNow = () => state?.peers.find((p) => p.id === active);
const ready = () => {
  const p = peerNow();
  return p?.trusted && p?.online;
};
function native(action, data = {}) {
  if (window.webkit?.messageHandlers?.native) {
    window.webkit.messageHandlers.native.postMessage({ action, ...data });
    return true;
  }
  return false;
}
async function api(path, body) {
  const options =
    body === undefined
      ? {}
      : {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        };
  const res = await fetch("/api/" + path, options);
  const value = await res.json();
  if (!res.ok) throw new Error(value.error || t("请求失败"));
  return value;
}
function toast(message, error = false) {
  clearTimeout(toastTimer);
  $("toast").textContent = t(message);
  $("toast").classList.toggle("error", error);
  $("toast").classList.remove("hidden");
  toastTimer = setTimeout(
    () => $("toast").classList.add("hidden"),
    error ? 6500 : 3500,
  );
}
window.nativeNotice = ({ message, error = false }) => {
  toast(message, error);
  refresh();
};
function closeModal() {
  native("hotkeyCapture", { enabled: false });
  if (modalPending) dismissed.add(modalPending);
  modalMode = "";
  modalPending = "";
  $("modal").classList.add("hidden");
  $("modal-content").replaceChildren();
}
function shortcutLabel(shortcut) {
  const s = shortcut || { key: "V", modifiers: 7 };
  return (
    (s.modifiers & 4 ? "⌃" : "") +
    (s.modifiers & 2 ? "⌥" : "") +
    (s.modifiers & 8 ? "⇧" : "") +
    (s.modifiers & 1 ? "⌘" : "") +
    s.key
  );
}
async function savePreference(patch) {
  const preferences = await api("preferences", patch);
  if (state) state.preferences = preferences;
  await refresh(true);
  return preferences;
}
function openPreferences() {
  const p = state?.preferences || {};
  openModal(
    "<div class=modal-icon>" +
      icon("settings") +
      "</div><h2 id=modal-title><span data-i18n=\"偏好设置\">偏好设置</span></h2>" +
      "<label for=\"language-select\"><span data-i18n=\"语言\">语言</span></label><select id=\"language-select\"><option value=\"system\" data-i18n=\"跟随系统\">跟随系统</option><option value=\"zh-CN\">简体中文</option><option value=\"zh-TW\">繁體中文</option><option value=\"en\">English</option></select>" +
      "<label class=\"preference-toggle\" for=\"show-assistant\"><span><b><span data-i18n=\"显示悬浮助手\">显示悬浮助手</span></b><small><span data-i18n=\"在桌面显示快速发送悬浮球。\">在桌面显示快速发送悬浮球。</span></small></span><input id=\"show-assistant\" type=\"checkbox\" role=\"switch\" " + (p.showAssistant !== false ? "checked" : "") + '></label>' +
      "<label for=device-name><span data-i18n=\"这台设备的名称\">这台设备的名称</span></label><div class=device-name-actions><input id=device-name maxlength=100><button id=device-name-save class=secondary-button><span data-i18n=\"保存名称\">保存名称</span></button></div><p class=modal-help><span data-i18n=\"首次默认使用当前用户名，修改后同一局域网可见，已有配对不受影响。\">首次默认使用当前用户名，修改后同一局域网可见，已有配对不受影响。</span></p>" +
      "<label class=preference-toggle for=auto-open-received><span><b><span data-i18n=\"收到消息时自动打开会话\">收到消息时自动打开会话</span></b><small><span data-i18n=\"打开对应设备的会话，定位最新记录。\">打开对应设备的会话，定位最新记录。</span></small></span><input id=auto-open-received type=checkbox " +
      (p.autoOpenReceived !== false ? "checked" : "") +
      "></label>" +
      "<label class=preference-toggle for=clipboard-prompt><span><b><span data-i18n=\"悬停显示发送\">悬停显示发送</span></b><small><span data-i18n=\"复制后移到悬浮球，球内显示“发送”，单击或回车发送；拖入文件、图片直接发送。\">复制后移到悬浮球，球内显示“发送”，单击或回车发送；拖入文件、图片直接发送。</span></small></span><input id=clipboard-prompt type=checkbox " +
      (p.clipboardPrompt !== false ? "checked" : "") +
      "></label>" +
      "<label for=clipboard-shortcut><span data-i18n=\"全局快捷键 · 直接发送当前剪贴板\">全局快捷键 · 直接发送当前剪贴板</span></label>" +
      "<input id=clipboard-shortcut class=shortcut-recorder readonly>" +
      "<div id=shortcut-status class=modal-error></div><div class=shortcut-actions><button id=shortcut-default class=secondary-button><span data-i18n=\"恢复默认\">恢复默认</span></button><span><span data-i18n=\"点击上方后按下新组合\">点击上方后按下新组合</span></span></div>" +
      "<p class=modal-help><span data-i18n=\"默认 ⌃⌥⌘V（Control + Option + Command + V）。至少搭配其中两个修饰键与字母或数字。发送给当前选中的在线设备，无需移动鼠标。注册冲突会显示在这里。\">默认 ⌃⌥⌘V（Control + Option + Command + V）。至少搭配其中两个修饰键与字母或数字。发送给当前选中的在线设备，无需移动鼠标。注册冲突会显示在这里。</span></p>",
    "preferences",
  );
  if (!hasDesktop) {
    for (const id of ["show-assistant", "auto-open-received", "clipboard-prompt"]) {
      $(id).closest("label").classList.add("hidden");
    }
    for (const node of $("modal-content").querySelectorAll(
      '[for="clipboard-shortcut"], #clipboard-shortcut, #shortcut-status, .shortcut-actions, .shortcut-actions + .modal-help',
    )) node.classList.add("hidden");
  }
  $("language-select").value = p.language || "system";
  $("language-select").onchange = async event => {
    const selected = event.target.value;
    const draft = $("device-name").value;
    event.target.disabled = true;
    try {
      await savePreference({ language: selected });
      openPreferences();
      $("device-name").value = draft;
    } catch (error) {
      toast(error.message, true);
      event.target.disabled = false;
      event.target.value = state.preferences.language || "system";
    }
  };
  $("device-name").value = state?.name || "";
  $("device-name-save").onclick = async () => {
    const button = $("device-name-save");
    button.disabled = true;
    try {
      await api("device", { name: $("device-name").value });
      toast(t("设备名称已保存"));
      await refresh(true);
    } catch (error) { toast(error.message, true); }
    finally { button.disabled = false; }
  };
  $("device-name").onkeydown = (event) => { if (event.key === "Enter") { event.preventDefault(); $("device-name-save").click(); } };
  for (const [id, key] of [
    ["show-assistant", "showAssistant"],
    ["auto-open-received", "autoOpenReceived"],
    ["clipboard-prompt", "clipboardPrompt"],
  ]) {
    $(id).onchange = async (event) => {
      const input = event.target,
        value = input.checked;
      input.disabled = true;
      try {
        await savePreference({ [key]: value });
        toast(t("设置已保存"));
      } catch (error) {
        input.checked = !value;
        toast(error.message, true);
      } finally {
        input.disabled = false;
      }
    };
  }
  const recorder = $("clipboard-shortcut");
  recorder.value = shortcutLabel(p.clipboardShortcut);
  recorder.onfocus = () => {
    native("hotkeyCapture", { enabled: true });
    recorder.value = t("按下快捷键…");
  };
  recorder.onblur = () => {
    native("hotkeyCapture", { enabled: false });
    recorder.value = shortcutLabel(state?.preferences?.clipboardShortcut);
  };
  const saveShortcut = async (shortcut) => {
    try {
      await savePreference({ clipboardShortcut: shortcut });
      recorder.value = shortcutLabel(shortcut);
      toast(t("快捷键已保存，正在检查占用"));
    } catch (error) {
      toast(error.message, true);
      recorder.value = shortcutLabel(state?.preferences?.clipboardShortcut);
    }
  };
  recorder.onkeydown = async (event) => {
    event.preventDefault();
    event.stopPropagation();
    if (event.key === "Escape") {
      recorder.blur();
      return;
    }
    const code = event.code;
    const key = code.startsWith("Key")
      ? code.slice(3)
      : code.startsWith("Digit")
        ? code.slice(5)
        : "";
    if (!/^[A-Z0-9]$/.test(key)) return;
    const modifiers =
      (event.metaKey ? 1 : 0) |
      (event.altKey ? 2 : 0) |
      (event.ctrlKey ? 4 : 0) |
      (event.shiftKey ? 8 : 0);
    recorder.blur();
    await saveShortcut({ key, modifiers });
  };
  $("shortcut-default").onclick = () =>
    saveShortcut({ key: "V", modifiers: 7 });
  $("shortcut-status").textContent = t(state?.shortcutError || "");
}
function openModal(html, mode, pending = "") {
  modalMode = mode;
  modalPending = pending;
  $("modal-content").innerHTML = html;
  I18n.translate($("modal-content"));
  $("modal").classList.remove("hidden");
  setTimeout(() => {
    const focus = $("modal-content").querySelector("input,button");
    focus?.focus();
  }, 60);
}
async function discoverDevices() {
  try {
    await api("discover", {});
    toast(t("正在搜索局域网，请点击左侧发现的设备"));
    $("peers").scrollIntoView({ behavior: "smooth", block: "nearest" });
    await refresh(true);
  } catch (error) { toast(error.message, true); }
}
async function beginPair(id) {
  try {
    const pending = await api("pair", { id });
    dismissed.delete(pending.id);
    showOutgoing(pending);
    await refresh();
  } catch (e) {
    toast(e.message, true);
  }
}
function showOutgoing(p) {
  openModal(
    `<div class="modal-icon">${icon("link")}</div><h2 id="modal-title"><span data-i18n="等待对方确认">等待对方确认</span></h2><p><span data-i18n="已向">已向</span> <b>${esc(p.peer.name)}</b> <span data-i18n="发出配对申请。">发出配对申请。</span><br><span data-i18n="请核对两台设备上显示的配对码。">请核对两台设备上显示的配对码。</span></p><div class="modal-code">${esc(p.code)}</div><p><span data-i18n="对方同意后保存配对凭证，重启或 IP 改变后自动重连。申请在两分钟后失效。">对方同意后保存配对凭证，重启或 IP 改变后自动重连。申请在两分钟后失效。</span></p><button id="pair-done" class="primary-button"><span data-i18n="知道了">知道了</span></button>`,
    "outgoing",
    p.id,
  );
  $("pair-done").onclick = closeModal;
}
function showIncoming(p) {
  openModal(
    `<div class="modal-icon">${icon("mac")}</div><h2 id="modal-title"><span data-i18n="有一台设备想与你连接">有一台设备想与你连接</span></h2><p><b>${esc(p.peer.name)}</b> <span data-i18n="请求建立局域网连接。">请求建立局域网连接。</span><br><span data-i18n="请确认两端配对码相同，并认识这台设备。">请确认两端配对码相同，并认识这台设备。</span></p><div class="modal-code">${esc(p.code)}</div><div id="modal-error" class="modal-error"></div><div class="modal-buttons"><button id="pair-reject" class="secondary-button"><span data-i18n="拒绝">拒绝</span></button><button id="pair-accept" class="primary-button"><span data-i18n="同意并连接">同意并连接</span> ${icon("check")}</button></div><p class="modal-help"><span data-i18n="连接后，对方可向你发送文字和文件。">连接后，对方可向你发送文字和文件。</span><br><span data-i18n="你可以随时在会话右上角断开并取消配对。">你可以随时在会话右上角断开并取消配对。</span></p>`,
    "incoming",
    p.id,
  );
  $("pair-reject").onclick = () => respond(p.id, false);
  $("pair-accept").onclick = () => respond(p.id, true);
}
async function respond(id, accept) {
  const b = $("pair-accept");
  if (b) b.disabled = true;
  try {
    await api("respond", { id, accept });
    closeModal();
    toast(accept ? t("连接成功，开始传送吧") : t("已拒绝连接"));
    await refresh();
  } catch (e) {
    if ($("modal-error")) $("modal-error").textContent = t(e.message);
    else toast(e.message, true);
  } finally {
    if (b) b.disabled = false;
  }
}
function renderPeers() {
  if (!state) return;
  $("peers").innerHTML = state.peers.length
    ? state.peers
        .map(
          (p) =>
            `<button class="peer-item ${p.id === active ? "selected" : ""}" data-peer="${p.id}" title="${esc(p.trusted ? t("已保留配对凭证，地址变化后自动重连") : t("点击申请连接"))}"><span class="peer-avatar">${icon("mac")}</span><span class="peer-info"><strong>${esc(p.name)}</strong><small class="${p.online && p.trusted ? "online" : ""}"><span class="status-dot ${p.online ? "green" : ""}" style="${p.online ? "" : "background:#bcc4b5"}"></span>${p.trusted ? (p.online ? t("已连接 · 可以传送") : t("暂时离线 · 自动重连")) : p.online ? t("已发现 · 点击连接") : t("已断开 · 历史保留")}</small></span>${icon("arrow", "arrow")}</button>`,
        )
        .join("")
    : `<div class="empty-chat" style="min-height:125px;padding:20px 8px">${icon("mac")}<p><span data-i18n="等待另一台设备出现">等待另一台设备出现</span></p><small><span data-i18n="在对方也打开 LocalFly">在对方也打开 LocalFly</span></small></div>`;
}
function renderHeading() {
  const p = peerNow();
  $("welcome").classList.toggle("hidden", !!p);
  $("chat").classList.toggle("hidden", !p);
  $("disconnect-button").classList.toggle("hidden", !p?.trusted);
  if (!p) {
    $("conversation-heading").innerHTML =
      "<span class=\"eyebrow\">YOUR LOCAL CONNECTION</span><h1><span data-i18n=\"传递，自在发生。\">传递，自在发生。</span></h1>";
    $("connection-badge").innerHTML = icon("lock") + t("本地加密传输");
    return;
  }
  $("conversation-heading").innerHTML =
    `<span class="eyebrow">${p.trusted ? "CONNECTED SPACE" : "LOCAL CONVERSATION"}</span><h1>${esc(p.name)}</h1>`;
  $("connection-badge").innerHTML =
    `<span class="status-dot ${p.trusted && p.online ? "green" : ""}" style="${p.trusted && p.online ? "" : "background:#b7bfaf"}"></span>${p.trusted ? (p.online ? t("已连接 · TLS 加密") : t("离线 · 等待重连")) : t("尚未配对")}`;
  $("connection-badge").classList.toggle("connected", !!p.trusted && p.online);
  const enabled = !!ready();
  $("text-input").disabled = !enabled;
  $("send-button").disabled = !enabled || sendBusy;
  $("choose-files").disabled = !enabled;
  $("choose-images").disabled = !enabled;
  $("offline-note").classList.toggle("hidden", enabled);
  if (!enabled) {
    $("offline-note").innerHTML = p.trusted
      ? t("正在自动寻找此设备，重启或地址变化后无需重新配对。")
      : "<span data-i18n=\"此设备尚未连接，历史记录仍然保存在本机。\">此设备尚未连接，历史记录仍然保存在本机。</span> <button id=\"reconnect-peer\"><span data-i18n=\"重新配对\">重新配对</span></button>";
    const b = $("reconnect-peer");
    if (b) b.onclick = () => beginPair(p.id);
  }
}
function renderPending() {
  const pending = state.pending || [];
  if (modalPending && !pending.some((p) => p.id === modalPending)) {
    const was = modalMode;
    const p = peerNow();
    closeModal();
    if (was === "outgoing" && p?.trusted) toast(t("配对成功，已建立连接"));
    else if (was === "outgoing") toast(t("配对请求已结束或过期"));
  }
  const incoming = pending.find((p) => p.incoming && !dismissed.has(p.id));
  if (incoming && modalMode !== "incoming") showIncoming(incoming);
  $("pending-banner").classList.toggle("hidden", pending.length === 0);
  if (pending.length) {
    const p = pending[0];
    $("pending-banner").innerHTML =
      `<span>${p.incoming ? t("收到来自") : t("等待")} <b>${esc(p.peer.name)}</b> ${p.incoming ? t("的配对申请") : t("确认连接")} <span data-i18n="· 配对码">· 配对码</span> <strong>${esc(p.code)}</strong></span><button id="review-pair">${p.incoming ? t("查看申请") : t("查看配对码")}</button>`;
    $("review-pair").onclick = () => {
      dismissed.delete(p.id);
      p.incoming ? showIncoming(p) : showOutgoing(p);
    };
  }
}
function dateLabel(timestamp) {
  const d = new Date(timestamp),
    today = new Date();
  if (d.toDateString() === today.toDateString()) return t("今天");
  const yesterday = new Date();
  yesterday.setDate(yesterday.getDate() - 1);
  if (d.toDateString() === yesterday.toDateString()) return t("昨天");
  return d.toLocaleDateString(I18n.language, {
    year: "numeric",
    month: "long",
    day: "numeric",
  });
}
function messageHTML(m) {
  const ongoing = ["queued", "sending", "receiving"].includes(m.status),
    complete = ["sent", "received"].includes(m.status),
    image = /\.(png|jpe?g|gif|webp)$/i.test(m.name || ""),
    out = m.direction === "out";
  const actions = [];
  if (m.kind === "text")
    actions.push(
      `<button data-action="copy" data-id="${m.id}">${icon("copy")}<span data-i18n="复制文字">复制文字</span></button>`,
    );
  if (m.kind === "file" && complete) {
    actions.push(
      `<button data-action="open" data-id="${m.id}"><span data-i18n="打开">打开</span></button>`,
      `<button data-action="save" data-id="${m.id}">${icon("download")}<span data-i18n="另存为">另存为</span></button>`,
      ...(hasDesktop ? [`<button data-action="reveal" data-id="${m.id}">${icon("folder")}<span data-i18n="显示位置">显示位置</span></button>`] : []),
    );
  }
  if (ongoing)
    actions.push(
      `<button data-action="cancel" data-id="${m.id}"><span data-i18n="取消">取消</span></button>`,
    );
  if (out && ["failed", "cancelled"].includes(m.status))
    actions.push(
      `<button data-action="retry" data-id="${m.id}">${icon("refresh")}<span data-i18n="重试">重试</span></button>`,
    );
  const content =
    m.kind === "text"
      ? `<div class="text-bubble">${esc(m.text)}</div>`
      : `<div class="file-card">${image && complete ? `<img class="image-preview" src="/api/file/${m.id}?preview=1" alt="${esc(m.name)}" loading="lazy" data-action="open" data-id="${m.id}">` : ""}<div class="file-info"><span class="file-type ${image ? "image-type" : ""}">${icon(image ? "image" : "file")}</span><div class="file-details"><b>${esc(m.name)}</b><small>${byte(m.size)} · ${image ? t("图片") : esc(m.name.split(".").length > 1 ? m.name.split(".").pop().toUpperCase() : t("文件"))}</small></div>${complete ? icon("check") : ""}</div>${ongoing ? `<div class="progress-track"><div class="progress-bar" data-progress="${m.id}" style="width:0%"></div></div><div class="transfer-detail" data-detail="${m.id}"><span>${statusLabel[m.status]}</span><span>0%</span></div>` : ""}</div>`;
  return `<article class="message ${out ? "out" : "in"}" data-message="${m.id}"><div class="message-meta"><span>${out ? t("我") : esc(peerNow()?.name || t("对方"))}</span><time>${new Date(m.created).toLocaleTimeString(I18n.language, { hour: "2-digit", minute: "2-digit", hour12: false })}</time></div>${content}<div class="message-actions"><span class="status ${m.status}">${statusLabel[m.status] || esc(m.status)}</span>${actions.join("")}</div>${m.error ? `<div class="message-error">${esc(t(m.error))}</div>` : ""}</article>`;
}
function renderMessages(keepPosition = false) {
  const pane = $("messages"),
    oldHeight = pane.scrollHeight,
    oldTop = pane.scrollTop,
    atBottom =
      focusLatestPeer === active || oldHeight - pane.clientHeight - oldTop < 90;
  const list = [...items.values()].sort(
    (a, b) => a.created - b.created || a.id.localeCompare(b.id),
  );
  if (!list.length) {
    $("message-list").innerHTML =
      `<div class="empty-chat">${icon("plane")}<p><span data-i18n="连接之后，每一次传递都留在这里。">连接之后，每一次传递都留在这里。</span></p><small><span data-i18n="发送一段文字，或拖入你的第一个文件。">发送一段文字，或拖入你的第一个文件。</span></small></div>`;
  } else {
    let date = "";
    $("message-list").innerHTML = list
      .map((m) => {
        const label = dateLabel(m.created);
        let prefix = "";
        if (label !== date) {
          prefix = `<div class="date-divider">${label}</div>`;
          date = label;
        }
        return prefix + messageHTML(m);
      })
      .join("");
  }
  $("load-more").classList.toggle("hidden", !hasMore);
  if (focusLatestPeer === active) pane.scrollTop = pane.scrollHeight;
  else if (keepPosition)
    pane.scrollTop = oldTop + (pane.scrollHeight - oldHeight);
  else if (atBottom || oldHeight <= pane.clientHeight + 20)
    pane.scrollTop = pane.scrollHeight;
  updateProgress();
  updateBackLatest();
  I18n.translate($("message-list"));
  $("message-list")
    .querySelectorAll(".image-preview")
    .forEach((img) => {
      img.onload = () => {
        if (atBottom) pane.scrollTop = pane.scrollHeight;
      };
      img.onerror = () => {
        img.style.display = "none";
      };
    });
}
function updateBackLatest() {
  const pane = $("messages"), button = $("back-latest");
  if (!pane || !button) return;
  const away = pane.scrollHeight - pane.clientHeight - pane.scrollTop > 110;
  button.classList.toggle("hidden", !away);
}
$("messages").addEventListener("scroll", updateBackLatest, { passive: true });
$("back-latest").onclick = () => {
  const pane = $("messages");
  pane.scrollTo({ top: pane.scrollHeight, behavior: "smooth" });
};
function updateProgress() {
  if (!state) return;
  for (const m of items.values()) {
    if (!["queued", "sending", "receiving"].includes(m.status)) continue;
    const p = state.transfers[m.id] || { done: 0, speed: 0 };
    const percent = m.size
      ? Math.min(100, Math.round((p.done / m.size) * 100))
      : 0;
    const bar = document.querySelector(`[data-progress="${m.id}"]`),
      detail = document.querySelector(`[data-detail="${m.id}"]`);
    if (bar) bar.style.width = percent + "%";
    if (detail)
      detail.innerHTML = `<span>${m.status === "queued" ? t("正在准备文件快照…") : byte(p.done) + " / " + byte(m.size) + (p.speed ? " · " + byte(p.speed) + "/s" : "")}</span><span>${percent}%</span>`;
  }
}
async function fetchMessages(before = "") {
  if (!active) return;
  const peer = active,
    generation = fetchGeneration;
  const anchor = before
    ? ""
    : [...items.values()].sort(
        (a, b) => b.created - a.created || b.id.localeCompare(a.id),
      )[0]?.id;
  let result = await api(
    "messages?peer=" +
      encodeURIComponent(peer) +
      (before ? "&before=" + encodeURIComponent(before) : ""),
  );
  const firstPageLength = result.length;
  if (!before && anchor) {
    let page = result;
    while (page.length === 80 && !page.some((m) => m.id === anchor)) {
      page = await api(
        "messages?peer=" +
          encodeURIComponent(peer) +
          "&before=" +
          encodeURIComponent(page[page.length - 1].id),
      );
      if (peer !== active || generation !== fetchGeneration) return;
      result.push(...page);
    }
  }
  if (peer !== active || generation !== fetchGeneration) return;
  if (before || items.size === 0) hasMore = firstPageLength === 80;
  for (const m of result) items.set(m.id, m);
  if (!before) {
    const seen = new Set(result.map((m) => m.id));
    const stale = [...items.values()].filter(
      (m) =>
        !seen.has(m.id) &&
        ["queued", "sending", "receiving"].includes(m.status),
    );
    const updates = await Promise.all(stale.map((m) => api("message/" + m.id)));
    if (peer !== active || generation !== fetchGeneration) return;
    for (const m of updates) items.set(m.id, m);
  }
  const signature = JSON.stringify(
    [...items.values()].sort(
      (a, b) => a.created - b.created || a.id.localeCompare(b.id),
    ),
  );
  if (signature !== messageSignature) {
    messageSignature = signature;
    renderMessages(!!before);
  }
}
async function selectPeer(id) {
  if (id === active) return;
  drafts.set(active, $("text-input").value);
  await api("active", { id });
  active = id;
  items = new Map();
  messageSignature = null;
  hasMore = false;
  fetchGeneration++;
  $("text-input").value = drafts.get(id) || "";
  $("messages").scrollTop = 0;
  await refresh(true);
}
async function refresh(force = false) {
  if (loading) {
    if (force) pendingRefresh = true;
    return;
  }
  loading = true;
  try {
    const next = await api("state");
    const languageChanged = await I18n.load(next.preferences.language, next.systemLanguage);
    fetchFailures = 0;
    const changed =
      force || languageChanged || next.revision !== revision || next.active !== active;
    state = next;
    const statusKeys = { queued: "准备发送", sending: "发送中", receiving: "接收中", sent: "已发送", received: "已接收", failed: "传输失败", cancelled: "已取消" };
    for (const [key, label] of Object.entries(statusKeys)) statusLabel[key] = t(label);
    if (languageChanged) messageSignature = null;
    $("self-name").textContent = state.name;
    $("self-address").textContent = t("本机 · 名称可修改");
    $("discover-hint").textContent = state.discoveryError || (state.discoveryEnabled ? t("正在发现局域网设备 · 已配对自动重连") : t("自动发现已关闭"));
    $("discover-hint").classList.toggle("error", !!state.discoveryError);
    if (state.active !== active) {
      drafts.set(active, $("text-input").value);
      active = state.active;
      items = new Map();
      messageSignature = null;
      fetchGeneration++;
      $("text-input").value = drafts.get(active) || "";
    }
    if (changed) {
      renderPeers();
      renderHeading();
      renderPending();
      const checkbox = $("auto-open-received");
      if (checkbox && !checkbox.disabled)
        checkbox.checked = state.preferences.autoOpenReceived;
      const promptCheckbox = $("clipboard-prompt");
      const assistantCheckbox = $("show-assistant");
      if (assistantCheckbox && !assistantCheckbox.disabled)
        assistantCheckbox.checked = state.preferences.showAssistant;
      if (promptCheckbox && !promptCheckbox.disabled)
        promptCheckbox.checked = state.preferences.clipboardPrompt;
      const shortcutStatus = $("shortcut-status");
      if (shortcutStatus)
        shortcutStatus.textContent = t(state.shortcutError || "");
      const shortcutInput = $("clipboard-shortcut");
      if (shortcutInput && document.activeElement !== shortcutInput)
        shortcutInput.value = shortcutLabel(
          state.preferences.clipboardShortcut,
        );
    }
    if (changed && active) await fetchMessages();
    if (focusLatestPeer && focusLatestPeer === active) {
      $("messages").scrollTop = $("messages").scrollHeight;
      focusLatestPeer = "";
    }
    revision = next.revision;
    I18n.translate();
    updateProgress();
  } catch (e) {
    fetchFailures++;
    if (!state || fetchFailures === 3)
      toast(t("连接本机服务失败：") + e.message, true);
  } finally {
    loading = false;
    if (pendingRefresh) {
      pendingRefresh = false;
      Promise.resolve().then(() => refresh(true));
    }
  }
}
async function sendText() {
  if (!ready() || sendBusy) return;
  const input = $("text-input"),
    text = input.value;
  if (!text.trim()) return;
  sendBusy = true;
  renderHeading();
  try {
    await api("text", { peer: active, text });
    input.value = "";
    drafts.set(active, "");
    await refresh(true);
    $("messages").scrollTop = $("messages").scrollHeight;
  } catch (e) {
    toast(e.message, true);
  } finally {
    sendBusy = false;
    renderHeading();
    input.focus();
  }
}
async function uploadFiles(files) {
  if (!ready()) {
    toast(t("请先配对并选择一台在线设备"), true);
    return;
  }
  if (files.length > 200) {
    toast(t("一次最多发送 200 个文件"), true);
    return;
  }
  const peer = active;
  let count = 0;
  for (const file of files) {
    try {
      const params = new URLSearchParams({
        peer,
        name: file.name || t("图片.png"),
      });
      const res = await fetch("/api/upload?" + params, {
        method: "POST",
        body: file,
      });
      const value = await res.json();
      if (!res.ok) throw new Error(value.error);
      count++;
      await refresh(true);
    } catch (e) {
      toast(t("发送失败：") + e.message, true);
      return;
    }
  }
  if (count) toast(t("{0} 个文件已加入传送队列", [count]));
}
function chooseFiles() {
  if (!ready()) {
    toast(t("请选择一台已连接的设备"), true);
    return;
  }
  if (!native("choose")) $("file-input").click();
}
function disconnectModal() {
  const p = peerNow();
  if (!p) return;
  openModal(
    `<div class="modal-icon">${icon("power")}</div><h2 id="modal-title"><span data-i18n="断开">断开</span> ${esc(p.name)}？</h2><p><span data-i18n="将取消配对并停止正在进行的传输。">将取消配对并停止正在进行的传输。</span><br><span data-i18n="会话历史与本地文件会保留，重连需要再次确认。">会话历史与本地文件会保留，重连需要再次确认。</span></p><div class="modal-buttons"><button id="disconnect-cancel" class="secondary-button"><span data-i18n="保留连接">保留连接</span></button><button id="disconnect-confirm" class="primary-button"><span data-i18n="断开并取消配对">断开并取消配对</span></button></div>`,
    "disconnect",
  );
  $("disconnect-cancel").onclick = closeModal;
  $("disconnect-confirm").onclick = async () => {
    const b = $("disconnect-confirm");
    b.disabled = true;
    try {
      await api("disconnect", { id: p.id });
      closeModal();
      toast(t("已断开连接，历史记录已保留"));
      await refresh(true);
    } catch (e) {
      toast(e.message, true);
      b.disabled = false;
    }
  };
}
$("peers").onclick = async (e) => {
  const b = e.target.closest("[data-peer]");
  if (!b) return;
  try {
    await selectPeer(b.dataset.peer);
    const p = peerNow();
    if (p && !p.trusted && p.online) {
      const pending = state.pending.find((v) => v.peer.id === p.id);
      if (pending)
        pending.incoming ? showIncoming(pending) : showOutgoing(pending);
      else await beginPair(p.id);
    }
  } catch (err) {
    toast(err.message, true);
  }
};
$("message-list").onclick = async (e) => {
  const b = e.target.closest("[data-action]");
  if (!b) return;
  const m = items.get(b.dataset.id);
  if (!m) return;
  const action = b.dataset.action;
  try {
    if (action === "copy") {
      if (!native("copy", { text: m.text }))
        await navigator.clipboard.writeText(m.text);
      toast(t("文字已复制"));
    } else if (["cancel", "retry"].includes(action)) {
      await api(action, { id: m.id });
      await refresh(true);
    } else if (action === "save") {
      if (!native("save", { id: m.id, name: m.name })) {
        const a = document.createElement("a");
        a.href = "/api/file/" + m.id;
        a.download = m.name;
        a.click();
      }
    } else if (!native(action, { id: m.id })) {
      window.open("/api/file/" + m.id, "_blank");
    }
  } catch (err) {
    toast(err.message, true);
  }
};
$("load-more").onclick = async () => {
  const sorted = [...items.values()].sort(
    (a, b) => a.created - b.created || a.id.localeCompare(b.id),
  );
  if (!sorted.length) return;
  try {
    await fetchMessages(sorted[0].id);
  } catch (e) {
    toast(e.message, true);
  }
};
$("discover-open").onclick = discoverDevices;
$("welcome-connect").onclick = discoverDevices;
$("modal-close").onclick = closeModal;
$("modal").onclick = (e) => {
  if (e.target === $("modal")) closeModal();
};
$("send-button").onclick = sendText;
$("choose-files").onclick = chooseFiles;
$("choose-images").onclick = () => $("image-input").click();
$("data-button").onclick = () => {
  if (!native("data")) toast(t("本地数据目录：") + state.root);
};
$("disconnect-button").onclick = disconnectModal;
for (const id of ["file-input", "image-input"])
  $(id).onchange = (e) => {
    uploadFiles([...e.target.files]);
    e.target.value = "";
  };
$("text-input").onkeydown = (e) => {
  if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
    e.preventDefault();
    sendText();
  }
};
$("text-input").onpaste = (e) => {
  const files = [...e.clipboardData.files];
  if (files.length) {
    e.preventDefault();
    const renamed = files.map((file) =>
      file.name === "image.png"
        ? new File(
            [file],
            t("粘贴图片-{0}.png", [new Date().toISOString().replace(/[:.]/g, "-")]),
            { type: file.type },
          )
        : file,
    );
    uploadFiles(renamed);
  }
};
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    closeModal();
    $("drop-overlay").classList.add("hidden");
    dragDepth = 0;
  }
});
document.addEventListener("dragenter", (e) => {
  if (![...e.dataTransfer.types].includes("Files")) return;
  e.preventDefault();
  dragDepth++;
  $("drop-target").textContent = ready()
    ? t("发送至 ") + peerNow().name
    : t("请先连接并选择目标设备");
  $("drop-overlay").classList.remove("hidden");
});
document.addEventListener("dragover", (e) => {
  e.preventDefault();
  if (e.dataTransfer) e.dataTransfer.dropEffect = ready() ? "copy" : "none";
});
document.addEventListener("dragleave", (e) => {
  if (--dragDepth <= 0) {
    dragDepth = 0;
    $("drop-overlay").classList.add("hidden");
  }
});
document.addEventListener("drop", (e) => {
  e.preventDefault();
  dragDepth = 0;
  $("drop-overlay").classList.add("hidden");
  const dropped = [...(e.dataTransfer.items || [])];
  if (dropped.some((item) => item.webkitGetAsEntry?.()?.isDirectory)) {
    toast(t("文件夹请先压缩后再发送"), true);
    return;
  }
  uploadFiles([...e.dataTransfer.files]);
});
window.localflyRefresh = () => refresh(true);
window.localflyShowPreferences = openPreferences;
window.localflyFocusLatest = (peer) => {
  focusLatestPeer = peer;
  refresh(true);
};
$("preferences-button").onclick = openPreferences;
window.addEventListener("focus", () => refresh(true));
document.addEventListener("visibilitychange", () => {
  if (!document.hidden) refresh(true);
});
refresh(true);
timer = setInterval(refresh, 1000);
