const DEFAULT_ENDPOINT = "http://127.0.0.1:7470";
const MENU_ID = "axoloom-clip-selection";
const CLEAR_BADGE_ALARM = "axoloom-clear-badge";

chrome.runtime.onInstalled.addListener(async () => {
  await chrome.contextMenus.removeAll();
  chrome.contextMenus.create({
    id: MENU_ID,
    title: "Save to Axoloom Vault",
    contexts: ["selection", "page"],
  });
});

chrome.alarms.onAlarm.addListener(async (alarm) => {
  if (alarm.name === CLEAR_BADGE_ALARM) {
    await chrome.action.setBadgeText({ text: "" });
  }
});

chrome.contextMenus.onClicked.addListener(async (info, tab) => {
  if (info.menuItemId !== MENU_ID) return;
  const stored = await chrome.storage.local.get(["axlEndpoint", "axlFolder", "axlProject"]);
  const endpoint = stored.axlEndpoint || DEFAULT_ENDPOINT;
  const folder = stored.axlFolder || "Inbox";
  const project = stored.axlProject || "";

  const payload = {
    url: (tab && tab.url) || info.pageUrl || "",
    title: (tab && tab.title) || "Clipped Note",
    selection: info.selectionText || "",
    folder,
    project,
  };

  try {
    const res = await fetch(`${endpoint}/api/v1/clip`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    if (!res.ok) {
      throw new Error(`HTTP ${res.status}`);
    }
    await chrome.action.setBadgeBackgroundColor({ color: "#15803d" });
    await chrome.action.setBadgeText({ text: "OK" });
  } catch (err) {
    console.error("Axoloom clip failed:", err);
    await chrome.action.setBadgeBackgroundColor({ color: "#b91c1c" });
    await chrome.action.setBadgeText({ text: "ERR" });
  }
  await chrome.alarms.create(CLEAR_BADGE_ALARM, { delayInMinutes: 0.08 });
});
