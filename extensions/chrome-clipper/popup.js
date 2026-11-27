document.addEventListener("DOMContentLoaded", async () => {
  const titleInput = document.getElementById("ext-title");
  const modeSelect = document.getElementById("ext-mode");
  const folderInput = document.getElementById("ext-folder");
  const projectSelect = document.getElementById("ext-project");
  const endpointInput = document.getElementById("ext-endpoint");
  const connBadge = document.getElementById("conn-badge");
  const statusMsg = document.getElementById("status-msg");
  const openLink = document.getElementById("open-saved-link");
  const saveBtn = document.getElementById("save-clip-btn");
  const form = document.getElementById("clip-ext-form");

  const stored = await chrome.storage.local.get(["axlEndpoint", "axlFolder", "axlProject"]);
  if (stored.axlEndpoint) endpointInput.value = stored.axlEndpoint;
  if (stored.axlFolder) folderInput.value = stored.axlFolder;

  const [activeTab] = await chrome.tabs.query({ active: true, currentWindow: true });
  if (activeTab && activeTab.title) {
    titleInput.value = activeTab.title;
  }

  let captured = { selection: "", html: "" };
  if (activeTab && activeTab.id && activeTab.url && /^https?:/i.test(activeTab.url)) {
    try {
      const results = await chrome.scripting.executeScript({
        target: { tabId: activeTab.id },
        func: () => {
          const sel = window.getSelection ? window.getSelection().toString().trim() : "";
          const root = document.querySelector("article") || document.querySelector("main") || document.body;
          return {
            selection: sel,
            html: root ? root.outerHTML : "",
          };
        },
      });
      if (results && results[0] && results[0].result) {
        captured = results[0].result;
        if (captured.selection) {
          modeSelect.value = "selection";
          statusMsg.textContent = `Detected ${captured.selection.length} highlighted characters.`;
        }
      }
    } catch (_) {
      // Restricted browser page; fallback to server-side URL fetch
    }
  }

  async function refreshServerStatus() {
    const base = endpointInput.value.trim().replace(/\/+$/, "");
    try {
      const res = await fetch(`${base}/api/v1/meta`);
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const meta = await res.json();
      connBadge.textContent = "Connected";
      projectSelect.replaceChildren();
      const defOpt = document.createElement("option");
      defOpt.value = "";
      defOpt.textContent = "General vault (unlocked)";
      projectSelect.appendChild(defOpt);
      for (const p of meta.projects || []) {
        if (!p.name) continue;
        const opt = document.createElement("option");
        opt.value = p.name;
        opt.textContent = p.name;
        projectSelect.appendChild(opt);
      }
      if (stored.axlProject) {
        projectSelect.value = stored.axlProject;
      }
    } catch (_) {
      connBadge.textContent = "Offline";
    }
  }

  await refreshServerStatus();

  endpointInput.addEventListener("change", async () => {
    await chrome.storage.local.set({ axlEndpoint: endpointInput.value.trim() });
    await refreshServerStatus();
  });

  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    saveBtn.disabled = true;
    openLink.hidden = true;
    statusMsg.textContent = "Saving and indexing into Axoloom…";

    const base = endpointInput.value.trim().replace(/\/+$/, "");
    const folder = folderInput.value.trim() || "Inbox";
    const project = projectSelect.value;

    await chrome.storage.local.set({
      axlEndpoint: base,
      axlFolder: folder,
      axlProject: project,
    });

    const payload = {
      url: (activeTab && activeTab.url) || "",
      title: titleInput.value.trim(),
      folder,
      project,
    };

    if (modeSelect.value === "selection" && captured.selection) {
      payload.selection = captured.selection;
    } else if (captured.html) {
      payload.html = captured.html;
    }

    try {
      const res = await fetch(`${base}/api/v1/clip`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      const data = await res.json();
      if (!res.ok) {
        throw new Error(data.error || `HTTP ${res.status}`);
      }
      statusMsg.textContent = `Saved to ${data.rel_path || folder}`;
      if (data.rel_path) {
        openLink.href = `${base}/?view=vault&note=${encodeURIComponent(data.rel_path)}`;
        openLink.hidden = false;
      }
    } catch (err) {
      statusMsg.textContent = `Clip failed: ${err.message}`;
    } finally {
      saveBtn.disabled = false;
    }
  });
});
