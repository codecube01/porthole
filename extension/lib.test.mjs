import test from "node:test";
import assert from "node:assert/strict";
import {
  DEFAULT_UI_PORT, parseUiPort, getUiPort, apiBase, unreachableText, isPortholeOrigin,
  proxyValue, badgeText, firstPort, reconcile, applyReconcile, fetchProfiles, sendSignal,
} from "./lib.mjs";

test("default UI port and API base", () => {
  assert.equal(DEFAULT_UI_PORT, 2080);
  assert.equal(apiBase(2080), "http://127.0.0.1:2080");
  assert.equal(apiBase(2180), "http://127.0.0.1:2180");
  assert.equal(unreachableText(2180), "porthole is not running at 127.0.0.1:2180");
});

test("parseUiPort accepts 1..65535 only", () => {
  assert.equal(parseUiPort("2180"), 2180);
  assert.equal(parseUiPort(" 2180 "), 2180);
  assert.equal(parseUiPort(2080), 2080);
  assert.equal(parseUiPort("65535"), 65535);
  for (const bad of ["", "0", "65536", "-1", "21.5", "2e3", "abc", "2080x", null, undefined, 1.5, {}]) {
    assert.equal(parseUiPort(bad), null, String(bad));
  }
});

test("getUiPort reads storage, falls back to the default", async () => {
  const store = (v) => ({ storage: { local: { get: async () => v } } });
  assert.equal(await getUiPort(store({ uiPort: 2180 })), 2180);
  assert.equal(await getUiPort(store({})), 2080);
  assert.equal(await getUiPort(store({ uiPort: "junk" })), 2080);
});

test("isPortholeOrigin: both hosts, exact port, http only", () => {
  assert.ok(isPortholeOrigin("http://127.0.0.1:2180", 2180));
  assert.ok(isPortholeOrigin("http://localhost:2180", 2180));
  assert.ok(!isPortholeOrigin("http://127.0.0.1:2080", 2180));
  assert.ok(!isPortholeOrigin("http://localhost:3000", 2180));
  assert.ok(!isPortholeOrigin("https://127.0.0.1:2180", 2180));
  assert.ok(!isPortholeOrigin("http://127.0.0.1:21800", 2180));
  assert.ok(!isPortholeOrigin(undefined, 2180));
});

test("proxyValue", () => {
  assert.deepEqual(proxyValue(1080), {
    mode: "fixed_servers",
    rules: {
      singleProxy: { scheme: "socks5", host: "127.0.0.1", port: 1080 },
      bypassList: ["localhost", "127.0.0.1", "<local>"],
    },
  });
});

test("badgeText", () => {
  assert.equal(badgeText("office"), "OFF");
  assert.equal(badgeText("client-b"), "CLI");
  assert.equal(badgeText(null), "");
  assert.equal(badgeText(""), "");
});

test("firstPort", () => {
  assert.equal(firstPort({ ports: [1180, 1181] }), 1180);
  assert.equal(firstPort({ ports: [] }), null);
  assert.equal(firstPort({}), null);
});

test("reconcile: direct selection needs nothing", () => {
  assert.deepEqual(reconcile({ label: "a", profile: null, port: null }, []), { action: "none" });
});

test("reconcile: same port keeps proxy", () => {
  const r = reconcile({ profile: "office", port: 1180 }, [{ name: "office", ports: [1180] }]);
  assert.deepEqual(r, { action: "none" });
});

test("reconcile: changed port updates proxy", () => {
  const r = reconcile({ profile: "office", port: 1180 }, [{ name: "office", ports: [1185] }]);
  assert.deepEqual(r, { action: "update", port: 1185 });
});

test("reconcile: missing profile warns, keeps proxy", () => {
  const r = reconcile({ profile: "gone", port: 1180 }, [{ name: "office", ports: [1180] }]);
  assert.deepEqual(r, { action: "none", warning: "tunnel gone no longer exists" });
});

test("reconcile: profile without ports keeps proxy", () => {
  const r = reconcile({ profile: "office", port: 1180 }, [{ name: "office", ports: [] }]);
  assert.deepEqual(r, { action: "none" });
  assert.deepEqual(reconcile({ profile: "office", port: 1180 }, [{ name: "office" }]), { action: "none" });
});

test("sendSignal posts JSON label and profile", async () => {
  const calls = [];
  const fetchFn = async (url, opts) => {
    calls.push({ url, opts });
    return { ok: true };
  };
  await sendSignal(2180, "work", "office", fetchFn);
  await sendSignal(2180, "home", null, fetchFn);
  assert.equal(calls[0].url, "http://127.0.0.1:2180/api/browsers");
  assert.equal(calls[0].opts.method, "POST");
  assert.equal(calls[0].opts.headers["Content-Type"], "application/json");
  assert.deepEqual(JSON.parse(calls[0].opts.body), { label: "work", profile: "office" });
  assert.deepEqual(JSON.parse(calls[1].opts.body), { label: "home", profile: "" });
  await assert.rejects(sendSignal(2080, "x", "office", async () => ({ ok: false, status: 400 })), /HTTP 400/);
});

test("fetchProfiles parses the list", async () => {
  let asked;
  const list = [{ name: "office", ports: [1080] }, { name: "b", ports: [1081] }];
  const got = await fetchProfiles(2180, async (url) => {
    asked = url;
    return { ok: true, json: async () => list };
  });
  assert.equal(asked, "http://127.0.0.1:2180/api/profiles");
  assert.deepEqual(got, list);
  await assert.rejects(fetchProfiles(2080, async () => ({ ok: false, status: 502 })), /HTTP 502/);
});

function fakeChrome() {
  const log = [];
  return {
    log,
    proxy: { settings: { set: async (v) => log.push(["proxy", v.value.rules.singleProxy.port]) } },
    storage: { local: { set: async (v) => log.push(["store", v]) } },
    action: {
      setBadgeBackgroundColor: async () => {},
      setBadgeText: async (v) => log.push(["badge", v.text]),
    },
  };
}

test("applyReconcile follows a port change", async () => {
  const c = fakeChrome();
  const r = await applyReconcile({ profile: "office", port: 1080 }, [{ name: "office", ports: [1085] }], c);
  assert.equal(r.port, 1085);
  assert.deepEqual(c.log, [["proxy", 1085], ["store", { port: 1085 }], ["badge", "OFF"]]);
});

test("applyReconcile keeps proxy and flags a vanished profile", async () => {
  const c = fakeChrome();
  const r = await applyReconcile({ profile: "gone", port: 1080 }, [{ name: "office", ports: [1080] }], c);
  assert.ok(r.warning);
  assert.deepEqual(c.log, [["badge", "!"]]);
});

import { validateBridgeMessage, decideApply, applyChoice, handleBridge, SLUG_RE } from "./lib.mjs";

test("validateBridgeMessage accepts well-formed page messages", () => {
  assert.deepEqual(validateBridgeMessage({ source: "porthole-page", type: "hello" }), { type: "hello" });
  assert.deepEqual(validateBridgeMessage({ source: "porthole-page", type: "set", profile: "office" }), { type: "set", profile: "office" });
  assert.deepEqual(validateBridgeMessage({ source: "porthole-page", type: "set", profile: "", label: " Work " }), { type: "set", profile: "", label: "Work" });
});

test("validateBridgeMessage rejects everything else", () => {
  const bad = [
    null, "x", 5, {}, { type: "hello" },
    { source: "other", type: "hello" },
    { source: "porthole-page", type: "state" },
    { source: "porthole-page", type: "set" },
    { source: "porthole-page", type: "set", profile: 5 },
    { source: "porthole-page", type: "set", profile: "Bad Name" },
    { source: "porthole-page", type: "set", profile: "a".repeat(33) },
    { source: "porthole-page", type: "set", profile: "office", label: 7 },
    { source: "porthole-page", type: "set", profile: "office", label: "x".repeat(41) },
  ];
  for (const b of bad) assert.equal(validateBridgeMessage(b), null, JSON.stringify(b));
});

const PROFILES = [{ name: "office", ports: [1080] }, { name: "empty", ports: [] }];

test("decideApply: label-required, unknown-profile, no-ports, direct, normal", () => {
  assert.deepEqual(decideApply({}, { profile: "office" }, PROFILES), { error: "label-required" });
  assert.deepEqual(decideApply({ label: "a" }, { profile: "nope" }, PROFILES), { error: "unknown-profile" });
  assert.deepEqual(decideApply({ label: "a" }, { profile: "empty" }, PROFILES), { error: "no-ports" });
  assert.deepEqual(decideApply({ label: "a" }, { profile: "" }, PROFILES), { label: "a", profile: null, port: null });
  assert.deepEqual(decideApply({ label: "a" }, { profile: "office", label: "b" }, PROFILES), { label: "b", profile: "office", port: 1080 });
});

function fakeChrome2(stored = {}) {
  const log = [];
  return {
    log,
    proxy: { settings: {
      set: async (v) => log.push(["set", v.value.rules ? v.value.rules.singleProxy.port : v.value]),
      clear: async () => log.push(["clear"]),
    } },
    storage: { local: { get: async () => stored, set: async (v) => log.push(["store", v]) } },
    action: { setBadgeBackgroundColor: async () => {}, setBadgeText: async (v) => log.push(["badge", v.text]) },
  };
}

test("applyChoice sets proxy, badge, storage and signals", async () => {
  const c = fakeChrome2();
  const sig = [];
  const r = await applyChoice(c, { label: "a" }, { profile: "office" }, PROFILES, async (...a) => sig.push(a));
  assert.deepEqual(r, { label: "a", profile: "office", port: 1080 });
  assert.deepEqual(c.log, [["set", 1080], ["badge", "OFF"], ["store", { label: "a", profile: "office", port: 1080 }]]);
  assert.deepEqual(sig, [["a", "office"]]);
});

test("applyChoice direct sets mode direct, never clears (a system PAC would apply); refusal changes nothing", async () => {
  const c = fakeChrome2();
  await applyChoice(c, { label: "a" }, { profile: "" }, PROFILES, async () => {});
  assert.deepEqual(c.log, [["set", { mode: "direct" }], ["badge", ""], ["store", { label: "a", profile: null, port: null }]]);
  const c2 = fakeChrome2();
  assert.deepEqual(await applyChoice(c2, {}, { profile: "office" }, PROFILES, async () => {}), { error: "label-required" });
  assert.deepEqual(c2.log, []);
});

test("handleBridge: hello, set, api-unreachable, errors", async () => {
  const deps = (c, fp) => ({ chrome: c, origin: "http://127.0.0.1:2080", port: 2080, fetchProfiles: fp, signal: async () => {} });
  const ok = async () => PROFILES;
  const down = async () => { throw new Error("x"); };
  const c1 = fakeChrome2({ label: "a", profile: "office" });
  assert.deepEqual(await handleBridge({ kind: "bridge-hello" }, deps(c1, ok)), { label: "a", profile: "office" });
  assert.deepEqual(await handleBridge({ kind: "bridge-set", profile: "" }, deps(c1, ok)), { label: "a", profile: "" });
  const c2 = fakeChrome2({ label: "a" });
  assert.deepEqual(await handleBridge({ kind: "bridge-set", profile: "office" }, deps(c2, down)), { label: "a", profile: "", error: "api-unreachable" });
  assert.deepEqual(c2.log, []);
  assert.equal((await handleBridge({ kind: "bridge-set", profile: "zz" }, deps(c2, ok))).error, "unknown-profile");
  const c3 = fakeChrome2({});
  assert.equal((await handleBridge({ kind: "bridge-set", profile: "office" }, deps(c3, ok))).error, "label-required");
  assert.equal((await handleBridge({ kind: "bridge-set", profile: "office", label: "L" }, deps(c3, ok))).profile, "office");
});

test("handleBridge: a page that is not porthole on the set port gets other-port and changes nothing", async () => {
  let fetched = false;
  const fp = async () => { fetched = true; return PROFILES; };
  for (const origin of ["http://127.0.0.1:2180", "http://localhost:3000", undefined]) {
    const c = fakeChrome2({ label: "a", profile: "office" });
    const deps = { chrome: c, origin, port: 2080, fetchProfiles: fp, signal: async () => {} };
    const other = { label: "", profile: "", error: "other-port", port: 2080 };
    assert.deepEqual(await handleBridge({ kind: "bridge-hello" }, deps), other);
    assert.deepEqual(await handleBridge({ kind: "bridge-set", profile: "" }, deps), other);
    assert.deepEqual(c.log, []);
  }
  assert.equal(fetched, false);
  const c = fakeChrome2({ label: "a", profile: "office" });
  const deps = { chrome: c, origin: "http://localhost:2180", port: 2180, fetchProfiles: fp, signal: async () => {} };
  assert.deepEqual(await handleBridge({ kind: "bridge-hello" }, deps), { label: "a", profile: "office" });
});

test("bridgeErrorReply: keeps the stored state next to the error", async () => {
  const { bridgeErrorReply } = await import("./lib.mjs");
  assert.deepEqual(await bridgeErrorReply(fakeChrome2({ label: "work", profile: "office" }), new Error("boom")),
    { label: "work", profile: "office", error: "boom" });
  assert.deepEqual(await bridgeErrorReply(fakeChrome2({}), "x"), { label: "", profile: "", error: "x" });
  const broken = { storage: { local: { get: async () => { throw new Error("no storage"); } } } };
  assert.deepEqual(await bridgeErrorReply(broken, new Error("boom")), { label: "", profile: "", error: "boom" });
});

test("senderOrigin: origin, else the URL's origin, else undefined", async () => {
  const { senderOrigin } = await import("./lib.mjs");
  assert.equal(senderOrigin({ origin: "http://127.0.0.1:2080", url: "http://x:1/" }), "http://127.0.0.1:2080");
  assert.equal(senderOrigin({ url: "http://localhost:2180/apps?x=1" }), "http://localhost:2180");
  assert.equal(senderOrigin({ url: "not a url" }), undefined);
  assert.equal(senderOrigin({}), undefined);
});

test("isPortholeOrigin: port 80 has no port in the origin", () => {
  assert.ok(isPortholeOrigin("http://127.0.0.1", 80));
  assert.ok(isPortholeOrigin("http://localhost", 80));
  assert.ok(!isPortholeOrigin("http://127.0.0.1", 2080));
});

test("bridgeReply: a failure never hands state to a page that is not porthole", async () => {
  const { bridgeReply } = await import("./lib.mjs");
  const boom = async () => { throw new Error("boom"); };
  const stored = { label: "work", profile: "office", uiPort: 2080 };
  const deps = (c) => ({ chrome: c, fetchProfiles: boom, signal: async () => {} });
  // storage read for the port fails: no state, whoever asked
  const broken = { storage: { local: { get: boom } } };
  assert.deepEqual(await bridgeReply({ kind: "bridge-hello" }, { origin: "http://127.0.0.1:2080" }, deps(broken)),
    { label: "", profile: "", error: "boom" });
  // a foreign page gets other-port, even for a request that would fail
  const c1 = fakeChrome2(stored);
  assert.deepEqual(await bridgeReply({ kind: "bridge-set", profile: "office" }, { origin: "http://localhost:3000" }, deps(c1)),
    { label: "", profile: "", error: "other-port", port: 2080 });
  // porthole itself: the request's own outcome, with the state
  const c2 = fakeChrome2(stored);
  assert.deepEqual(await bridgeReply({ kind: "bridge-set", profile: "office" }, { url: "http://127.0.0.1:2080/" }, deps(c2)),
    { label: "work", profile: "office", error: "api-unreachable" });
  // porthole itself and an unexpected throw: the error next to the stored state
  const c3 = fakeChrome2(stored);
  c3.proxy.settings.set = boom;
  const ok = { chrome: c3, fetchProfiles: async () => PROFILES, signal: async () => {} };
  assert.deepEqual(await bridgeReply({ kind: "bridge-set", profile: "office" }, { origin: "http://127.0.0.1:2080" }, ok),
    { label: "work", profile: "office", error: "boom" });
});

test("bridgeReply passes the configured port to fetch and signal", async () => {
  const { bridgeReply } = await import("./lib.mjs");
  const seen = [];
  const c = fakeChrome2({ label: "work", uiPort: 2180 });
  const deps = {
    chrome: c,
    fetchProfiles: async (port) => { seen.push(["fetch", port]); return PROFILES; },
    signal: async (port, label, profile) => { seen.push(["signal", port, label, profile]); },
  };
  const r = await bridgeReply({ kind: "bridge-set", profile: "office" }, { origin: "http://127.0.0.1:2180" }, deps);
  assert.equal(r.profile, "office");
  await new Promise((res) => setTimeout(res, 0));
  assert.deepEqual(seen, [["fetch", 2180], ["signal", 2180, "work", "office"]]);
});

test("latestGuard: only the newest call counts", async () => {
  const { latestGuard } = await import("./lib.mjs");
  const g = latestGuard();
  const a = g.next();
  const b = g.next();
  assert.equal(g.isLatest(a), false);
  assert.equal(g.isLatest(b), true);
});

import { BY_SITES, chromeProxyValue, restoreProxy } from "./lib.mjs";

test("BY_SITES is the server's sentinel and never a tunnel name", () => {
  assert.equal(BY_SITES, "@sites");
  assert.ok(!SLUG_RE.test(BY_SITES));
});

test("chromeProxyValue: direct, by sites (the PAC on the UI port), tunnel", () => {
  assert.deepEqual(chromeProxyValue({ profile: null, port: null }, 2080), { mode: "direct" });
  assert.deepEqual(chromeProxyValue({ profile: BY_SITES, port: null }, 2180), {
    mode: "pac_script", pacScript: { url: "http://127.0.0.1:2180/proxy.pac", mandatory: false },
  });
  assert.deepEqual(chromeProxyValue({ profile: "office", port: 1080 }, 2080), proxyValue(1080));
});

test("decideApply: by sites needs a label, no tunnel", () => {
  assert.deepEqual(decideApply({ label: "a" }, { profile: BY_SITES }, []), { label: "a", profile: BY_SITES, port: null });
  assert.deepEqual(decideApply({}, { profile: BY_SITES }, []), { error: "label-required" });
});

test("applyChoice by sites sets the PAC from the UI port and signals @sites", async () => {
  const c = fakeChrome2();
  const sig = [];
  const r = await applyChoice(c, { label: "a" }, { profile: BY_SITES }, PROFILES, async (...a) => sig.push(a), 2180);
  assert.deepEqual(r, { label: "a", profile: BY_SITES, port: null });
  assert.deepEqual(c.log, [
    ["set", { mode: "pac_script", pacScript: { url: "http://127.0.0.1:2180/proxy.pac", mandatory: false } }],
    ["badge", "SIT"],
    ["store", { label: "a", profile: BY_SITES, port: null, pacRev: "" }],
  ]);
  assert.deepEqual(sig, [["a", BY_SITES]]);
});

test("the bridge accepts By Sites and applies it with the configured port", async () => {
  assert.deepEqual(validateBridgeMessage({ source: "porthole-page", type: "set", profile: BY_SITES }), { type: "set", profile: BY_SITES });
  assert.equal(validateBridgeMessage({ source: "porthole-page", type: "set", profile: "@other" }), null);
  const c = fakeChrome2({ label: "a" });
  const deps = { chrome: c, origin: "http://127.0.0.1:2180", port: 2180, fetchProfiles: async () => PROFILES, signal: async () => {} };
  assert.deepEqual(await handleBridge({ kind: "bridge-set", profile: BY_SITES }, deps), { label: "a", profile: BY_SITES });
  assert.equal(c.log[0][1].pacScript.url, "http://127.0.0.1:2180/proxy.pac");
});

test("reconcile and badge for By Sites", () => {
  assert.deepEqual(reconcile({ profile: BY_SITES, port: null }, PROFILES), { action: "none" });
  assert.equal(badgeText(BY_SITES), "SIT");
});

test("sendSignal posts @sites as is", async () => {
  let body;
  await sendSignal(2080, "Work", BY_SITES, async (_u, init) => { body = JSON.parse(init.body); return { ok: true }; });
  assert.deepEqual(body, { label: "Work", profile: BY_SITES });
});

test("restoreProxy re-applies direct and By Sites (after a reload or a port change), leaves tunnels alone", async () => {
  const c1 = fakeChrome2();
  assert.equal(await restoreProxy({ label: "a", profile: BY_SITES }, c1, 2180), true);
  assert.equal(c1.log[0][1].pacScript.url, "http://127.0.0.1:2180/proxy.pac");
  const c2 = fakeChrome2();
  assert.equal(await restoreProxy({ label: "a", profile: "" }, c2, 2080), true);
  assert.deepEqual(c2.log[0], ["set", { mode: "direct" }]);
  const c3 = fakeChrome2();
  assert.equal(await restoreProxy({}, c3, 2080), false); // never chosen: leave Chrome's own setting
  assert.equal(await restoreProxy({ label: "a", profile: "office", port: 1080 }, c3, 2080), false);
  assert.deepEqual(c3.log, []);
});

test("restoreProxy leaves Chrome alone when only a label was saved (no route ever picked)", async () => {
  const c = fakeChrome2();
  assert.equal(await restoreProxy({ label: "a" }, c, 2080), false);
  assert.deepEqual(c.log, []);
  const c2 = fakeChrome2();
  assert.equal(await restoreProxy({ label: "a", profile: null }, c2, 2080), true); // an explicit Direct
  assert.deepEqual(c2.log[0], ["set", { mode: "direct" }]);
});

import { fetchPacRev } from "./lib.mjs";

test("chromeProxyValue puts the PAC revision in the URL so Chrome refetches after a change", () => {
  assert.equal(chromeProxyValue({ profile: BY_SITES, port: null }, 2080, "a1b2c3d4e5f6").pacScript.url,
    "http://127.0.0.1:2080/proxy.pac?r=a1b2c3d4e5f6");
  assert.equal(chromeProxyValue({ profile: BY_SITES, port: null }, 2080, "").pacScript.url, "http://127.0.0.1:2080/proxy.pac");
});

test("fetchPacRev reads pac_rev from /api/sites and accepts hex only", async () => {
  const reply = (v) => async (u) => { assert.equal(u, "http://127.0.0.1:2180/api/sites"); return { ok: true, json: async () => v }; };
  assert.equal(await fetchPacRev(2180, reply({ pac_rev: "a1b2c3d4e5f6" })), "a1b2c3d4e5f6");
  assert.equal(await fetchPacRev(2180, reply({ pac_rev: "x&y=1" })), "");
  assert.equal(await fetchPacRev(2180, reply({})), "");
  await assert.rejects(fetchPacRev(2180, async () => ({ ok: false, status: 500 })));
});

test("applyChoice and restoreProxy use and remember the revision for By Sites", async () => {
  const c = fakeChrome2();
  await applyChoice(c, { label: "a" }, { profile: BY_SITES }, PROFILES, async () => {}, 2080, "abc123");
  assert.equal(c.log[0][1].pacScript.url, "http://127.0.0.1:2080/proxy.pac?r=abc123");
  assert.deepEqual(c.log[2], ["store", { label: "a", profile: BY_SITES, port: null, pacRev: "abc123" }]);
  const c2 = fakeChrome2();
  await restoreProxy({ label: "a", profile: BY_SITES, pacRev: "old" }, c2, 2080, "new1");
  assert.equal(c2.log[0][1].pacScript.url, "http://127.0.0.1:2080/proxy.pac?r=new1");
  assert.deepEqual(c2.log[1], ["store", { pacRev: "new1" }]);
  const c3 = fakeChrome2();
  await restoreProxy({ label: "a", profile: BY_SITES, pacRev: "old" }, c3, 2080);
  assert.equal(c3.log[0][1].pacScript.url, "http://127.0.0.1:2080/proxy.pac?r=old");
});

test("the bridge fetches the revision when the page asks for By Sites", async () => {
  const c = fakeChrome2({ label: "a" });
  const deps = { chrome: c, origin: "http://127.0.0.1:2080", port: 2080, fetchProfiles: async () => PROFILES,
    fetchPacRev: async () => "fff000", signal: async () => {} };
  await handleBridge({ kind: "bridge-set", profile: BY_SITES }, deps);
  assert.equal(c.log[0][1].pacScript.url, "http://127.0.0.1:2080/proxy.pac?r=fff000");
});
