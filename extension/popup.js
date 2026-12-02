import {
  applyChoice, applyReconcile, fetchProfiles, sendSignal, getUiPort, parseUiPort, unreachableText, DEFAULT_UI_PORT,
  latestGuard, restoreProxy, fetchPacRev, BY_SITES,
} from "./lib.mjs";

const labelEl = document.getElementById("label");
const portEl = document.getElementById("uiport");
const choicesEl = document.getElementById("choices");
const statusEl = document.getElementById("status");

function show(text, cls = "") {
  statusEl.textContent = text;
  statusEl.className = cls;
}

function addChoice(value, text, checked) {
  const l = document.createElement("label");
  const r = document.createElement("input");
  r.type = "radio";
  r.name = "choice";
  r.value = value;
  r.checked = checked;
  r.addEventListener("change", () => choose(value));
  l.append(r, document.createTextNode(text));
  choicesEl.append(l);
}

async function choose(value) {
  const label = labelEl.value.trim();
  if (!label) {
    show("Enter a name for this Chrome profile first", "err");
    render(current.profiles, current.sel);
    return;
  }
  try {
    const port = current.uiPort;
    const rev = value === BY_SITES ? await fetchPacRev(port).catch(() => "") : "";
    const r = await applyChoice(chrome, current.sel, { profile: value, label }, current.profiles,
      (l, p) => sendSignal(port, l, p), port, rev);
    if (r.error) {
      show(r.error === "no-ports" ? `tunnel ${value} has no ports` : `Error: ${r.error}`, "err");
      return;
    }
    current.sel = { label: r.label, profile: r.profile, port: r.port };
    show(statusText(r));
  } catch (err) {
    show(`Error: ${err.message}`, "err");
  }
}

const current = { profiles: [], sel: {}, uiPort: DEFAULT_UI_PORT };

function statusText(sel) {
  if (sel.profile === BY_SITES) return `By Sites (porthole's PAC on 127.0.0.1:${current.uiPort})`;
  return sel.profile ? `Using ${sel.profile} (127.0.0.1:${sel.port})` : "Direct (ignores any system proxy)";
}

// Direct and By Sites first, then the tunnels.
function addFixedChoices(sel) {
  addChoice("", "Direct", !sel.profile);
  addChoice(BY_SITES, "By Sites", sel.profile === BY_SITES);
}

function render(profiles, sel) {
  choicesEl.replaceChildren();
  addFixedChoices(sel);
  for (const p of profiles) addChoice(p.name, p.name, sel.profile === p.name);
}

// A port change reloads while an earlier load may still be waiting on the old
// port; only the newest load may touch the popup.
const loads = latestGuard();

async function main() {
  const n = loads.next();
  const sel = await chrome.storage.local.get(["label", "profile", "port", "pacRev"]);
  const uiPort = await getUiPort(chrome);
  if (!loads.isLatest(n)) return;
  current.sel = sel;
  current.uiPort = uiPort;
  current.profiles = [];
  labelEl.value = sel.label || "";
  portEl.value = String(uiPort);
  show("");
  let profiles;
  try {
    profiles = await fetchProfiles(uiPort);
  } catch {
    if (!loads.isLatest(n)) return;
    // Keep the current proxy; show last-known selection.
    choicesEl.replaceChildren();
    addFixedChoices(sel);
    if (sel.profile && sel.profile !== BY_SITES) addChoice(sel.profile, sel.profile, true);
    show(unreachableText(uiPort), "err");
    return;
  }
  if (!loads.isLatest(n)) return;
  current.profiles = profiles;
  render(profiles, sel);
  let r;
  try {
    r = await applyReconcile(sel, profiles, chrome);
  } catch (err) {
    show(`Error: ${err.message}`, "err");
    return;
  }
  if (r.action === "update") current.sel = { ...sel, port: r.port };
  if (r.warning) show(`${r.warning}; proxy kept on 127.0.0.1:${sel.port}`, "warn");
  else if (sel.profile) show(statusText(current.sel));
}

// Persist label edits and tell portholed right away.
async function saveLabel() {
  const label = labelEl.value.trim();
  if (!label || label === current.sel.label) return;
  current.sel = { ...current.sel, label };
  await chrome.storage.local.set({ label });
  sendSignal(current.uiPort, label, current.sel.profile).catch(() => {});
}
labelEl.addEventListener("change", saveLabel);
labelEl.addEventListener("blur", saveLabel);

// The port porthole's UI listens on (PORTHOLE_UI_PORT). Saving it reloads the
// tunnel list from there and reconciles with it: a tunnel of the same name
// there moves the proxy to its port, a missing one flags the badge.
async function savePort() {
  const raw = portEl.value.trim();
  const port = raw === "" ? DEFAULT_UI_PORT : parseUiPort(raw);
  if (port === null) {
    show("The port must be a number from 1 to 65535", "err");
    return;
  }
  if (port === current.uiPort) {
    portEl.value = String(port);
    return;
  }
  if (port === DEFAULT_UI_PORT) await chrome.storage.local.remove("uiPort");
  else await chrome.storage.local.set({ uiPort: port });
  await main();
  // By Sites reads the PAC from the UI port: follow the move.
  await restoreProxy(current.sel, chrome, port, await fetchPacRev(port).catch(() => undefined));
  // Register this Chrome profile with the porthole on the new port right away.
  if (current.sel.label) sendSignal(port, current.sel.label, current.sel.profile).catch(() => {});
}
portEl.addEventListener("change", savePort); // fires on Enter and on blur

main();
