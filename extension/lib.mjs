// Pure helpers shared by popup.js and background.js. No chrome.* at import time.
// The porthole UI/API port. 2080 unless the user changed PORTHOLE_UI_PORT and
// set the same port in the popup (stored as uiPort).
export const DEFAULT_UI_PORT = 2080;

// An integer TCP port from user input or storage, or null.
export function parseUiPort(v) {
  const s = typeof v === "number" ? String(v) : typeof v === "string" ? v.trim() : "";
  if (!/^[0-9]{1,5}$/.test(s)) return null;
  const n = Number(s);
  return n >= 1 && n <= 65535 ? n : null;
}

export async function getUiPort(c) {
  const { uiPort } = await c.storage.local.get("uiPort");
  return parseUiPort(uiPort) ?? DEFAULT_UI_PORT;
}

export const apiBase = (port) => `http://127.0.0.1:${port}`;

export const unreachableText = (port) => `porthole is not running at 127.0.0.1:${port}`;

// Whether a page origin is the porthole UI on this port (the API accepts both
// hosts). An origin leaves out the scheme's default port, so port 80 has none.
export function isPortholeOrigin(origin, port) {
  const p = port === 80 ? "" : `:${port}`;
  return origin === `http://127.0.0.1${p}` || origin === `http://localhost${p}`;
}

// The origin of a runtime message's sender page (set by the browser, not the page).
export function senderOrigin(sender) {
  if (sender.origin) return sender.origin;
  try {
    return new URL(sender.url).origin;
  } catch {
    return undefined;
  }
}

// Calls that started earlier than the newest one are stale: next() starts a
// call, isLatest(n) tells whether its result may still be used.
export function latestGuard() {
  let n = 0;
  return { next: () => ++n, isLatest: (k) => k === n };
}

export function proxyValue(port) {
  return {
    mode: "fixed_servers",
    rules: {
      singleProxy: { scheme: "socks5", host: "127.0.0.1", port },
      bypassList: ["localhost", "127.0.0.1", "<local>"],
    },
  };
}

// The binding profile for "By Sites": the Chrome profile follows porthole's PAC
// (the Sites tab). Not a valid tunnel name, so it never collides with one.
export const BY_SITES = "@sites";

// The chrome.proxy value for a decided choice: true direct (ignoring any system
// proxy or PAC), the PAC served on the UI port, or the tunnel's port.
// rev: the PAC's revision (/api/sites pac_rev). Chrome caches the PAC; a new
// URL (?r=) after a rule change makes it fetch the file again.
export function chromeProxyValue(d, uiPort, rev = "") {
  if (d.profile === null) return { mode: "direct" };
  if (d.profile === BY_SITES) {
    const url = `${apiBase(uiPort)}/proxy.pac${rev ? `?r=${rev}` : ""}`;
    return { mode: "pac_script", pacScript: { url, mandatory: false } };
  }
  return proxyValue(d.port);
}

export function badgeText(profile) {
  if (profile === BY_SITES) return "SIT";
  return profile ? profile.slice(0, 3).toUpperCase() : "";
}

export function firstPort(profile) {
  const p = profile && profile.ports && profile.ports[0];
  return Number.isInteger(p) ? p : null;
}

// Compare the stored selection with the API's profile list.
// -> {action:"none"|"update", port?, warning?}
export function reconcile(sel, profiles) {
  if (!sel || !sel.profile || sel.profile === BY_SITES) return { action: "none" };
  const p = profiles.find((x) => x.name === sel.profile);
  if (!p) return { action: "none", warning: `tunnel ${sel.profile} no longer exists` };
  const port = firstPort(p);
  if (port !== null && port !== sel.port) return { action: "update", port };
  return { action: "none" };
}

// Apply the reconcile verdict through the injected chrome API: follow a port
// change; if the selected profile vanished keep the proxy but flag the badge.
export async function applyReconcile(sel, profiles, c) {
  const r = reconcile(sel, profiles);
  if (r.action === "update") {
    await c.proxy.settings.set({ value: proxyValue(r.port), scope: "regular" });
    await c.storage.local.set({ port: r.port });
  }
  await c.action.setBadgeBackgroundColor({ color: r.warning ? "#b00020" : "#333333" });
  await c.action.setBadgeText({ text: r.warning ? "!" : badgeText(sel && sel.profile) });
  return r;
}

// Re-apply a stored Direct or By Sites choice without asking porthole: on
// start-up and reload (extensions from before Direct was "direct" left the
// setting cleared) and after a UI port change (the PAC URL moves). A stored
// tunnel, or nothing chosen yet, is left alone. -> true when it applied.
export async function restoreProxy(sel, c, uiPort, rev) {
  // only a label saved (the popup stores it on its own): no route was ever
  // picked, so Chrome keeps its own setting (system proxy, other extensions)
  if (!sel || !sel.label || sel.profile === undefined) return false;
  if (sel.profile && sel.profile !== BY_SITES) return false;
  const d = { profile: sel.profile === BY_SITES ? BY_SITES : null, port: null };
  const r = rev === undefined ? sel.pacRev || "" : rev;
  await c.proxy.settings.set({ value: chromeProxyValue(d, uiPort, r), scope: "regular" });
  if (d.profile === BY_SITES && r !== (sel.pacRev || "")) await c.storage.local.set({ pacRev: r });
  return true;
}

// The PAC's current revision (hex), "" if porthole doesn't report one.
export async function fetchPacRev(port, fetchFn = fetch) {
  const r = await fetchFn(`${apiBase(port)}/api/sites`);
  if (!r.ok) throw new Error(`HTTP ${r.status}`);
  const v = await r.json();
  return typeof v.pac_rev === "string" && /^[0-9a-f]{1,64}$/.test(v.pac_rev) ? v.pac_rev : "";
}

export async function fetchProfiles(port, fetchFn = fetch) {
  const r = await fetchFn(`${apiBase(port)}/api/profiles`);
  if (!r.ok) throw new Error(`HTTP ${r.status}`);
  return r.json();
}

export async function sendSignal(port, label, profile, fetchFn = fetch) {
  const r = await fetchFn(`${apiBase(port)}/api/browsers`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ label, profile: profile || "" }),
  });
  if (!r.ok) throw new Error(`HTTP ${r.status}`);
}

// ---- Page bridge (content script <-> background) and the shared apply path ----

export const SLUG_RE = /^[a-z0-9][a-z0-9-]{0,30}$/;

// Validate a window message from the porthole page.
// -> {type:"hello"} | {type:"set", profile, label?} | null (ignore).
export function validateBridgeMessage(data) {
  if (!data || typeof data !== "object" || data.source !== "porthole-page") return null;
  if (data.type === "hello") return { type: "hello" };
  if (data.type !== "set") return null;
  const { profile, label } = data;
  if (typeof profile !== "string" || profile.length > 32) return null;
  if (profile !== "" && profile !== BY_SITES && !SLUG_RE.test(profile)) return null;
  const out = { type: "set", profile };
  if (label !== undefined) {
    if (typeof label !== "string" || label.length > 40) return null;
    const l = label.trim();
    if (l) out.label = l;
  }
  return out;
}

// Pure decision for choosing a profile.
// stored: {label}; req: {profile:string|"" , label?}; profiles: API list.
// -> {error} | {label, profile:string|null, port:number|null}
export function decideApply(stored, req, profiles) {
  const label = (req.label && req.label.trim()) || (stored && stored.label) || "";
  if (!label) return { error: "label-required" };
  if (!req.profile) return { label, profile: null, port: null };
  if (req.profile === BY_SITES) return { label, profile: BY_SITES, port: null };
  const p = profiles.find((x) => x.name === req.profile);
  if (!p) return { error: "unknown-profile" };
  const port = firstPort(p);
  if (port === null) return { error: "no-ports" };
  return { label, profile: req.profile, port };
}

// The one apply path used by the popup and the page bridge: decide, then set
// the proxy, badge, storage and send the heartbeat signal. Direct is set as
// mode "direct", never cleared: a cleared setting falls back to the system
// proxy, which with porthole's PAC in macOS would quietly mean "By Sites".
// uiPort: where the PAC is served (By Sites).
// -> {label, profile, port} on success, {error} on a refused choice.
export async function applyChoice(c, stored, req, profiles, signal = sendSignal, uiPort = DEFAULT_UI_PORT, pacRev = "") {
  const d = decideApply(stored, req, profiles);
  if (d.error) return d;
  await c.proxy.settings.set({ value: chromeProxyValue(d, uiPort, pacRev), scope: "regular" });
  await c.action.setBadgeBackgroundColor({ color: "#333333" });
  await c.action.setBadgeText({ text: badgeText(d.profile) });
  const saved = { label: d.label, profile: d.profile, port: d.port };
  if (d.profile === BY_SITES) saved.pacRev = pacRev;
  await c.storage.local.set(saved);
  Promise.resolve(signal(d.label, d.profile)).catch(() => {});
  return d;
}

// Handle a bridge runtime message. deps: {chrome, origin, port, fetchProfiles, signal}:
// origin is the sending page's, port the UI port the extension is set to.
// The content script runs on every localhost port, so a page that is not the
// porthole UI on that port gets only {error:"other-port", port} — no state, no
// changes. -> {label, profile, error?, port?}
export async function handleBridge(msg, deps) {
  const c = deps.chrome;
  if (!isPortholeOrigin(deps.origin, deps.port)) return { label: "", profile: "", error: "other-port", port: deps.port };
  const stored = await c.storage.local.get(["label", "profile", "port"]);
  const state = { label: stored.label || "", profile: stored.profile || "" };
  if (msg.kind === "bridge-hello") return state;
  if (msg.kind !== "bridge-set") return { ...state, error: "bad-request" };
  let profiles;
  try {
    profiles = await deps.fetchProfiles();
  } catch {
    return { ...state, error: "api-unreachable" };
  }
  let rev = "";
  if (msg.profile === BY_SITES && deps.fetchPacRev) rev = await deps.fetchPacRev().catch(() => "");
  const r = await applyChoice(c, stored, { profile: msg.profile, label: msg.label }, profiles, deps.signal, deps.port, rev);
  if (r.error) return { ...state, error: r.error };
  return { label: r.label, profile: r.profile || "" };
}

// The whole answer to a page bridge message. deps: {chrome, fetchProfiles(port),
// signal(port, label, profile)}. The origin gate comes first, also for failures:
// a page that is not porthole on the configured port never sees the state.
export async function bridgeReply(msg, sender, deps) {
  const c = deps.chrome;
  let port;
  try {
    port = await getUiPort(c);
  } catch (err) {
    return { label: "", profile: "", error: String((err && err.message) || err) };
  }
  const origin = senderOrigin(sender);
  if (!isPortholeOrigin(origin, port)) return { label: "", profile: "", error: "other-port", port };
  try {
    return await handleBridge(msg, {
      chrome: c,
      origin,
      port,
      fetchProfiles: () => deps.fetchProfiles(port),
      fetchPacRev: deps.fetchPacRev ? () => deps.fetchPacRev(port) : undefined,
      signal: (label, profile) => deps.signal(port, label, profile),
    });
  } catch (err) {
    return bridgeErrorReply(c, err);
  }
}

// The reply for a bridge request that failed unexpectedly: the error plus the
// stored state, so the page doesn't mistake the failure for "direct, no label".
// -> {label, profile, error}
export async function bridgeErrorReply(c, err) {
  let st = {};
  try {
    st = (await c.storage.local.get(["label", "profile"])) || {};
  } catch {
    // storage unavailable too: send what we know (nothing)
  }
  return { label: st.label || "", profile: st.profile || "", error: String((err && err.message) || err) };
}
