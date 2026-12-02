// Content script on localhost pages (any port: porthole's UI port is set in the popup):
// bridges window.postMessage <-> extension. The background checks the page origin
// against that port and answers anything else with error "other-port" only;
// pages other than porthole on that port are not contacted unless they ask.
// Self-contained (content scripts cannot be ES modules); keep the validation in sync
// with validateBridgeMessage in lib.mjs (the tested copy).
(() => {
  const SLUG_RE = /^[a-z0-9][a-z0-9-]{0,30}$/;

  function validate(data) {
    if (!data || typeof data !== "object" || data.source !== "porthole-page") return null;
    if (data.type === "hello") return { kind: "bridge-hello" };
    if (data.type !== "set") return null;
    const { profile, label } = data;
    if (typeof profile !== "string" || profile.length > 32) return null;
    if (profile !== "" && profile !== "@sites" && !SLUG_RE.test(profile)) return null; // "@sites" = By Sites (lib.mjs BY_SITES)
    const out = { kind: "bridge-set", profile };
    if (label !== undefined) {
      if (typeof label !== "string" || label.length > 40) return null;
      const l = label.trim();
      if (l) out.label = l;
    }
    return out;
  }

  // Last state the extension reported, so a failure doesn't look like "direct, no label".
  let last = null;

  function post(state) {
    if (!state.error) last = { label: state.label, profile: state.profile };
    window.postMessage({ source: "porthole-ext", type: "state", installed: true, ...state }, location.origin);
  }

  function unavailable() {
    post({ ...(last || { label: "", profile: "" }), error: "extension-unavailable" });
  }

  // Whether this page has talked to the extension (asked, or was announced to).
  let engaged = false;

  function relay(msg) {
    engaged = true;
    try {
      chrome.runtime.sendMessage(msg, (res) => {
        if (chrome.runtime.lastError || !res) {
          unavailable();
          return;
        }
        post(res);
      });
    } catch {
      unavailable();
    }
  }

  window.addEventListener("message", (event) => {
    if (event.source !== window) return;
    const msg = validate(event.data);
    if (msg) relay(msg);
  });

  // The porthole UI on the port set in the popup is told the state on load;
  // other localhost pages hear nothing unless they ask (a porthole UI on
  // another port does, and then learns the port the extension is set to).
  // Keep in sync with parseUiPort / isPortholeOrigin in lib.mjs.
  const DEFAULT_UI_PORT = 2080;
  const uiPort = (v) => (Number.isInteger(v) && v >= 1 && v <= 65535 ? v : DEFAULT_UI_PORT);
  function isPorthole(port) {
    const p = port === 80 ? "" : `:${port}`;
    return location.origin === `http://127.0.0.1${p}` || location.origin === `http://localhost${p}`;
  }

  chrome.storage.local.get("uiPort", (r) => {
    if (isPorthole(uiPort(r && r.uiPort))) relay({ kind: "bridge-hello" });
  });

  // A port change in the popup: the page it now points at (or the one it
  // used to talk to) gets the new state without a reload.
  chrome.storage.onChanged.addListener((changes, area) => {
    if (area !== "local" || !changes.uiPort) return;
    if (engaged || isPorthole(uiPort(changes.uiPort.newValue))) relay({ kind: "bridge-hello" });
  });
})();
