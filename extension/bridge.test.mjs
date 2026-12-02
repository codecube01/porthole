import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";

const SRC = readFileSync(new URL("./bridge.js", import.meta.url), "utf8");

// Runs bridge.js as a content script on a page at `origin`, with uiPort stored.
function load(origin, uiPort) {
  const sent = [];
  const posted = [];
  const listeners = [];
  const storageListeners = [];
  const window = {
    addEventListener: (t, fn) => t === "message" && listeners.push(fn),
    postMessage: (data) => posted.push(JSON.parse(JSON.stringify(data))),
  };
  const chrome = {
    runtime: {
      sendMessage: (msg, cb) => { sent.push(JSON.parse(JSON.stringify(msg))); cb({ label: "", profile: "", error: "other-port", port: uiPort }); },
      lastError: undefined,
    },
    storage: {
      local: { get: (keys, cb) => cb(uiPort === undefined ? {} : { uiPort }) },
      onChanged: { addListener: (fn) => storageListeners.push(fn) },
    },
  };
  vm.runInNewContext(SRC, { window, chrome, location: new URL(origin), URL });
  const fromPage = (data) => listeners.forEach((fn) => fn({ source: window, data }));
  const changePort = (p) => storageListeners.forEach((fn) => fn({ uiPort: { newValue: p } }, "local"));
  return { sent, posted, fromPage, changePort };
}

test("bridge: the porthole page gets a hello on load", () => {
  const b = load("http://127.0.0.1:2180/", 2180);
  assert.deepEqual(b.sent, [{ kind: "bridge-hello" }]);
  const d = load("http://localhost:2080/apps", undefined); // default port
  assert.deepEqual(d.sent, [{ kind: "bridge-hello" }]);
});

test("bridge: other localhost pages are left alone until they ask", () => {
  const b = load("http://localhost:3000/", 2080);
  assert.deepEqual(b.sent, []);
  assert.deepEqual(b.posted, []);
  b.fromPage({ source: "porthole-page", type: "hello" }); // a porthole UI on another port asks
  assert.deepEqual(b.sent, [{ kind: "bridge-hello" }]);
  assert.equal(b.posted[0].error, "other-port");
  b.fromPage({ source: "something-else" });
  assert.equal(b.sent.length, 1);
});

test("bridge: a port change in the popup re-announces on the page it now matches", () => {
  const b = load("http://127.0.0.1:2180/", 2080);
  assert.deepEqual(b.sent, []);
  b.changePort(2180);
  assert.deepEqual(b.sent, [{ kind: "bridge-hello" }]);
  // and the page it no longer matches hears it is now set elsewhere
  b.changePort(2080);
  assert.equal(b.sent.length, 2);
});

test("bridge: passes a By Sites choice on to the extension", () => {
  const b = load("http://127.0.0.1:2080/", 2080);
  b.fromPage({ source: "porthole-page", type: "set", profile: "@sites" });
  assert.deepEqual(b.sent[b.sent.length - 1], { kind: "bridge-set", profile: "@sites" });
  b.fromPage({ source: "porthole-page", type: "set", profile: "@other" });
  assert.equal(b.sent[b.sent.length - 1].profile, "@sites");
});
