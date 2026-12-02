import { badgeText, applyReconcile, fetchProfiles, sendSignal, bridgeReply, getUiPort, restoreProxy } from "./lib.mjs";

const ALARM = "porthole-heartbeat";

async function applyStored() {
  const sel = await chrome.storage.local.get(["label", "profile", "port"]);
  await chrome.action.setBadgeText({ text: badgeText(sel.profile) });
  const uiPort = await getUiPort(chrome);
  // Direct and By Sites need no tunnel list; re-setting them also moves an
  // extension from before "direct" was set explicitly off a cleared setting.
  if (await restoreProxy(sel, chrome, uiPort)) return;
  if (!sel.profile) return;
  try {
    await applyReconcile(sel, await fetchProfiles(uiPort), chrome);
  } catch {
    // API down: keep the current proxy and badge as they are.
  }
}

async function heartbeat() {
  try {
    const { label, profile } = await chrome.storage.local.get(["label", "profile"]);
    if (label) await sendSignal(await getUiPort(chrome), label, profile);
  } catch {
    // ignored silently
  }
}

async function init() {
  await chrome.alarms.create(ALARM, { periodInMinutes: 5 });
  await applyStored();
  await heartbeat();
}

chrome.runtime.onStartup.addListener(init);
chrome.runtime.onInstalled.addListener(init);
chrome.alarms.onAlarm.addListener((a) => {
  if (a.name === ALARM) applyStored().then(heartbeat);
});

// Page bridge (via bridge.js). Registered synchronously so a waking worker gets the message.
chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  if (!msg || (msg.kind !== "bridge-hello" && msg.kind !== "bridge-set")) return false;
  if (sender.id !== chrome.runtime.id || !sender.tab) return false;
  bridgeReply(msg, sender, { chrome, fetchProfiles, signal: sendSignal }).then(sendResponse);
  return true;
});
