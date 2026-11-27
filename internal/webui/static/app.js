(() => {
  "use strict";

  const SVG_NS = "http://www.w3.org/2000/svg";

  const state = {
    surface: "overview",
    projectLock: "",
    meta: null,
    overview: null,
    tree: [],
    collapsedFolders: new Set(),
    activeNote: null,
    dirty: false,
    mode: "read",
    knownCodeNames: new Map(),
    staleCodeNames: new Set(),
    graphLayout: "neural",
    graphPanel: "inspector",
    graphFocus: "",
    graphHighlight: "",
    activatedSet: new Set(),
    enabledKinds: new Set(["note", "function", "endpoint", "type", "file", "table"]),
    graphData: { nodes: [], edges: [], layers: [], tours: [] },
    tours: [],
    tourIdx: -1,
    driftReport: null,
    harnessReport: null,
    directives: [],
    selectedGraphNode: null,
    lastPacket: null,
    inspectedSymbol: "",
    templates: [],
    baseViewMode: "table",
    basePayload: { rows: [], base_files: [], statuses: [] },
    canvasBoards: [],
    activeCanvasPath: "",
    activeBoard: { nodes: [], edges: [] },
    selectedCanvasNodeId: "",
    canvasDirty: false,
    gitRepos: [],
    activeGitDiff: null,
  };

  const els = {
    shell: document.getElementById("app-shell"),
    liveAnnouncer: document.getElementById("live-announcer"),
    projectSelect: document.getElementById("project-lock-select"),
    agentBadge: document.getElementById("agent-state-badge"),
    guardrailPill: document.getElementById("guardrail-pill-btn"),
    surfaceThemeSelect: document.getElementById("surface-theme-select"),
    noteCount: document.getElementById("note-count-label"),
    treeFilter: document.getElementById("tree-filter-input"),
    treeContainer: document.getElementById("vault-tree-container"),

    surfaceOverview: document.getElementById("surface-overview"),
    surfaceVault: document.getElementById("surface-vault"),
    surfaceBases: document.getElementById("surface-bases"),
    surfaceCanvas: document.getElementById("surface-canvas"),
    surfaceGraph: document.getElementById("surface-graph"),
    surfaceGit: document.getElementById("surface-git"),
    surfaceAgent: document.getElementById("surface-agent"),

    ovHeading: document.getElementById("ov-vault-heading"),
    vaultPaneTitle: document.getElementById("vault-pane-title"),
    ovSubtitle: document.getElementById("ov-vault-subtitle"),
    ovStatNotes: document.getElementById("ov-stat-notes"),
    ovStatFiles: document.getElementById("ov-stat-files"),
    ovStatCode: document.getElementById("ov-stat-code"),
    ovStatRepos: document.getElementById("ov-stat-repos"),
    ovStatEdges: document.getElementById("ov-stat-edges"),
    ovStatWeave: document.getElementById("ov-stat-weave"),
    ovStatGuards: document.getElementById("ov-stat-guards"),
    ovHandoffsCount: document.getElementById("ov-handoffs-count"),
    ovHandoffsList: document.getElementById("ov-handoffs-list"),
    ovDriftCount: document.getElementById("ov-drift-count"),
    ovDriftList: document.getElementById("ov-drift-list"),
    ovProjectsBody: document.getElementById("ov-projects-tbody"),
    ovHubsList: document.getElementById("ov-hubs-list"),

    docProject: document.getElementById("active-doc-project"),
    docPath: document.getElementById("active-doc-path"),
    saveStatus: document.getElementById("save-status"),
    moveBtn: document.getElementById("move-note-btn"),
    deleteBtn: document.getElementById("delete-note-btn"),
    saveBtn: document.getElementById("save-note-btn"),
    docStage: document.getElementById("doc-stage"),
    editorAutocomplete: document.getElementById("editor-autocomplete"),
    editor: document.getElementById("markdown-editor"),
    noteGuardBanner: document.getElementById("note-guardrail-banner"),
    preview: document.getElementById("markdown-preview"),
    ctxOutlineSection: document.getElementById("ctx-outline-section"),
    ctxOutlineCount: document.getElementById("ctx-outline-count"),
    ctxOutlineList: document.getElementById("ctx-outline-list"),
    localGraphBox: document.getElementById("local-graph-box"),
    localCanvas: document.getElementById("local-graph-canvas"),
    ctxStaleSection: document.getElementById("ctx-stale-section"),
    ctxStaleCount: document.getElementById("ctx-stale-count"),
    ctxStaleList: document.getElementById("ctx-stale-list"),
    ctxCodeCount: document.getElementById("ctx-code-count"),
    ctxCodeList: document.getElementById("ctx-code-list"),
    ctxBacklinkCount: document.getElementById("ctx-backlink-count"),
    ctxBacklinkList: document.getElementById("ctx-backlink-list"),
    ctxOutlinkCount: document.getElementById("ctx-outlink-count"),
    ctxOutlinkList: document.getElementById("ctx-outlink-list"),

    graphCanvasWrap: document.getElementById("graph-canvas-wrap"),
    graphCanvas: document.getElementById("unified-graph-canvas"),
    graphSearchInput: document.getElementById("graph-search-input"),
    graphPulseBtn: document.getElementById("graph-pulse-btn"),
    graphResetFocusBtn: document.getElementById("graph-reset-focus-btn"),
    graphStatsReadout: document.getElementById("graph-stats-readout"),

    graphPanelInspector: document.getElementById("graph-panel-inspector"),
    graphPanelBlueprint: document.getElementById("graph-panel-blueprint"),
    graphPanelDrift: document.getElementById("graph-panel-drift"),
    graphPanelCrawl: document.getElementById("graph-panel-crawl"),

    gnKindBadge: document.getElementById("gn-kind-badge"),
    gnTitle: document.getElementById("gn-title"),
    gnSummary: document.getElementById("gn-summary"),
    gnPath: document.getElementById("gn-path"),
    gnActions: document.getElementById("gn-actions"),
    gnPrimaryBtn: document.getElementById("gn-primary-btn"),
    gnEgoBtn: document.getElementById("gn-ego-btn"),
    gnDegreePill: document.getElementById("gn-degree-pill"),
    gnNeighborsList: document.getElementById("gn-neighbors-list"),

    bpTourCount: document.getElementById("bp-tour-count"),
    bpTourList: document.getElementById("bp-tour-list"),
    bpPrevBtn: document.getElementById("bp-prev-step-btn"),
    bpNextBtn: document.getElementById("bp-next-step-btn"),
    bpStepReadout: document.getElementById("bp-step-readout"),
    bpLayerCount: document.getElementById("bp-layer-count"),
    bpLayerList: document.getElementById("bp-layer-list"),

    driftGitCount: document.getElementById("drift-git-count"),
    driftGitList: document.getElementById("drift-git-list"),
    driftDocCount: document.getElementById("drift-doc-count"),
    driftDocList: document.getElementById("drift-doc-list"),
    driftUntestedCount: document.getElementById("drift-untested-count"),
    driftUntestedList: document.getElementById("drift-untested-list"),

    graphPathForm: document.getElementById("graph-path-form"),
    pathFromInput: document.getElementById("path-from-input"),
    pathToInput: document.getElementById("path-to-input"),
    graphPathResults: document.getElementById("graph-path-results"),

    harnessMeta: document.getElementById("harness-summary-meta"),
    harnessGrid: document.getElementById("harness-cards-grid"),
    directivesCount: document.getElementById("directives-count-pill"),
    directivesList: document.getElementById("directives-list"),
    dirForm: document.getElementById("directive-create-form"),
    dirScope: document.getElementById("dir-scope-input"),
    dirCategory: document.getElementById("dir-category-select"),
    dirTitle: document.getElementById("dir-title-input"),
    dirBody: document.getElementById("dir-body-input"),

    agentForm: document.getElementById("agent-packet-form"),
    agentQuery: document.getElementById("agent-query-input"),
    agentBudget: document.getElementById("agent-budget-select"),
    packetBudgetText: document.getElementById("packet-budget-text"),
    packetSavingsText: document.getElementById("packet-savings-text"),
    packetBudgetSvg: document.getElementById("packet-budget-svg"),
    pktGuardCount: document.getElementById("pkt-guard-count"),
    pktGuardList: document.getElementById("pkt-guard-list"),
    pktItemsCount: document.getElementById("pkt-items-count"),
    pktItemsList: document.getElementById("pkt-items-list"),

    searchDialog: document.getElementById("search-dialog"),
    searchInput: document.getElementById("global-search-input"),
    searchResults: document.getElementById("global-search-results"),
    newNoteDialog: document.getElementById("new-note-dialog"),
    newNoteForm: document.getElementById("new-note-form"),
    newNoteInput: document.getElementById("new-note-path-input"),
    newNoteTemplateSelect: document.getElementById("new-note-template-select"),
    newNoteProjectInput: document.getElementById("new-note-project-input"),
    templateDialog: document.getElementById("template-dialog"),
    templateInsertForm: document.getElementById("template-insert-form"),
    insertTemplateSelect: document.getElementById("insert-template-select"),
    insertTemplateDesc: document.getElementById("insert-template-desc"),
    newCanvasDialog: document.getElementById("new-canvas-dialog"),
    newCanvasForm: document.getElementById("new-canvas-form"),
    newCanvasInput: document.getElementById("new-canvas-path-input"),

    baseSearchInput: document.getElementById("base-search-input"),
    baseStatusSelect: document.getElementById("base-status-select"),
    baseRowCount: document.getElementById("base-row-count"),
    baseTableWrap: document.getElementById("base-table-wrap"),
    baseRowsBody: document.getElementById("base-rows-tbody"),
    baseKanbanWrap: document.getElementById("base-kanban-wrap"),

    canvasBoardSelect: document.getElementById("canvas-board-select"),
    canvasSaveBtn: document.getElementById("canvas-save-btn"),
    whiteboardWrap: document.getElementById("whiteboard-wrap"),
    whiteboardCanvas: document.getElementById("whiteboard-canvas"),
    canvasStatusReadout: document.getElementById("canvas-status-readout"),
    cvInspectorTitle: document.getElementById("cv-inspector-title"),
    cvNodeTypePill: document.getElementById("cv-node-type-pill"),
    cvEmptyHint: document.getElementById("cv-empty-hint"),
    cvCardForm: document.getElementById("cv-card-form"),
    cvTextInput: document.getElementById("cv-text-input"),
    cvColorSelect: document.getElementById("cv-color-select"),
    cvOpenNoteBtn: document.getElementById("cv-open-note-btn"),
    cvDeleteCardBtn: document.getElementById("cv-delete-card-btn"),
    cvConnectSection: document.getElementById("cv-connect-section"),
    cvEdgeForm: document.getElementById("cv-edge-form"),
    cvTargetSelect: document.getElementById("cv-target-select"),
    cvEdgeLabel: document.getElementById("cv-edge-label"),
    cvEdgesList: document.getElementById("cv-edges-list"),

    gitVaultBranch: document.getElementById("git-vault-branch"),
    gitCommitForm: document.getElementById("git-commit-form"),
    gitCommitMsg: document.getElementById("git-commit-msg"),
    gitDirtyTotal: document.getElementById("git-dirty-total"),
    gitReposList: document.getElementById("git-repos-list"),
    gitDiffTitle: document.getElementById("git-diff-title"),
    gitDiffRepo: document.getElementById("git-diff-repo"),
    gitImpactBar: document.getElementById("git-impact-bar"),
    gitDiffBox: document.getElementById("git-diff-box"),

    clipDialog: document.getElementById("clip-dialog"),
    clipForm: document.getElementById("clip-form"),
    clipUrlInput: document.getElementById("clip-url-input"),
    clipFolderInput: document.getElementById("clip-folder-input"),
    clipProjectInput: document.getElementById("clip-project-input"),
    clipSubmitBtn: document.getElementById("clip-submit-btn"),
    moveNoteDialog: document.getElementById("move-note-dialog"),
    moveNoteForm: document.getElementById("move-note-form"),
    moveNoteInput: document.getElementById("move-note-path-input"),
    deleteNoteDialog: document.getElementById("delete-note-dialog"),
    deleteNoteDesc: document.getElementById("delete-note-desc"),
    confirmDeleteNoteBtn: document.getElementById("confirm-delete-note-btn"),
    codeDialog: document.getElementById("code-dialog"),
    codeTitle: document.getElementById("code-dialog-title"),
    codeMeta: document.getElementById("code-dialog-meta"),
    codeBlast: document.getElementById("code-dialog-blast"),
    codeSnippet: document.getElementById("code-dialog-snippet"),
    codeDialogGraphBtn: document.getElementById("code-dialog-graph-btn"),
    bootstrapDialog: document.getElementById("bootstrap-dialog"),
    bootstrapCode: document.getElementById("bootstrap-dialog-code"),
  };

  if (!("closedBy" in HTMLDialogElement.prototype)) {
    const outside = (ev, dlg) => {
      const r = dlg.getBoundingClientRect();
      return ev.clientX < r.left || ev.clientX > r.right || ev.clientY < r.top || ev.clientY > r.bottom;
    };
    for (const dlg of document.querySelectorAll('dialog[closedby="any"]')) {
      let pressedOut = false;
      dlg.addEventListener("pointerdown", (ev) => {
        pressedOut = ev.target === dlg && outside(ev, dlg);
      });
      dlg.addEventListener("pointerup", (ev) => {
        if (pressedOut && ev.target === dlg && outside(ev, dlg)) {
          dlg.close();
        }
      });
    }
  }

  if (!("focusGroup" in HTMLElement.prototype)) {
    for (const bar of document.querySelectorAll('[role="toolbar"]')) {
      const items = Array.from(bar.querySelectorAll("button, select, input"));
      if (items.length === 0) continue;
      items.forEach((b, i) => {
        b.tabIndex = i === 0 ? 0 : -1;
      });
      bar.addEventListener("focusin", ({ target }) => {
        if (items.includes(target)) {
          items.forEach((b) => {
            b.tabIndex = b === target ? 0 : -1;
          });
        }
      });
      bar.addEventListener("keydown", (ev) => {
        const idx = items.indexOf(document.activeElement);
        if (idx < 0) return;
        const vertical = bar.getAttribute("aria-orientation") === "vertical";
        const rtl = getComputedStyle(bar).direction === "rtl";
        const steps = vertical
          ? { ArrowDown: 1, ArrowUp: -1 }
          : { ArrowRight: rtl ? -1 : 1, ArrowLeft: rtl ? 1 : -1 };
        let next = -1;
        if (ev.key in steps) {
          next = (idx + steps[ev.key] + items.length) % items.length;
        } else if (ev.key === "Home") {
          next = 0;
        } else if (ev.key === "End") {
          next = items.length - 1;
        }
        if (next >= 0) {
          ev.preventDefault();
          items[next].focus();
        }
      });
    }
  }

  function announce(msg) {
    if (els.liveAnnouncer) {
      els.liveAnnouncer.textContent = msg;
    }
  }

  function setAgentState(kind, label) {
    els.agentBadge.dataset.state = kind;
    els.agentBadge.textContent = label;
  }

  function formatNumber(n) {
    return Number(n || 0).toLocaleString("en-US");
  }

  function hashString(str) {
    let h = 2166136261;
    for (let i = 0; i < str.length; i++) {
      h ^= str.charCodeAt(i);
      h = Math.imul(h, 16777619);
    }
    return h >>> 0;
  }

  async function apiJSON(url, opts) {
    const res = await fetch(url, opts);
    const data = await res.json();
    if (!res.ok) {
      throw new Error(data.error || `HTTP ${res.status}`);
    }
    return data;
  }

  // Browser-resolved CSS light-dark() token probes for HiDPI 2D <canvas>
  const tokenProbeHost = document.createElement("div");
  tokenProbeHost.className = "axl-token-probes";
  tokenProbeHost.setAttribute("aria-hidden", "true");
  const probeRefs = {};
  for (const key of [
    "ink", "muted", "border", "surface", "label-bg",
    "note", "func", "endpoint", "type", "file", "table",
    "ewiki", "eweave", "ecall", "edim", "lobe", "halo", "pulse",
  ]) {
    const s = document.createElement("span");
    s.className = `axl-p-${key}`;
    tokenProbeHost.appendChild(s);
    probeRefs[key] = s;
  }
  document.body.appendChild(tokenProbeHost);

  function readCanvasPalette() {
    const rootCS = getComputedStyle(document.documentElement);
    const col = (k) => getComputedStyle(probeRefs[k]).color;
    return {
      surface: col("surface"),
      ink: col("ink"),
      inkMuted: col("muted"),
      border: col("border"),
      labelBg: col("label-bg"),
      note: col("note"),
      func: col("func"),
      endpoint: col("endpoint"),
      type: col("type"),
      file: col("file"),
      table: col("table"),
      edgeWiki: col("ewiki"),
      edgeWeave: col("eweave"),
      edgeCall: col("ecall"),
      edgeDim: col("edim"),
      lobeAura: col("lobe"),
      somaHalo: col("halo"),
      pulseCore: col("pulse"),
      fontSans: rootCS.getPropertyValue("--axl-font-sans").trim() || "sans-serif",
      fontMono: rootCS.getPropertyValue("--axl-font-mono").trim() || "monospace",
    };
  }

  function colorForKind(pal, kind) {
    switch (kind) {
      case "note":
        return pal.note;
      case "function":
        return pal.func;
      case "endpoint":
        return pal.endpoint;
      case "type":
        return pal.type;
      case "table":
        return pal.table;
      default:
        return pal.file;
    }
  }

  function svgIcon(paths, size = 13, cls = "") {
    const svg = document.createElementNS(SVG_NS, "svg");
    svg.setAttribute("viewBox", "0 0 16 16");
    svg.setAttribute("width", String(size));
    svg.setAttribute("height", String(size));
    svg.setAttribute("aria-hidden", "true");
    if (cls) svg.setAttribute("class", cls);
    for (const spec of paths) {
      const el = document.createElementNS(SVG_NS, spec.tag);
      for (const [k, v] of Object.entries(spec.attrs)) {
        el.setAttribute(k, v);
      }
      svg.appendChild(el);
    }
    return svg;
  }

  // Surface Switching
  function switchSurface(surface, pushURL = true) {
    state.surface = surface;
    els.shell.dataset.surface = surface;
    els.surfaceOverview.hidden = surface !== "overview";
    els.surfaceVault.hidden = surface !== "vault";
    els.surfaceBases.hidden = surface !== "bases";
    els.surfaceCanvas.hidden = surface !== "canvas";
    els.surfaceGraph.hidden = surface !== "graph";
    els.surfaceGit.hidden = surface !== "git";
    els.surfaceAgent.hidden = surface !== "agent";

    for (const b of document.querySelectorAll("[data-surface-btn]")) {
      b.setAttribute("aria-pressed", b.dataset.surfaceBtn === surface ? "true" : "false");
    }
    els.shell.dataset.mobileTab = surface;
    for (const b of document.querySelectorAll("[data-mobile-nav]")) {
      b.setAttribute("aria-current", b.dataset.mobileNav === surface ? "true" : "false");
    }

    if (surface === "graph") {
      loadMainGraph();
      loadDriftRadar();
    } else {
      mainGraphEngine.stop();
    }
    if (surface === "bases") {
      loadBasesView();
    }
    if (surface === "canvas") {
      ensureCanvasLoaded().then(() => whiteboardEngine.resizeAndDraw());
    }
    if (surface === "git") {
      loadGitControl();
    }
    if (surface === "agent") {
      loadAgentHubData();
      if (!state.lastPacket) {
        runAgentPacket();
      }
    }
    if (surface === "vault" && state.activeNote) {
      localGraphEngine.resizeAndDraw();
      localGraphEngine.start();
    } else {
      localGraphEngine.stop();
    }
    if (pushURL) {
      syncURL();
    }
  }

  function switchGraphPanel(panel) {
    state.graphPanel = panel;
    els.graphPanelInspector.hidden = panel !== "inspector";
    els.graphPanelBlueprint.hidden = panel !== "blueprint";
    els.graphPanelDrift.hidden = panel !== "drift";
    els.graphPanelCrawl.hidden = panel !== "crawl";
    for (const b of document.querySelectorAll("[data-graph-panel]")) {
      b.setAttribute("aria-pressed", b.dataset.graphPanel === panel ? "true" : "false");
    }
  }

  function switchMobileTab(tab) {
    if (tab === "tree") {
      els.shell.dataset.mobileTab = "tree";
      for (const b of document.querySelectorAll("[data-mobile-nav]")) {
        b.setAttribute("aria-current", b.dataset.mobileNav === "tree" ? "true" : "false");
      }
      return;
    }
    switchSurface(tab, true);
  }

  function syncURL() {
    const url = new URL(window.location.href);
    url.searchParams.set("view", state.surface);
    if (state.projectLock) {
      url.searchParams.set("project", state.projectLock);
    } else {
      url.searchParams.delete("project");
    }
    if (state.activeNote && state.surface === "vault") {
      url.searchParams.set("note", state.activeNote.rel_path);
      url.searchParams.set("mode", state.mode);
    } else if (state.surface !== "vault") {
      url.searchParams.delete("note");
      url.searchParams.delete("mode");
    }
    if (state.surface === "graph" && state.graphFocus) {
      url.searchParams.set("focus", state.graphFocus);
    } else {
      url.searchParams.delete("focus");
    }
    if (state.surface === "canvas" && state.activeCanvasPath) {
      url.searchParams.set("canvas", state.activeCanvasPath);
    } else {
      url.searchParams.delete("canvas");
    }
    window.history.replaceState({}, "", url);
  }

  // Bootstrap Workspace Data
  async function loadAllWorkspaceData() {
    setAgentState("busy", "Loading brain");
    const [meta, overview, treeRes] = await Promise.all([
      apiJSON("/api/v1/meta"),
      apiJSON("/api/v1/overview"),
      apiJSON("/api/v1/tree"),
    ]);
    state.meta = meta;
    state.overview = overview;
    state.tree = treeRes.items || [];

    populateProjectLockSelect(overview.projects || []);
    renderOverview(meta, overview);
    renderNestedTree();

    const gCount = (overview.stats && overview.stats.guardrails) || 0;
    els.guardrailPill.textContent = `${gCount} guardrails armed`;
    updateAgentReadyBadge();
  }

  function updateAgentReadyBadge() {
    if (state.projectLock) {
      setAgentState("ready", `Locked: ${state.projectLock}`);
    } else {
      const st = (state.overview && state.overview.stats) || {};
      const watchSuffix = state.meta && state.meta.watcher_active ? " / live watch" : "";
      setAgentState("ready", `Brain live (${formatNumber(st.notes)}n${watchSuffix})`);
    }
  }

  function populateProjectLockSelect(projects) {
    const prev = state.projectLock;
    els.projectSelect.replaceChildren();
    const allOpt = document.createElement("option");
    allOpt.value = "";
    allOpt.textContent = "All projects (unlocked)";
    els.projectSelect.appendChild(allOpt);

    for (const p of projects) {
      if (!p.name) continue;
      const opt = document.createElement("option");
      opt.value = p.name;
      opt.textContent = `${p.name} (${p.notes}n / ${p.code_nodes}c)`;
      els.projectSelect.appendChild(opt);
    }
    els.projectSelect.value = prev;
  }

  function setProjectLock(proj) {
    state.projectLock = proj || "";
    els.projectSelect.value = state.projectLock;
    if (els.dirScope) {
      els.dirScope.value = state.projectLock || "global";
    }
    updateAgentReadyBadge();
    renderNestedTree();
    if (state.surface === "graph") {
      loadMainGraph();
      loadDriftRadar();
    } else if (state.surface === "bases") {
      loadBasesView();
    } else if (state.surface === "agent") {
      loadAgentHubData();
      runAgentPacket();
    }
    syncURL();
  }

  // Nested Collapsible Folder Hierarchy
  function buildFolderHierarchy(items) {
    const root = { name: "", fullPath: "", folders: new Map(), notes: [], totalNotes: 0 };
    for (const item of items) {
      const parts = item.folder ? item.folder.split("/").filter(Boolean) : [];
      let cursor = root;
      cursor.totalNotes++;
      let accum = "";
      for (const seg of parts) {
        accum = accum ? `${accum}/${seg}` : seg;
        if (!cursor.folders.has(seg)) {
          cursor.folders.set(seg, { name: seg, fullPath: accum, folders: new Map(), notes: [], totalNotes: 0 });
        }
        cursor = cursor.folders.get(seg);
        cursor.totalNotes++;
      }
      cursor.notes.push(item);
    }
    return root;
  }

  function renderNestedTree() {
    const q = (els.treeFilter.value || "").trim().toLowerCase();
    const lockLower = state.projectLock.toLowerCase();

    const filtered = state.tree.filter((item) => {
      if (lockLower && (item.project || "").toLowerCase() !== lockLower && !(item.rel_path || "").toLowerCase().includes(lockLower)) {
        return false;
      }
      if (q && !(item.title || "").toLowerCase().includes(q) && !(item.rel_path || "").toLowerCase().includes(q)) {
        return false;
      }
      return true;
    });

    els.noteCount.textContent = String(filtered.length);
    els.treeContainer.replaceChildren();

    if (filtered.length === 0) {
      const p = document.createElement("p");
      p.className = "axl-empty-hint";
      p.textContent = "No notes match the active filter.";
      els.treeContainer.appendChild(p);
      return;
    }

    const hierarchy = buildFolderHierarchy(filtered);
    renderFolderChildren(hierarchy, els.treeContainer, Boolean(q));
  }

  function renderFolderChildren(folderNode, parentEl, forceExpand) {
    const sortedFolders = Array.from(folderNode.folders.values()).sort((a, b) =>
      a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: "base" })
    );

    for (const sub of sortedFolders) {
      const nodeWrap = document.createElement("div");
      nodeWrap.className = "axl-tree-node";
      nodeWrap.setAttribute("role", "treeitem");

      const isCollapsed = !forceExpand && state.collapsedFolders.has(sub.fullPath);

      const rowBtn = document.createElement("button");
      rowBtn.type = "button";
      rowBtn.className = "axl-tree-folder-row";
      rowBtn.setAttribute("aria-expanded", isCollapsed ? "false" : "true");

      const left = document.createElement("span");
      left.className = "axl-tree-folder-left";
      left.appendChild(
        svgIcon(
          [{ tag: "polyline", attrs: { points: "4.5 6 8 9.5 11.5 6", fill: "none", stroke: "currentColor", "stroke-width": "1.5", "stroke-linecap": "round", "stroke-linejoin": "round" } }],
          12,
          "axl-tree-chevron"
        )
      );
      left.appendChild(
        svgIcon(
          [{ tag: "path", attrs: { d: "M2 4.2A1.2 1.2 0 0 1 3.2 3h3.1l1.4 1.6h5.1A1.2 1.2 0 0 1 14 5.8v6A1.2 1.2 0 0 1 12.8 13H3.2A1.2 1.2 0 0 1 2 11.8v-7.6z", fill: "none", stroke: "currentColor", "stroke-width": "1.3" } }],
          13
        )
      );

      const fname = document.createElement("span");
      fname.className = "axl-tree-folder-name";
      fname.textContent = sub.name;
      left.appendChild(fname);

      const countSpan = document.createElement("span");
      countSpan.className = "axl-count-pill";
      countSpan.textContent = String(sub.totalNotes);

      rowBtn.append(left, countSpan);

      const childrenBox = document.createElement("div");
      childrenBox.className = "axl-tree-children";
      childrenBox.setAttribute("role", "group");
      childrenBox.hidden = isCollapsed;

      rowBtn.addEventListener("click", () => {
        const nextHidden = !childrenBox.hidden;
        childrenBox.hidden = nextHidden;
        rowBtn.setAttribute("aria-expanded", nextHidden ? "false" : "true");
        if (nextHidden) {
          state.collapsedFolders.add(sub.fullPath);
        } else {
          state.collapsedFolders.delete(sub.fullPath);
        }
      });

      renderFolderChildren(sub, childrenBox, forceExpand);
      nodeWrap.append(rowBtn, childrenBox);
      parentEl.appendChild(nodeWrap);
    }

    const sortedNotes = folderNode.notes.slice().sort((a, b) =>
      (a.title || a.name).localeCompare(b.title || b.name, undefined, { numeric: true, sensitivity: "base" })
    );

    for (const n of sortedNotes) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "axl-note-btn";
      btn.dataset.noteId = n.id;
      const isActive = Boolean(state.activeNote && state.activeNote.id === n.id);
      btn.setAttribute("aria-current", isActive ? "true" : "false");

      btn.appendChild(
        svgIcon(
          [
            { tag: "path", attrs: { d: "M3.5 2.5h6.5L13 5.5v8a1 1 0 0 1-1 1H3.5a1 1 0 0 1-1-1v-10a1 1 0 0 1 1-1z", fill: "none", stroke: "currentColor", "stroke-width": "1.3" } },
            { tag: "line", attrs: { x1: "5.2", y1: "8", x2: "10.8", y2: "8", stroke: "currentColor", "stroke-width": "1.2" } },
            { tag: "line", attrs: { x1: "5.2", y1: "10.6", x2: "9.2", y2: "10.6", stroke: "currentColor", "stroke-width": "1.2" } },
          ],
          13,
          "axl-note-glyph"
        )
      );

      const label = document.createElement("span");
      label.textContent = n.title || n.name;
      btn.appendChild(label);

      btn.addEventListener("click", () => {
        openNote(n.id, true);
      });
      parentEl.appendChild(btn);
    }
  }

  function collectAllFolderPaths(items) {
    const out = new Set();
    for (const it of items) {
      if (!it.folder) continue;
      const parts = it.folder.split("/").filter(Boolean);
      let acc = "";
      for (const seg of parts) {
        acc = acc ? `${acc}/${seg}` : seg;
        out.add(acc);
      }
    }
    return out;
  }

  // Stage 1: Command Overview & Distribution Charts
  function renderOverview(meta, ov) {
    const st = ov.stats || {};
    const byKind = st.by_kind || {};
    const byRel = ov.by_rel || {};
    const repos = meta.repos || [];

    const vaultDisplay = meta.vault || "Workspace";
    els.ovHeading.textContent = vaultDisplay;
    if (els.vaultPaneTitle) {
      els.vaultPaneTitle.textContent = vaultDisplay;
    }
    document.title = `${vaultDisplay} - Axoloom`;
    els.ovSubtitle.textContent = `${formatNumber(st.files)} files, ${repos.length} repos, ${formatNumber(st.layers || 0)} layers`;

    els.ovStatNotes.textContent = formatNumber(st.notes);
    els.ovStatFiles.textContent = `${formatNumber(st.files)} indexed files`;
    els.ovStatCode.textContent = formatNumber(st.code_nodes);
    els.ovStatRepos.textContent = `${repos.length} repos / ${formatNumber(st.tours || 0)} flows`;
    els.ovStatEdges.textContent = formatNumber(st.edges);
    const crossWeave = (byRel.documents_code || 0) + (byRel.queries_table || 0) + (byRel.calls_endpoint || 0);
    els.ovStatWeave.textContent = `${formatNumber(crossWeave)} cross-domain links`;
    els.ovStatGuards.textContent = formatNumber(st.guardrails);

    const handoffs = ov.handoffs || [];
    els.ovHandoffsCount.textContent = `${handoffs.length} channels`;
    els.ovHandoffsList.replaceChildren();
    if (handoffs.length === 0) {
      els.ovHandoffsList.appendChild(emptyItem("No cross-device handoff checkpoints recorded yet."));
    } else {
      for (const h of handoffs) {
        const li = document.createElement("li");
        li.className = "axl-hub-item";
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "axl-hub-btn";
        const main = document.createElement("span");
        main.className = "axl-hub-main";
        const nm = document.createElement("span");
        nm.className = "axl-hub-name";
        nm.textContent = h.channel;
        const sub = document.createElement("span");
        sub.className = "axl-hub-sub";
        sub.textContent = (h.latest || "").replace(/\s+/g, " ").slice(0, 180);
        main.append(nm, sub);
        btn.appendChild(main);
        btn.addEventListener("click", () => openNote(h.channel, true));
        li.appendChild(btn);
        els.ovHandoffsList.appendChild(li);
      }
    }

    const dirty = ov.dirty_files || [];
    const broken = ov.broken_docs || [];
    els.ovDriftCount.textContent = `${dirty.length} Git diff / ${broken.length} doc drift`;
    els.ovDriftList.replaceChildren();
    if (dirty.length === 0 && broken.length === 0) {
      els.ovDriftList.appendChild(emptyItem("All repositories clean and all doc references verified."));
    } else {
      for (const df of dirty.slice(0, 5)) {
        const li = document.createElement("li");
        li.className = "axl-hub-item";
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "axl-hub-btn";
        const main = document.createElement("span");
        main.className = "axl-hub-main";
        const nm = document.createElement("span");
        nm.className = "axl-hub-name";
        nm.textContent = `[Git ${df.status}] ${df.project}/${df.rel_path}`;
        const sub = document.createElement("span");
        sub.className = "axl-hub-sub";
        sub.textContent = df.symbols && df.symbols.length ? `Modified symbols: ${df.symbols.join(", ")}` : "Uncommitted working-tree file";
        main.append(nm, sub);
        btn.appendChild(main);
        btn.addEventListener("click", () => {
          if (df.abs_path && !df.rel_path.endsWith(".md")) {
            inspectCodeSymbol(df.abs_path, 1, df.rel_path.split("/").pop());
          }
        });
        li.appendChild(btn);
        els.ovDriftList.appendChild(li);
      }
      for (const bs of broken.slice(0, 5)) {
        const li = document.createElement("li");
        li.className = "axl-hub-item";
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "axl-hub-btn";
        const main = document.createElement("span");
        main.className = "axl-hub-main";
        const nm = document.createElement("span");
        nm.className = "axl-hub-name";
        nm.textContent = `[Stale doc] ${bs.note_title}`;
        const sub = document.createElement("span");
        sub.className = "axl-hub-sub";
        sub.textContent = `Missing code ref at line ${bs.line}: ${bs.missing}`;
        main.append(nm, sub);
        btn.appendChild(main);
        btn.addEventListener("click", () => openNote(bs.note_id, true));
        li.appendChild(btn);
        els.ovDriftList.appendChild(li);
      }
    }

    els.ovProjectsBody.replaceChildren();
    for (const p of (ov.projects || []).slice(0, 12)) {
      const tr = document.createElement("tr");
      const tdName = document.createElement("td");
      const strong = document.createElement("strong");
      strong.textContent = p.name;
      tdName.appendChild(strong);

      const tdNotes = document.createElement("td");
      tdNotes.textContent = formatNumber(p.notes);
      const tdCode = document.createElement("td");
      tdCode.textContent = formatNumber(p.code_nodes);
      const tdWeave = document.createElement("td");
      tdWeave.textContent = formatNumber(p.woven_links);
      const tdGuards = document.createElement("td");
      tdGuards.textContent = formatNumber(p.guardrails);

      const tdAct = document.createElement("td");
      const actWrap = document.createElement("div");
      actWrap.className = "axl-toolbar-group";

      const lockBtn = document.createElement("button");
      lockBtn.type = "button";
      lockBtn.className = "axl-link-btn";
      lockBtn.textContent = "Lock";
      lockBtn.addEventListener("click", () => setProjectLock(p.name));

      const graphBtn = document.createElement("button");
      graphBtn.type = "button";
      graphBtn.className = "axl-link-btn";
      graphBtn.textContent = "Brain";
      graphBtn.addEventListener("click", () => {
        state.projectLock = p.name;
        els.projectSelect.value = p.name;
        state.graphFocus = "";
        state.activatedSet.clear();
        updateAgentReadyBadge();
        renderNestedTree();
        switchSurface("graph", true);
      });

      actWrap.append(lockBtn, graphBtn);
      tdAct.appendChild(actWrap);
      tr.append(tdName, tdNotes, tdCode, tdWeave, tdGuards, tdAct);
      els.ovProjectsBody.appendChild(tr);
    }

    els.ovHubsList.replaceChildren();
    for (const hub of ov.top_hubs || []) {
      const li = document.createElement("li");
      li.className = "axl-hub-item";
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "axl-hub-btn";

      const main = document.createElement("span");
      main.className = "axl-hub-main";
      const nm = document.createElement("span");
      nm.className = "axl-hub-name";
      nm.textContent = hub.kind === "note" ? hub.title || hub.name : `${hub.name} (${hub.kind})`;
      const sub = document.createElement("span");
      sub.className = "axl-hub-sub";
      sub.textContent = `${hub.project} / ${hub.layer || hub.rel_path || hub.path.split("/").slice(-2).join("/")}`;
      main.append(nm, sub);

      const pill = document.createElement("span");
      pill.className = "axl-count-pill";
      pill.textContent = `${hub.degree} synapses`;

      btn.append(main, pill);
      btn.addEventListener("click", () => {
        if (hub.kind === "note") {
          openNote(hub.id, true);
        } else {
          focusInMainGraph(hub.id);
        }
      });
      li.appendChild(btn);
      els.ovHubsList.appendChild(li);
    }
  }

  // Stage 2: Reader & Local Neighborhood Connectome
  async function openNote(selector, pushURL = true) {
    const selStr = String(selector || "");
    if (selStr.startsWith("canvas:") || selStr.toLowerCase().endsWith(".canvas")) {
      const hit = state.tree.find((t) => t.id === selStr || t.rel_path === selStr);
      const boardRel = hit ? hit.rel_path : selStr.replace(/^canvas:/, "");
      if (boardRel && boardRel.toLowerCase().endsWith(".canvas")) {
        await openCanvasBoard(boardRel, pushURL);
        return;
      }
    }
    if (state.dirty && !window.confirm("Discard unsaved edits in the current note?")) {
      return;
    }
    try {
      const det = await apiJSON(`/api/v1/note?id=${encodeURIComponent(selector)}`);
      state.activeNote = det;
      state.dirty = false;
      state.knownCodeNames.clear();
      for (const c of det.code_symbols || []) {
        state.knownCodeNames.set(c.name.toLowerCase(), c);
      }
      state.staleCodeNames = new Set((det.stale_refs || []).map((s) => s.toLowerCase()));

      if (det.project) {
        els.docProject.textContent = det.project;
        els.docProject.hidden = false;
      } else {
        els.docProject.hidden = true;
      }
      els.docPath.textContent = det.rel_path;
      els.editor.value = det.content || "";
      const isPDF = String(det.rel_path || "").toLowerCase().endsWith(".pdf");
      els.editor.readOnly = isPDF;
      els.moveBtn.hidden = isPDF;
      els.deleteBtn.hidden = isPDF;
      if (isPDF && state.mode !== "read") {
        setViewMode("read", false);
      }
      if (els.editorAutocomplete) {
        els.editorAutocomplete.hidden = true;
      }
      updateSaveIndicator();
      renderNoteGuardrails(det.guardrails || [], det.content || "");
      renderMarkdownSafe(det.content || "", els.preview);
      renderContextPane(det);
      switchSurface("vault", pushURL);
      highlightActiveTreeItem(det.id);
      loadLocalEgoGraph(det.id);
    } catch (err) {
      els.docPath.textContent = `Note not found: ${selector}`;
    }
  }

  function renderNoteGuardrails(guards, rawMarkdown) {
    els.noteGuardBanner.replaceChildren();
    if (!guards || guards.length === 0 || />\s*\[!(important|warning|caution)\]/i.test(rawMarkdown || "")) {
      els.noteGuardBanner.hidden = true;
      return;
    }
    els.noteGuardBanner.hidden = false;
    const title = document.createElement("strong");
    title.textContent = `Active guardrails (${guards.length})`;
    els.noteGuardBanner.appendChild(title);
    for (const g of guards) {
      const p = document.createElement("p");
      p.className = "axl-callout-p";
      p.textContent = `${g.title}: ${g.body.slice(0, 220)}`;
      els.noteGuardBanner.appendChild(p);
    }
  }

  function highlightActiveTreeItem(activeID) {
    for (const btn of els.treeContainer.querySelectorAll(".axl-note-btn")) {
      btn.setAttribute("aria-current", btn.dataset.noteId === activeID ? "true" : "false");
    }
  }

  function setViewMode(mode, pushURL = true) {
    state.mode = mode;
    els.docStage.dataset.mode = mode;
    els.saveBtn.hidden = mode === "read" && !state.dirty;
    for (const b of document.querySelectorAll("[data-view-mode]")) {
      b.setAttribute("aria-pressed", b.dataset.viewMode === mode ? "true" : "false");
    }
    if (pushURL) {
      syncURL();
    }
  }

  function updateSaveIndicator() {
    els.saveStatus.dataset.dirty = state.dirty ? "true" : "false";
    els.saveStatus.textContent = state.dirty ? "Unsaved edits" : "Saved";
    els.saveBtn.hidden = state.mode === "read" && !state.dirty;
  }

  async function saveActiveNote() {
    if (!state.activeNote) return;
    els.saveStatus.textContent = "Saving…";
    const updated = await apiJSON("/api/v1/note", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        rel_path: state.activeNote.rel_path,
        content: els.editor.value,
      }),
    });
    state.activeNote = updated;
    state.dirty = false;
    state.knownCodeNames.clear();
    for (const c of updated.code_symbols || []) {
      state.knownCodeNames.set(c.name.toLowerCase(), c);
    }
    updateSaveIndicator();
    renderNoteGuardrails(updated.guardrails || [], els.editor.value);
    renderMarkdownSafe(els.editor.value, els.preview);
    renderContextPane(updated);
    loadLocalEgoGraph(updated.id);
    announce("Note saved and re-indexed");
  }

  function renderContextPane(det) {
    const staleRefs = det.stale_refs || [];
    if (els.ctxStaleSection) {
      els.ctxStaleSection.hidden = staleRefs.length === 0;
      els.ctxStaleCount.textContent = String(staleRefs.length);
      els.ctxStaleList.replaceChildren();
      for (const sr of staleRefs) {
        const li = document.createElement("li");
        const span = document.createElement("span");
        span.className = "axl-code-stale";
        span.textContent = `${sr} (missing in repos)`;
        li.appendChild(span);
        els.ctxStaleList.appendChild(li);
      }
    }

    const codes = det.code_symbols || [];
    els.ctxCodeCount.textContent = String(codes.length);
    els.ctxCodeList.replaceChildren();
    if (codes.length === 0) {
      els.ctxCodeList.appendChild(emptyItem("No woven AST symbols in this note."));
    } else {
      for (const c of codes) {
        const li = document.createElement("li");
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "axl-ctx-card";
        const t = document.createElement("span");
        t.className = "axl-ctx-card-title";
        t.textContent = `${c.name} (${c.kind})`;
        const m = document.createElement("span");
        m.className = "axl-ctx-card-meta";
        const shortFile = c.path.split("/").slice(-2).join("/");
        m.textContent = `${shortFile}:${c.line_start}` + (c.callers && c.callers.length ? ` / ${c.callers.length} callers` : "");
        btn.append(t, m);
        btn.addEventListener("click", () => inspectCodeSymbol(c.path, c.line_start, c.name));
        li.appendChild(btn);
        els.ctxCodeList.appendChild(li);
      }
    }

    renderNoteLinkList(det.backlinks || [], els.ctxBacklinkCount, els.ctxBacklinkList, "No incoming WikiLinks.");
    renderNoteLinkList(det.outlinks || [], els.ctxOutlinkCount, els.ctxOutlinkList, "No outgoing WikiLinks.");
  }

  function renderNoteLinkList(items, countEl, listEl, emptyMsg) {
    countEl.textContent = String(items.length);
    listEl.replaceChildren();
    if (items.length === 0) {
      listEl.appendChild(emptyItem(emptyMsg));
      return;
    }
    for (const it of items) {
      const li = document.createElement("li");
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "axl-ctx-card";
      const t = document.createElement("span");
      t.className = "axl-ctx-card-title axl-title-sans";
      t.textContent = it.title || it.name;
      const m = document.createElement("span");
      m.className = "axl-ctx-card-meta";
      m.textContent = it.rel_path || it.project || "";
      btn.append(t, m);
      btn.addEventListener("click", () => openNote(it.id, true));
      li.appendChild(btn);
      listEl.appendChild(li);
    }
  }

  function emptyItem(msg) {
    const li = document.createElement("li");
    const p = document.createElement("p");
    p.className = "axl-empty-hint";
    p.textContent = msg;
    li.appendChild(p);
    return li;
  }

  async function inspectCodeSymbol(filePath, line, symbolName) {
    try {
      setAgentState("busy", "Inspecting blast");
      const data = await apiJSON(`/api/v1/code?path=${encodeURIComponent(filePath)}&line=${line || 1}&symbol=${encodeURIComponent(symbolName || "")}`);
      state.inspectedSymbol = symbolName || data.file_name;
      els.codeTitle.textContent = symbolName ? `${symbolName} (${data.file_name})` : data.file_name;
      els.codeMeta.textContent = `${data.path} (lines ${data.line_start}-${data.line_end} of ${data.total_lines})`;

      els.codeBlast.replaceChildren();
      const callers = (data.blast && data.blast.callers) || [];
      const linkedNotes = (data.blast && data.blast.linked_notes) || [];
      if (callers.length > 0) {
        const p = document.createElement("p");
        p.className = "axl-blast-summary";
        p.textContent = `Blast radius (${callers.length} callers/references): ` + callers.slice(0, 8).map((c) => `${c.name}:${c.line_start}`).join(", ");
        els.codeBlast.appendChild(p);
      }
      if (linkedNotes.length > 0) {
        const pn = document.createElement("p");
        pn.className = "axl-blast-summary";
        pn.textContent = `Documented in notes: ` + linkedNotes.map((n) => n.title).join(", ");
        els.codeBlast.appendChild(pn);
      }

      els.codeSnippet.textContent = data.snippet || "";
      els.codeDialog.showModal();
      updateAgentReadyBadge();
    } catch (err) {
      updateAgentReadyBadge();
      window.alert(`Unable to inspect source: ${err.message}`);
    }
  }

  // Living Neural Connectome Engine (Cortical Lobes + Curved Organic Axons + Soma/Membrane + Traveling Action Potentials)
  function createNeuralConnectomeEngine(canvas, opts) {
    const ctx = canvas.getContext("2d");
    let nodes = [];
    let edges = [];
    let lobeAnchors = new Map();
    let nodeById = new Map();
    let adj = new Map();
    let width = 300;
    let height = 200;
    let dpr = 1;
    let camX = 0;
    let camY = 0;
    let scale = 1;
    let alpha = 0;
    let pulseUntil = 0;
    let pulseContinuous = !window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    let rafId = 0;
    let paused = false;
    let hovered = null;
    let selected = null;
    let draggingNode = null;
    let panning = false;
    let panStartX = 0;
    let panStartY = 0;
    let camOriginX = 0;
    let camOriginY = 0;
    let pointerDownPos = null;
    const activePointers = new Map();
    let pinchDist0 = 0;
    let pinchScale0 = 1;

    function syncSize() {
      const rect = canvas.getBoundingClientRect();
      if (rect.width < 10 || rect.height < 10) return false;
      dpr = Math.min(window.devicePixelRatio || 1, 2);
      width = rect.width;
      height = rect.height;
      canvas.width = Math.round(width * dpr);
      canvas.height = Math.round(height * dpr);
      return true;
    }

    function lobeKeyFor(n) {
      return n.layer || n.project || "Core";
    }

    function buildLobeTopology(rawNodes) {
      lobeAnchors = new Map();
      const counts = new Map();
      for (const n of rawNodes) {
        const k = lobeKeyFor(n);
        counts.set(k, (counts.get(k) || 0) + 1);
      }
      const keys = Array.from(counts.keys()).sort((a, b) => counts.get(b) - counts.get(a));
      const totalLobes = Math.max(keys.length, 1);
      const rx = Math.max(width * 0.34, 240);
      const ry = Math.max(height * 0.32, 180);

      keys.forEach((k, idx) => {
        if (totalLobes === 1) {
          lobeAnchors.set(k, { x: width / 2, y: height / 2, count: counts.get(k) });
        } else {
          const angle = (idx / totalLobes) * Math.PI * 2 - Math.PI / 2;
          const ring = idx === 0 && totalLobes > 5 ? 0.25 : 1.0;
          lobeAnchors.set(k, {
            x: width / 2 + Math.cos(angle) * rx * ring,
            y: height / 2 + Math.sin(angle) * ry * ring,
            count: counts.get(k),
          });
        }
      });
    }

    function setGraph(rawNodes, rawEdges, triggerPulse = true) {
      if (!syncSize()) {
        width = opts.mini ? 280 : 920;
        height = opts.mini ? 196 : 640;
      }
      buildLobeTopology(rawNodes);
      nodeById = new Map();
      adj = new Map();

      nodes = rawNodes.map((n, idx) => {
        const lobe = lobeAnchors.get(lobeKeyFor(n)) || { x: width / 2, y: height / 2 };
        const jitterAngle = ((hashString(n.id) % 360) / 180) * Math.PI;
        const jitterR = opts.mini ? 28 + (idx % 5) * 12 : 30 + (idx % 9) * 16;
        const somaR = opts.mini
          ? (n.hop === 0 ? 7.2 : 4.8)
          : Math.max(4.6, Math.min(14.5, 4.4 + Math.sqrt(n.degree || 1) * 1.2 + (n.hop === 0 ? 3.2 : 0)));

        const obj = {
          ...n,
          lobeKey: lobeKeyFor(n),
          x: n.hop === 0 && opts.mini ? width / 2 : lobe.x + Math.cos(jitterAngle) * jitterR,
          y: n.hop === 0 && opts.mini ? height / 2 : lobe.y + Math.sin(jitterAngle) * jitterR,
          vx: 0,
          vy: 0,
          r: somaR,
          pinned: n.hop === 0 && opts.mini,
        };
        nodeById.set(obj.id, obj);
        adj.set(obj.id, new Set());
        return obj;
      });

      edges = [];
      for (const e of rawEdges) {
        const s = nodeById.get(e.source);
        const t = nodeById.get(e.target);
        if (!s || !t) continue;
        const h = hashString(`${s.id}->${t.id}:${e.rel}`);
        const bend = (((h % 100) / 100) - 0.5) * 0.34;
        const phase = (h % 1000) / 1000;
        edges.push({
          source: s,
          target: t,
          rel: e.rel,
          weight: e.weight || 0.7,
          bend: Math.abs(bend) < 0.06 ? 0.12 : bend,
          phase,
        });
        adj.get(s.id).add(t.id);
        adj.get(t.id).add(s.id);
      }

      hovered = null;
      if (selected) {
        selected = nodeById.get(selected.id) || null;
      }

      alpha = 1.0;
      const warmSteps = opts.mini ? 55 : 75;
      for (let s = 0; s < warmSteps; s++) {
        stepPhysics();
      }
      fitView();
      if (triggerPulse) {
        fireSynapticWave(6500);
      }
      reheat(0.26);
    }

    function fireSynapticWave() {
      if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
        draw();
        return;
      }
      if (pulseContinuous) {
        start();
      }
    }

    function togglePulse() {
      if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
        pulseContinuous = false;
        draw();
        return false;
      }
      pulseContinuous = !pulseContinuous;
      if (pulseContinuous) {
        start();
      } else {
        pulseUntil = 0;
        draw();
      }
      return pulseContinuous;
    }

    function fitView() {
      syncSize();
      if (nodes.length === 0) {
        camX = 0;
        camY = 0;
        scale = 1;
        draw();
        return;
      }
      let minX = Infinity, maxX = -Infinity, minY = Infinity, maxY = -Infinity;
      for (const n of nodes) {
        if (n.x < minX) minX = n.x;
        if (n.x > maxX) maxX = n.x;
        if (n.y < minY) minY = n.y;
        if (n.y > maxY) maxY = n.y;
      }
      const spanX = Math.max(maxX - minX, 90);
      const spanY = Math.max(maxY - minY, 90);
      const pad = opts.mini ? 38 : 100;
      scale = Math.max(0.24, Math.min(1.65, Math.min((width - pad) / spanX, (height - pad) / spanY)));
      const cx = (minX + maxX) / 2;
      const cy = (minY + maxY) / 2;
      camX = width / 2 - cx * scale;
      camY = height / 2 - cy * scale;
      draw();
    }

    function reheat(val = 0.85) {
      alpha = Math.max(alpha, val);
      if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
        for (let i = 0; i < 80; i++) stepPhysics();
        alpha = 0;
        fitView();
        return;
      }
      start();
    }

    function tierIndexForNode(n) {
      const lr = (n.layer || "").toLowerCase();
      if (lr.startsWith("l1:") || n.kind === "note") return 0;
      if (lr.startsWith("l2:") || n.kind === "endpoint") return 1;
      if (lr.startsWith("l5:") || (n.path && (n.path.endsWith("_test.go") || n.path.includes(".test.") || n.path.includes(".spec.")))) return 4;
      if (lr.startsWith("l4:") || n.kind === "table") return 3;
      return 2;
    }

    function stepPhysics() {
      const nLen = nodes.length;
      if (nLen === 0) return;
      const isLayers = !opts.mini && state.graphLayout === "layers";
      const cx = width / 2;
      const cy = height / 2;
      const repulse = opts.mini ? 920 : isLayers ? 660 : 1450;

      for (let i = 0; i < nLen; i++) {
        const a = nodes[i];
        for (let j = i + 1; j < nLen; j++) {
          const b = nodes[j];
          let dx = b.x - a.x;
          let dy = b.y - a.y;
          let d2 = dx * dx + dy * dy;
          if (d2 < 4) {
            dx = (i % 2 === 0 ? 1 : -1) * 1.6;
            dy = (j % 2 === 0 ? 1 : -1) * 1.6;
            d2 = dx * dx + dy * dy;
          }
          if (d2 > 95000) continue;
          const sameLobe = a.lobeKey === b.lobeKey ? 0.82 : 1.18;
          const force = (repulse * sameLobe * alpha) / d2;
          const fx = dx * force;
          const fy = dy * force;
          if (!a.pinned && a !== draggingNode) {
            a.vx -= fx;
            a.vy -= fy;
          }
          if (!b.pinned && b !== draggingNode) {
            b.vx += fx;
            b.vy += fy;
          }
        }
      }

      for (const e of edges) {
        const a = e.source;
        const b = e.target;
        const dx = b.x - a.x;
        const dy = b.y - a.y;
        const dist = Math.sqrt(dx * dx + dy * dy) || 1;
        const isCrossWeave = e.rel === "documents_code" || e.rel === "queries_table" || e.rel === "calls_endpoint";
        const targetDist = opts.mini ? 62 : isCrossWeave ? 96 : 82;
        const k = (isCrossWeave ? 0.048 : 0.036) * (e.weight || 0.75);
        const f = (dist - targetDist) * k * alpha;
        const fx = (dx / dist) * f;
        const fy = (dy / dist) * f;
        if (!a.pinned && a !== draggingNode) {
          a.vx += fx;
          a.vy += fy;
        }
        if (!b.pinned && b !== draggingNode) {
          b.vx -= fx;
          b.vy -= fy;
        }
      }

      const laneTop = 64;
      const laneSpan = Math.max(height - 128, 280);
      for (const n of nodes) {
        if (n.pinned || n === draggingNode) continue;
        if (isLayers) {
          const tier = tierIndexForNode(n);
          const targetY = laneTop + (tier / 4) * laneSpan;
          n.vy += (targetY - n.y) * 0.16 * alpha;
          n.vx += (cx - n.x) * 0.009 * alpha;
        } else if (!opts.mini) {
          const lobe = lobeAnchors.get(n.lobeKey);
          if (lobe) {
            n.vx += (lobe.x - n.x) * 0.036 * alpha;
            n.vy += (lobe.y - n.y) * 0.036 * alpha;
          } else {
            n.vx += (cx - n.x) * 0.014 * alpha;
            n.vy += (cy - n.y) * 0.014 * alpha;
          }
        } else {
          n.vx += (cx - n.x) * 0.018 * alpha;
          n.vy += (cy - n.y) * 0.018 * alpha;
        }
        n.vx *= 0.77;
        n.vy *= 0.77;
        n.x += n.vx;
        n.y += n.vy;
      }

      alpha *= 0.962;
    }

    function edgeControlPoint(e) {
      const sx = e.source.x;
      const sy = e.source.y;
      const tx = e.target.x;
      const ty = e.target.y;
      const mx = (sx + tx) / 2;
      const my = (sy + ty) / 2;
      const dx = tx - sx;
      const dy = ty - sy;
      return {
        cx: mx - dy * e.bend,
        cy: my + dx * e.bend,
      };
    }

    function quadBezierPoint(sx, sy, cx, cy, tx, ty, t) {
      const inv = 1 - t;
      return {
        x: inv * inv * sx + 2 * inv * t * cx + t * t * tx,
        y: inv * inv * sy + 2 * inv * t * cy + t * t * ty,
      };
    }

    function tick(now) {
      rafId = 0;
      if (paused) return;
      const pulsing = pulseContinuous || now < pulseUntil;
      if (alpha > 0.007) {
        stepPhysics();
      } else {
        alpha = 0;
      }
      draw(now);
      if (alpha > 0.007 || pulsing) {
        rafId = window.requestAnimationFrame(tick);
      }
    }

    function start() {
      if (paused || rafId) return;
      rafId = window.requestAnimationFrame(tick);
    }

    function stop() {
      if (rafId) {
        window.cancelAnimationFrame(rafId);
        rafId = 0;
      }
    }

    function screenToWorld(sx, sy) {
      return {
        x: (sx - camX) / scale,
        y: (sy - camY) / scale,
      };
    }

    function hitTest(sx, sy) {
      const w = screenToWorld(sx, sy);
      for (let i = nodes.length - 1; i >= 0; i--) {
        const n = nodes[i];
        const hitR = n.r + 5 / scale;
        const dx = w.x - n.x;
        const dy = w.y - n.y;
        if (dx * dx + dy * dy <= hitR * hitR) {
          return n;
        }
      }
      return null;
    }

    function draw(now = performance.now()) {
      if (!syncSize()) return;
      const pal = readCanvasPalette();
      const isLayers = !opts.mini && state.graphLayout === "layers";
      const hasActivatedCrawl = !opts.mini && state.activatedSet.size > 0;
      const pulsing = pulseContinuous || now < pulseUntil;

      ctx.save();
      ctx.scale(dpr, dpr);
      ctx.clearRect(0, 0, width, height);

      ctx.save();
      ctx.translate(camX, camY);
      ctx.scale(scale, scale);

      // 1. Cortical Brain Lobes (Soft Nebulae & Region Labels) or 5-Layer Cortical Blueprint Swimlanes
      if (isLayers) {
        const tierNames = [
          "L1: Intent & Guardrails (.md)",
          "L2: Entry Surface (HTTP / CLI)",
          "L3: Core Logic (Handlers / Services)",
          "L4: Data & Persistence (SQL Tables)",
          "L5: Verification (Automated Tests)",
        ];
        const laneTop = 64;
        const laneSpan = Math.max(height - 128, 280);
        ctx.font = `600 11.5px ${pal.fontSans}`;
        ctx.fillStyle = pal.inkMuted;
        ctx.strokeStyle = pal.border;
        ctx.lineWidth = 1 / scale;
        for (let t = 0; t < tierNames.length; t++) {
          const y = laneTop + (t / (tierNames.length - 1)) * laneSpan;
          ctx.beginPath();
          ctx.setLineDash([4 / scale, 4 / scale]);
          ctx.moveTo(-600, y);
          ctx.lineTo(width + 600, y);
          ctx.stroke();
          ctx.setLineDash([]);
          ctx.fillText(tierNames[t], -140, y - 8);
        }
      } else if (!opts.mini && nodes.length >= 6) {
        const lobeCentroids = new Map();
        for (const n of nodes) {
          let entry = lobeCentroids.get(n.lobeKey);
          if (!entry) {
            entry = { sumX: 0, sumY: 0, count: 0 };
            lobeCentroids.set(n.lobeKey, entry);
          }
          entry.sumX += n.x;
          entry.sumY += n.y;
          entry.count++;
        }

        for (const [lobeName, c] of lobeCentroids.entries()) {
          if (c.count < 3) continue;
          const lx = c.sumX / c.count;
          const ly = c.sumY / c.count;
          const auraR = Math.min(240, 68 + Math.sqrt(c.count) * 26);
          const grad = ctx.createRadialGradient(lx, ly, auraR * 0.12, lx, ly, auraR);
          grad.addColorStop(0, pal.lobeAura);
          grad.addColorStop(1, "transparent");
          ctx.fillStyle = grad;
          ctx.beginPath();
          ctx.arc(lx, ly, auraR, 0, Math.PI * 2);
          ctx.fill();

          if (scale < 1.35) {
            const shortLobe = lobeName.length > 32 ? `${lobeName.slice(0, 30)}…` : lobeName;
            ctx.font = `600 ${Math.max(10, 11.5 / Math.sqrt(scale))}px ${pal.fontSans}`;
            ctx.fillStyle = pal.inkMuted;
            const tw = ctx.measureText(shortLobe).width;
            ctx.fillText(shortLobe, lx - tw / 2, ly - auraR * 0.55);
          }
        }
      }

      const focusNode = hovered || selected;
      const focusNeighbors = focusNode ? adj.get(focusNode.id) : null;
      const hlQuery = (!opts.mini && state.graphHighlight.trim().toLowerCase()) || "";

      // 2. Curved Organic Neural Axons & Traveling Synaptic Action Potentials
      for (const e of edges) {
        const bothCrawled = hasActivatedCrawl && state.activatedSet.has(e.source.id) && state.activatedSet.has(e.target.id);
        const connectedToFocus =
          focusNode && (e.source.id === focusNode.id || e.target.id === focusNode.id);
        const activeEdge = hasActivatedCrawl ? bothCrawled || connectedToFocus : !focusNode || connectedToFocus;

        const isWeave =
          e.rel === "documents_code" ||
          e.rel === "queries_table" ||
          e.rel === "calls_endpoint" ||
          e.rel === "provides_endpoint";

        const cp = edgeControlPoint(e);

        // Outer myelin aura on active cross-domain weave axons
        if (activeEdge && (isWeave || connectedToFocus || bothCrawled)) {
          ctx.save();
          ctx.globalAlpha = 0.24;
          ctx.strokeStyle = isWeave ? pal.edgeWeave : pal.edgeWiki;
          ctx.lineWidth = (3.4 * (e.weight || 0.8)) / scale;
          ctx.beginPath();
          ctx.moveTo(e.source.x, e.source.y);
          ctx.quadraticCurveTo(cp.cx, cp.cy, e.target.x, e.target.y);
          ctx.stroke();
          ctx.restore();
        }

        ctx.beginPath();
        if (!activeEdge) {
          ctx.strokeStyle = pal.edgeDim;
          ctx.lineWidth = 0.75 / scale;
        } else if (isWeave) {
          ctx.strokeStyle = pal.edgeWeave;
          ctx.lineWidth = ((focusNode || bothCrawled ? 2.1 : 1.45) * (e.weight || 0.85)) / scale;
        } else if (e.rel === "wikilink" || e.rel === "related" || e.rel === "cites") {
          ctx.strokeStyle = pal.edgeWiki;
          ctx.lineWidth = (focusNode || bothCrawled ? 1.85 : 1.2) / scale;
        } else {
          ctx.strokeStyle = pal.edgeCall;
          ctx.lineWidth = (focusNode || bothCrawled ? 1.4 : 0.95) / scale;
        }

        ctx.moveTo(e.source.x, e.source.y);
        ctx.quadraticCurveTo(cp.cx, cp.cy, e.target.x, e.target.y);
        ctx.stroke();

        // Firing Synaptic Impulse Particle traveling along active curved axons
        const shouldFire =
          pulsing &&
          activeEdge &&
          (connectedToFocus || bothCrawled || isWeave || e.rel === "wikilink" || opts.mini || nodes.length <= 500);

        if (shouldFire) {
          const t = ((now * 0.00042 + e.phase) % 1 + 1) % 1;
          const pt = quadBezierPoint(e.source.x, e.source.y, cp.cx, cp.cy, e.target.x, e.target.y, t);
          const pr = (connectedToFocus || bothCrawled ? 2.8 : 2.0) / Math.sqrt(scale);

          ctx.beginPath();
          ctx.arc(pt.x, pt.y, pr * 2.1, 0, Math.PI * 2);
          ctx.fillStyle = pal.somaHalo;
          ctx.fill();

          ctx.beginPath();
          ctx.arc(pt.x, pt.y, pr, 0, Math.PI * 2);
          ctx.fillStyle = pal.pulseCore;
          ctx.fill();
        }
      }

      // 3. Biological Neuron Somas, Dendritic Membranes, Complexity Rings, & Nuclei
      for (const n of nodes) {
        const isFocus = focusNode && n.id === focusNode.id;
        const isNeighbor = focusNeighbors && focusNeighbors.has(n.id);
        const isCrawled = hasActivatedCrawl && state.activatedSet.has(n.id);
        const matchesSearch =
          hlQuery &&
          ((n.title || "").toLowerCase().includes(hlQuery) ||
            (n.name || "").toLowerCase().includes(hlQuery) ||
            (n.lobeKey || "").toLowerCase().includes(hlQuery));

        const dimmed =
          (hasActivatedCrawl && !isCrawled && !isFocus && !isNeighbor) ||
          (!hasActivatedCrawl && focusNode && !isFocus && !isNeighbor) ||
          (hlQuery && !matchesSearch && !isFocus);

        ctx.globalAlpha = dimmed ? 0.18 : 1;

        // Dendritic membrane aura on hub / seed / active neurons
        if (!dimmed && (isFocus || isCrawled || n.hop === 0 || n.degree >= 5)) {
          const haloR = n.r * (isFocus || isCrawled ? 2.6 : 2.0);
          const hGrad = ctx.createRadialGradient(n.x, n.y, n.r * 0.4, n.x, n.y, haloR);
          hGrad.addColorStop(0, pal.somaHalo);
          hGrad.addColorStop(1, "transparent");
          ctx.fillStyle = hGrad;
          ctx.beginPath();
          ctx.arc(n.x, n.y, haloR, 0, Math.PI * 2);
          ctx.fill();
        }

        // Complexity outer synaptic ring for complex modules/functions
        if (!dimmed && n.complexity === "complex") {
          ctx.beginPath();
          ctx.arc(n.x, n.y, n.r + 2.6 / scale, 0, Math.PI * 2);
          ctx.strokeStyle = colorForKind(pal, n.kind);
          ctx.lineWidth = 1.1 / scale;
          ctx.stroke();
        }

        // Main Neuron Soma
        ctx.beginPath();
        ctx.arc(n.x, n.y, n.r, 0, Math.PI * 2);
        ctx.fillStyle = colorForKind(pal, n.kind);
        ctx.fill();

        if (isFocus || isCrawled || n.hop === 0 || matchesSearch) {
          ctx.lineWidth = 1.8 / scale;
          ctx.strokeStyle = pal.ink;
          ctx.stroke();

          // Bright intracellular nucleus
          ctx.beginPath();
          ctx.arc(n.x, n.y, Math.max(1.6, n.r * 0.36), 0, Math.PI * 2);
          ctx.fillStyle = pal.pulseCore;
          ctx.fill();
        }

        const showLabel =
          isFocus ||
          isNeighbor ||
          isCrawled ||
          matchesSearch ||
          n.hop === 0 ||
          (opts.mini && nodes.length <= 18) ||
          (!opts.mini && (scale > 0.95 || n.degree >= 7 || n.kind === "endpoint" || n.kind === "table"));

        if (showLabel && !dimmed) {
          const rawLabel = n.kind === "note" ? n.title || n.name : n.name;
          const label = rawLabel.length > 28 ? `${rawLabel.slice(0, 26)}…` : rawLabel;
          const fontSize = Math.max(9.5, Math.min(12, 10.8 / Math.sqrt(scale)));
          ctx.font = `${isFocus || isCrawled ? "600" : "500"} ${fontSize}px ${n.kind === "note" ? pal.fontSans : pal.fontMono}`;
          const tw = ctx.measureText(label).width;
          const lx = n.x - tw / 2;
          const ly = n.y + n.r + fontSize + 3;

          ctx.fillStyle = pal.labelBg;
          ctx.beginPath();
          ctx.roundRect(lx - 4, ly - fontSize, tw + 8, fontSize + 4, 4 / scale);
          ctx.fill();
          ctx.fillStyle = pal.ink;
          ctx.fillText(label, lx, ly);
        }
      }

      ctx.globalAlpha = 1;
      ctx.restore();

      // Canvas Hover HUD Pill
      if (hovered && !opts.mini) {
        const layerPart = hovered.layer ? ` / ${hovered.layer}` : "";
        const title = `[${hovered.kind}] ${hovered.kind === "note" ? hovered.title || hovered.name : hovered.name}${layerPart} (${hovered.degree} synapses)`;
        ctx.font = `600 12px ${pal.fontSans}`;
        const tw = Math.min(width - 32, ctx.measureText(title).width + 24);
        ctx.fillStyle = pal.surface;
        ctx.strokeStyle = pal.border;
        ctx.lineWidth = 1;
        ctx.beginPath();
        ctx.roundRect(16, 16, tw, 28, 6);
        ctx.fill();
        ctx.stroke();
        ctx.fillStyle = pal.ink;
        ctx.fillText(title, 28, 34, tw - 24);
      }

      ctx.restore();
    }

    canvas.addEventListener("pointerdown", (ev) => {
      canvas.setPointerCapture(ev.pointerId);
      const rect = canvas.getBoundingClientRect();
      const sx = ev.clientX - rect.left;
      const sy = ev.clientY - rect.top;
      activePointers.set(ev.pointerId, { x: sx, y: sy });

      if (activePointers.size === 2) {
        const pts = Array.from(activePointers.values());
        pinchDist0 = Math.hypot(pts[1].x - pts[0].x, pts[1].y - pts[0].y) || 1;
        pinchScale0 = scale;
        draggingNode = null;
        panning = false;
        return;
      }

      pointerDownPos = { x: sx, y: sy };
      const hit = hitTest(sx, sy);
      if (hit) {
        draggingNode = hit;
        reheat(0.32);
      } else {
        panning = true;
        panStartX = sx;
        panStartY = sy;
        camOriginX = camX;
        camOriginY = camY;
      }
    });

    canvas.addEventListener("pointermove", (ev) => {
      const rect = canvas.getBoundingClientRect();
      const sx = ev.clientX - rect.left;
      const sy = ev.clientY - rect.top;
      if (activePointers.has(ev.pointerId)) {
        activePointers.set(ev.pointerId, { x: sx, y: sy });
      }

      if (activePointers.size === 2) {
        const pts = Array.from(activePointers.values());
        const dist = Math.hypot(pts[1].x - pts[0].x, pts[1].y - pts[0].y) || 1;
        const midX = (pts[0].x + pts[1].x) / 2;
        const midY = (pts[0].y + pts[1].y) / 2;
        const nextScale = Math.max(0.2, Math.min(3.5, pinchScale0 * (dist / pinchDist0)));
        camX = midX - ((midX - camX) / scale) * nextScale;
        camY = midY - ((midY - camY) / scale) * nextScale;
        scale = nextScale;
        draw();
        return;
      }

      if (draggingNode) {
        const w = screenToWorld(sx, sy);
        draggingNode.x = w.x;
        draggingNode.y = w.y;
        draggingNode.pinned = true;
        reheat(0.22);
        draw();
      } else if (panning) {
        camX = camOriginX + (sx - panStartX);
        camY = camOriginY + (sy - panStartY);
        draw();
      } else {
        const hit = hitTest(sx, sy);
        if (hit !== hovered) {
          hovered = hit;
          if (hit) fireSynapticWave(3200);
          else draw();
        }
      }
    });

    const endPointer = (ev) => {
      activePointers.delete(ev.pointerId);
      const rect = canvas.getBoundingClientRect();
      const sx = ev.clientX - rect.left;
      const sy = ev.clientY - rect.top;

      if (pointerDownPos && Math.hypot(sx - pointerDownPos.x, sy - pointerDownPos.y) < 5) {
        const hit = hitTest(sx, sy);
        if (hit && opts.onSelectNode) {
          selected = hit;
          fireSynapticWave(5500);
          opts.onSelectNode(hit, edges);
          draw();
        } else if (!hit && !opts.mini) {
          selected = null;
          state.activatedSet.clear();
          draw();
        }
      }
      draggingNode = null;
      panning = false;
      pointerDownPos = null;
    };

    canvas.addEventListener("pointerup", endPointer);
    canvas.addEventListener("pointercancel", endPointer);

    canvas.addEventListener(
      "wheel",
      (ev) => {
        ev.preventDefault();
        const rect = canvas.getBoundingClientRect();
        const sx = ev.clientX - rect.left;
        const sy = ev.clientY - rect.top;
        const factor = ev.deltaY < 0 ? 1.12 : 0.89;
        const nextScale = Math.max(0.2, Math.min(3.6, scale * factor));
        camX = sx - ((sx - camX) / scale) * nextScale;
        camY = sy - ((sy - camY) / scale) * nextScale;
        scale = nextScale;
        draw();
      },
      { passive: false }
    );

    const hostContainer = opts.container;
    if (hostContainer) {
      hostContainer.addEventListener("contentvisibilityautostatechange", (event) => {
        paused = Boolean(event.skipped);
        if (paused) {
          stop();
        } else if (alpha > 0.007 || pulseContinuous || performance.now() < pulseUntil) {
          start();
        } else {
          draw();
        }
      });

      if (!("contentVisibility" in document.documentElement.style) && "IntersectionObserver" in window) {
        const io = new IntersectionObserver(
          (entries) => {
            for (const entry of entries) {
              paused = !entry.isIntersecting;
              if (paused) stop();
              else if (alpha > 0.007 || pulseContinuous || performance.now() < pulseUntil) start();
              else draw();
            }
          },
          { rootMargin: "200px" }
        );
        io.observe(hostContainer);
      }
    }

    if ("ResizeObserver" in window) {
      const ro = new ResizeObserver(() => {
        if (!paused) draw();
      });
      ro.observe(canvas);
    }

    return {
      setGraph,
      fitView,
      reheat,
      fireSynapticWave,
      togglePulse,
      start,
      draw,
      stop,
      resizeAndDraw: () => {
        syncSize();
        draw();
      },
      zoomBy: (factor) => {
        const cx = width / 2;
        const cy = height / 2;
        const next = Math.max(0.2, Math.min(3.6, scale * factor));
        camX = cx - ((cx - camX) / scale) * next;
        camY = cy - ((cy - camY) / scale) * next;
        scale = next;
        draw();
      },
    };
  }

  const localGraphEngine = createNeuralConnectomeEngine(els.localCanvas, {
    mini: true,
    container: els.localGraphBox,
    onSelectNode: (node) => {
      if (node.kind === "note") {
        openNote(node.id, true);
      } else if (node.path) {
        inspectCodeSymbol(node.path, node.line_start, node.name);
      }
    },
  });

  const mainGraphEngine = createNeuralConnectomeEngine(els.graphCanvas, {
    mini: false,
    container: els.graphCanvasWrap,
    onSelectNode: (node, allEdges) => {
      switchGraphPanel("inspector");
      renderGraphInspector(node, allEdges);
    },
  });

  async function loadLocalEgoGraph(noteID) {
    try {
      const gp = await apiJSON(`/api/v1/graph?focus=${encodeURIComponent(noteID)}&limit=36`);
      localGraphEngine.setGraph(gp.nodes || [], gp.edges || [], true);
    } catch (_) {}
  }

  async function loadMainGraph() {
    setAgentState("busy", "Firing connectome");
    const kinds = Array.from(state.enabledKinds).join(",");
    const params = new URLSearchParams();
    if (state.projectLock) params.set("project", state.projectLock);
    const effectiveFocus = state.graphLayout === "drift" && !state.graphFocus ? "__drift__" : state.graphFocus;
    if (effectiveFocus) params.set("focus", effectiveFocus);
    if (kinds) params.set("kinds", kinds);
    params.set("limit", effectiveFocus ? "180" : "280");

    try {
      const gp = await apiJSON(`/api/v1/graph?${params.toString()}`);
      state.graphData = gp;
      els.graphResetFocusBtn.hidden = !state.graphFocus && state.activatedSet.size === 0 && state.graphLayout !== "drift";
      els.graphStatsReadout.textContent = `${(gp.nodes || []).length} neurons / ${(gp.edges || []).length} synapses`;
      renderBlueprintPanel(gp.layers || [], gp.tours || []);
      mainGraphEngine.setGraph(gp.nodes || [], gp.edges || [], true);
      updateAgentReadyBadge();
    } catch (err) {
      updateAgentReadyBadge();
    }
  }

  function focusInMainGraph(target) {
    state.graphFocus = target;
    state.activatedSet.clear();
    switchSurface("graph", true);
  }

  function renderGraphInspector(node, simEdges) {
    state.selectedGraphNode = node;
    const compTag = node.complexity ? ` / ${node.complexity}` : "";
    els.gnKindBadge.textContent = `${node.kind}${compTag}`;
    els.gnTitle.textContent = node.kind === "note" ? node.title || node.name : node.name;
    els.gnSummary.textContent =
      node.summary ||
      (node.layer ? `Cortical layer: ${node.layer} (${node.project})` : `Project scope: ${node.project}`);
    els.gnPath.textContent = node.rel_path || `${node.path}${node.line_start ? ":" + node.line_start : ""}`;
    els.gnActions.hidden = false;
    els.gnPrimaryBtn.textContent = node.kind === "note" ? "Open note in reader" : "Inspect source & blast";

    const neighbors = [];
    for (const e of simEdges) {
      if (e.source.id === node.id) {
        neighbors.push({ peer: e.target, rel: e.rel });
      } else if (e.target.id === node.id) {
        neighbors.push({ peer: e.source, rel: e.rel });
      }
    }

    els.gnDegreePill.textContent = String(neighbors.length);
    els.gnNeighborsList.replaceChildren();
    if (neighbors.length === 0) {
      els.gnNeighborsList.appendChild(emptyItem("No visible synapses in current filter."));
      return;
    }
    for (const nb of neighbors.slice(0, 36)) {
      const li = document.createElement("li");
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "axl-ctx-card";
      const t = document.createElement("span");
      t.className = "axl-ctx-card-title";
      t.textContent = nb.peer.kind === "note" ? nb.peer.title || nb.peer.name : nb.peer.name;
      const m = document.createElement("span");
      m.className = "axl-ctx-card-meta";
      m.textContent = `${nb.rel} (${nb.peer.kind})`;
      btn.append(t, m);
      btn.addEventListener("click", () => {
        if (nb.peer.kind === "note") {
          openNote(nb.peer.id, true);
        } else {
          inspectCodeSymbol(nb.peer.path, nb.peer.line_start, nb.peer.name);
        }
      });
      li.appendChild(btn);
      els.gnNeighborsList.appendChild(li);
    }
  }

  // 5-Layer Cortical Blueprint & Synaptic Walkthrough Stepper
  function activateWalkthroughStep(idx) {
    if (!state.tours || state.tours.length === 0) return;
    const bounded = ((idx % state.tours.length) + state.tours.length) % state.tours.length;
    state.tourIdx = bounded;
    const step = state.tours[bounded];
    els.bpStepReadout.textContent = `Step ${bounded + 1} / ${state.tours.length}`;
    state.activatedSet = new Set(step.node_ids || []);
    if (step.node_ids && step.node_ids.length > 0) {
      state.graphFocus = step.node_ids[0];
      loadMainGraph();
    } else {
      mainGraphEngine.fireSynapticWave(6500);
    }
    els.graphResetFocusBtn.hidden = false;
  }

  function renderBlueprintPanel(layers, tours) {
    state.tours = tours || [];
    if (state.tourIdx >= state.tours.length) {
      state.tourIdx = -1;
    }
    els.bpTourCount.textContent = String(state.tours.length);
    els.bpStepReadout.textContent =
      state.tourIdx >= 0 && state.tours.length > 0
        ? `Step ${state.tourIdx + 1} / ${state.tours.length}`
        : state.tours.length > 0
          ? `${state.tours.length} flows ready`
          : "No flows";

    els.bpTourList.replaceChildren();
    if (state.tours.length === 0) {
      els.bpTourList.appendChild(emptyItem("No walkthrough flows indexed in current scope."));
    } else {
      state.tours.forEach((step, idx) => {
        const li = document.createElement("li");
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "axl-ctx-card";
        const t = document.createElement("span");
        t.className = "axl-ctx-card-title axl-title-sans";
        t.textContent = `[${step.project}] ${step.title}`;
        const m = document.createElement("span");
        m.className = "axl-ctx-card-meta";
        m.textContent = (step.description || "").replaceAll("->", " to ");
        btn.append(t, m);
        btn.addEventListener("click", () => activateWalkthroughStep(idx));
        li.appendChild(btn);
        els.bpTourList.appendChild(li);
      });
    }

    els.bpLayerCount.textContent = String(layers.length);
    els.bpLayerList.replaceChildren();
    if (layers.length === 0) {
      els.bpLayerList.appendChild(emptyItem("No cortical layers indexed in current scope."));
    } else {
      for (const lr of layers) {
        const li = document.createElement("li");
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "axl-ctx-card";
        const t = document.createElement("span");
        t.className = "axl-ctx-card-title axl-title-sans";
        t.textContent = `${lr.name} (${(lr.node_ids || []).length})`;
        const m = document.createElement("span");
        m.className = "axl-ctx-card-meta";
        m.textContent = `${lr.project}: ${lr.description}`;
        btn.append(t, m);
        btn.addEventListener("click", () => {
          state.activatedSet = new Set(lr.node_ids || []);
          state.graphFocus = lr.id;
          loadMainGraph();
        });
        li.appendChild(btn);
        els.bpLayerList.appendChild(li);
      }
    }
  }

  async function loadDriftRadar() {
    const params = new URLSearchParams();
    if (state.projectLock) params.set("project", state.projectLock);
    try {
      const rep = await apiJSON(`/api/v1/drift?${params.toString()}`);
      state.driftReport = rep;
      if (state.graphLayout === "drift") {
        state.activatedSet = new Set(rep.activated_ids || []);
        mainGraphEngine.fireSynapticWave(6000);
        mainGraphEngine.draw();
      }
      renderDriftPanel(rep);
    } catch (_) {}
  }

  function renderDriftPanel(rep) {
    const dirty = rep.dirty_files || [];
    const broken = rep.broken_synapses || [];
    const untested = rep.unguarded_critical || [];

    els.driftGitCount.textContent = String(dirty.length);
    els.driftGitList.replaceChildren();
    if (dirty.length === 0) {
      els.driftGitList.appendChild(emptyItem("Working trees clean across indexed repositories."));
    } else {
      for (const df of dirty) {
        const li = document.createElement("li");
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "axl-ctx-card";
        const t = document.createElement("span");
        t.className = "axl-ctx-card-title";
        t.textContent = `[${df.status}] ${df.project}/${df.rel_path}`;
        const m = document.createElement("span");
        m.className = "axl-ctx-card-meta";
        const testHint = df.related_tests && df.related_tests.length ? ` / tests: ${df.related_tests.join(", ")}` : "";
        m.textContent = (df.symbols && df.symbols.length ? `symbols: ${df.symbols.join(", ")}` : "modified file") + testHint;
        btn.append(t, m);
        btn.addEventListener("click", () => {
          if (df.abs_path && !df.rel_path.endsWith(".md")) {
            inspectCodeSymbol(df.abs_path, 1, df.rel_path.split("/").pop());
          }
        });
        li.appendChild(btn);
        els.driftGitList.appendChild(li);
      }
    }

    els.driftDocCount.textContent = String(broken.length);
    els.driftDocList.replaceChildren();
    if (broken.length === 0) {
      els.driftDocList.appendChild(emptyItem("All cited source files resolve to live code."));
    } else {
      for (const bs of broken) {
        const li = document.createElement("li");
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "axl-ctx-card";
        const t = document.createElement("span");
        t.className = "axl-ctx-card-title axl-title-sans";
        t.textContent = bs.note_title;
        const m = document.createElement("span");
        m.className = "axl-ctx-card-meta";
        m.textContent = `Missing ref at line ${bs.line}: ${bs.missing}`;
        btn.append(t, m);
        btn.addEventListener("click", () => openNote(bs.note_id, true));
        li.appendChild(btn);
        els.driftDocList.appendChild(li);
      }
    }

    els.driftUntestedCount.textContent = String(untested.length);
    els.driftUntestedList.replaceChildren();
    if (untested.length === 0) {
      els.driftUntestedList.appendChild(emptyItem("All endpoint and SQL packages have adjacent tests."));
    } else {
      for (const ch of untested) {
        const li = document.createElement("li");
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "axl-ctx-card";
        const t = document.createElement("span");
        t.className = "axl-ctx-card-title";
        t.textContent = `${ch.name} (${ch.project})`;
        const m = document.createElement("span");
        m.className = "axl-ctx-card-meta";
        m.textContent = `${ch.path.split("/").slice(-2).join("/")}:${ch.line_start} / no package test`;
        btn.append(t, m);
        btn.addEventListener("click", () => inspectCodeSymbol(ch.path, ch.line_start, ch.name));
        li.appendChild(btn);
        els.driftUntestedList.appendChild(li);
      }
    }
  }

  // Synaptic Path-Finder (A to B) inside Connectome View
  async function runNeuralPathFinder(fromQ, toQ) {
    setAgentState("busy", "Tracing pathway");
    try {
      const pr = await apiJSON(`/api/v1/path?from=${encodeURIComponent(fromQ)}&to=${encodeURIComponent(toQ)}`);
      els.graphPathResults.replaceChildren();
      if (!pr.found || !pr.nodes || pr.nodes.length === 0) {
        els.graphPathResults.appendChild(emptyItem("No synaptic bridge found between those two targets."));
        updateAgentReadyBadge();
        return;
      }

      state.activatedSet = new Set(pr.nodes.map((n) => n.id));
      els.graphResetFocusBtn.hidden = false;
      els.graphStatsReadout.textContent = `Pathway: ${pr.nodes.length} neurons / ${pr.hops} hops`;
      mainGraphEngine.setGraph(pr.nodes, pr.edges || [], true);

      for (const n of pr.nodes) {
        const li = document.createElement("li");
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "axl-ctx-card";
        const t = document.createElement("span");
        t.className = "axl-ctx-card-title";
        t.textContent = `Hop ${n.hop}: ${n.kind === "note" ? n.title || n.name : n.name}`;
        const m = document.createElement("span");
        m.className = "axl-ctx-card-meta";
        m.textContent = `${n.kind} in ${n.project}`;
        btn.append(t, m);
        btn.addEventListener("click", () => {
          if (n.kind === "note") openNote(n.id, true);
          else inspectCodeSymbol(n.path, n.line_start, n.name);
        });
        li.appendChild(btn);
        els.graphPathResults.appendChild(li);
      }
      updateAgentReadyBadge();
    } catch (err) {
      updateAgentReadyBadge();
    }
  }

  // Stage 4: Universal Agent God-Mode Hub (Harnesses + Directives + 3-Hop Context Packet)
  async function loadAgentHubData() {
    const dirParams = new URLSearchParams();
    if (state.projectLock) dirParams.set("project", state.projectLock);
    try {
      const [hRep, dRes] = await Promise.all([
        apiJSON("/api/v1/harness"),
        apiJSON(`/api/v1/directives?${dirParams.toString()}`),
      ]);
      state.harnessReport = hRep;
      state.directives = dRes.directives || [];
      renderHarnessCards(hRep);
      renderDirectivesList(state.directives);
    } catch (_) {}
  }

  function renderHarnessCards(rep) {
    const adapters = rep.adapters || [];
    const detectedCount = adapters.filter((a) => a.detected).length;
    const syncedCount = adapters.filter((a) => a.synced).length;
    els.harnessMeta.textContent = `${detectedCount} detected locally / ${syncedCount} bootstrap-synced in ${rep.target_dir}`;
    els.harnessGrid.replaceChildren();

    for (const a of adapters) {
      const card = document.createElement("div");
      card.className = "axl-harness-card";

      const topWrap = document.createElement("div");
      const head = document.createElement("div");
      head.className = "axl-harness-top";
      const h3 = document.createElement("h3");
      h3.className = "axl-harness-title";
      h3.textContent = a.name;
      const badge = document.createElement("span");
      badge.className = "axl-count-pill";
      badge.textContent = a.synced ? "Synced" : a.detected ? "Detected" : "Ready";
      head.append(h3, badge);

      const pMod = document.createElement("p");
      pMod.className = "axl-harness-sub";
      pMod.textContent = `${a.models} (${a.detect_reason})`;

      const pBoot = document.createElement("p");
      pBoot.className = "axl-harness-sub";
      pBoot.textContent = `Target: ${a.bootstrap_file} / ${a.config_format}`;
      topWrap.append(head, pMod, pBoot);

      const actions = document.createElement("div");
      actions.className = "axl-harness-actions";

      const copyCfgBtn = document.createElement("button");
      copyCfgBtn.type = "button";
      copyCfgBtn.className = "axl-btn axl-btn-compact";
      copyCfgBtn.textContent = "Copy config";
      copyCfgBtn.addEventListener("click", async () => {
        try {
          await navigator.clipboard.writeText(a.config_snippet);
          announce(`Copied ${a.name} configuration`);
        } catch (_) {
          announce("Clipboard copy failed");
        }
      });

      const copyBootBtn = document.createElement("button");
      copyBootBtn.type = "button";
      copyBootBtn.className = "axl-btn axl-btn-ghost axl-btn-compact";
      copyBootBtn.textContent = "Copy CLI boot";
      copyBootBtn.addEventListener("click", async () => {
        try {
          await navigator.clipboard.writeText(a.boot_command);
          announce(`Copied ${a.name} CLI boot command`);
        } catch (_) {
          announce("Clipboard copy failed");
        }
      });

      actions.append(copyCfgBtn, copyBootBtn);
      card.append(topWrap, actions);
      els.harnessGrid.appendChild(card);
    }
  }

  function renderDirectivesList(dirs) {
    els.directivesCount.textContent = String(dirs.length);
    els.directivesList.replaceChildren();
    if (dirs.length === 0) {
      els.directivesList.appendChild(emptyItem("No standing directives saved yet."));
      return;
    }
    for (const d of dirs) {
      const li = document.createElement("li");
      li.className = "axl-hub-item";
      const wrap = document.createElement("div");
      wrap.className = "axl-ctx-section";

      const top = document.createElement("div");
      top.className = "axl-dir-item-top";
      const nm = document.createElement("span");
      nm.className = "axl-hub-name";
      nm.textContent = `[${d.scope} / ${d.category}] ${d.title}`;

      const delBtn = document.createElement("button");
      delBtn.type = "button";
      delBtn.className = "axl-link-btn";
      delBtn.textContent = "Remove";
      delBtn.addEventListener("click", async () => {
        await apiJSON(`/api/v1/directives?id=${encodeURIComponent(d.id)}`, { method: "DELETE" });
        await loadAgentHubData();
        await runAgentPacket();
        announce(`Removed directive ${d.title}`);
      });

      top.append(nm, delBtn);
      const sub = document.createElement("span");
      sub.className = "axl-hub-sub";
      sub.textContent = d.body;
      wrap.append(top, sub);
      li.appendChild(wrap);
      els.directivesList.appendChild(li);
    }
  }

  async function runAgentPacket() {
    const q = els.agentQuery.value.trim() || "architecture";
    const budget = Number(els.agentBudget.value) || 1500;
    setAgentState("busy", "Crawling context");
    try {
      const params = new URLSearchParams({ q, budget: String(budget) });
      if (state.projectLock) params.set("project", state.projectLock);
      const pkt = await apiJSON(`/api/v1/context-packet?${params.toString()}`);
      state.lastPacket = pkt;
      renderAgentPacket(pkt);
      updateAgentReadyBadge();
    } catch (err) {
      updateAgentReadyBadge();
    }
  }

  function renderAgentPacket(pkt) {
    const used = pkt.estimated_tokens || 0;
    const budget = pkt.token_budget || 1500;
    const cr = pkt.crawl || {};
    const ratio = Number(pkt.compression_ratio || 0);
    const ratioLabel = ratio >= 1.5 ? ` / ${ratio.toFixed(1)}x smaller than raw files (${formatNumber(pkt.raw_corpus_tokens)} tok)` : "";
    els.packetBudgetText.textContent = `${formatNumber(used)} / ${formatNumber(budget)} tokens${ratioLabel}`;
    els.packetSavingsText.textContent = `${cr.seed_nodes || 0} seeds, ${cr.hops_traversed || 0} hops, ${cr.activated_synapses || 0} edges`;

    els.packetBudgetSvg.replaceChildren();
    const svg = document.createElementNS(SVG_NS, "svg");
    svg.setAttribute("viewBox", "0 0 400 10");
    svg.setAttribute("preserveAspectRatio", "none");
    svg.setAttribute("class", "axl-stacked-svg");
    svg.setAttribute("aria-hidden", "true");
    const rect = document.createElementNS(SVG_NS, "rect");
    rect.setAttribute("x", "0");
    rect.setAttribute("y", "0");
    rect.setAttribute("width", Math.min(400, Math.max(4, (used / budget) * 400)).toFixed(1));
    rect.setAttribute("height", "10");
    rect.setAttribute("fill", "var(--axl-accent)");
    svg.appendChild(rect);
    els.packetBudgetSvg.appendChild(svg);

    const dirs = pkt.directives || [];
    const guards = pkt.guardrails || [];
    els.pktGuardCount.textContent = String(dirs.length + guards.length);
    els.pktGuardList.replaceChildren();
    if (dirs.length === 0 && guards.length === 0) {
      els.pktGuardList.appendChild(emptyItem("No directives or guardrails matched current project scope."));
    } else {
      for (const d of dirs) {
        const li = document.createElement("li");
        li.className = "axl-hub-item";
        const div = document.createElement("div");
        div.className = "axl-ctx-section";
        const nm = document.createElement("span");
        nm.className = "axl-hub-name";
        nm.textContent = `[Directive / ${d.scope}] ${d.title}`;
        const sub = document.createElement("span");
        sub.className = "axl-hub-sub";
        sub.textContent = d.body;
        div.append(nm, sub);
        li.appendChild(div);
        els.pktGuardList.appendChild(li);
      }
      for (const g of guards) {
        const li = document.createElement("li");
        li.className = "axl-hub-item";
        const div = document.createElement("div");
        div.className = "axl-ctx-section";
        const nm = document.createElement("span");
        nm.className = "axl-hub-name";
        nm.textContent = `[Guardrail / ${g.project}] ${g.title}`;
        const sub = document.createElement("span");
        sub.className = "axl-hub-sub";
        sub.textContent = g.body;
        div.append(nm, sub);
        li.appendChild(div);
        els.pktGuardList.appendChild(li);
      }
    }

    const notes = pkt.notes || [];
    const codes = pkt.code_symbols || [];
    els.pktItemsCount.textContent = String(notes.length + codes.length);
    els.pktItemsList.replaceChildren();

    for (const n of notes) {
      const li = document.createElement("li");
      li.className = "axl-hub-item";
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "axl-hub-btn";
      const main = document.createElement("span");
      main.className = "axl-hub-main";
      const nm = document.createElement("span");
      nm.className = "axl-hub-name";
      nm.textContent = `[${n.confidence || "EXTRACTED"} / ${n.via || "seed"}] ${n.title}`;
      const sub = document.createElement("span");
      sub.className = "axl-hub-sub";
      sub.textContent = n.summary || n.path;
      main.append(nm, sub);
      btn.appendChild(main);
      btn.addEventListener("click", () => openNote(n.id, true));
      li.appendChild(btn);
      els.pktItemsList.appendChild(li);
    }

    for (const c of codes) {
      const li = document.createElement("li");
      li.className = "axl-hub-item";
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "axl-hub-btn";
      const main = document.createElement("span");
      main.className = "axl-hub-main";
      const nm = document.createElement("span");
      nm.className = "axl-hub-name";
      nm.textContent = `[${c.confidence || "EXTRACTED"} / ${c.kind}] ${c.name}`;
      const sub = document.createElement("span");
      sub.className = "axl-hub-sub";
      sub.textContent =
        (c.summary ? `${c.summary} / ` : "") +
        `${c.path.split("/").slice(-2).join("/")}:${c.line_start}` +
        (c.callers && c.callers.length ? ` / callers: ${c.callers.join(", ")}` : "");
      main.append(nm, sub);
      btn.appendChild(main);
      btn.addEventListener("click", () => inspectCodeSymbol(c.path, c.line_start, c.name));
      li.appendChild(btn);
      els.pktItemsList.appendChild(li);
    }
  }

  // Zero-XSS Safe DOM Markdown Renderer + Local Pure-SVG Mermaid + Document Outline TOC
  function renderMarkdownSafe(markdown, container) {
    container.replaceChildren();
    let body = markdown || "";
    if (body.startsWith("---\n")) {
      const end = body.indexOf("\n---\n", 4);
      if (end >= 0) {
        body = body.slice(end + 5);
      }
    }

    const outlineItems = [];
    let headingCounter = 0;
    const lines = body.split("\n");
    let i = 0;

    while (i < lines.length) {
      const line = lines[i];
      const trimmed = line.trim();

      if (trimmed === "") {
        i++;
        continue;
      }

      if (trimmed.startsWith("```")) {
        const fenceLang = trimmed.slice(3).trim().toLowerCase();
        const codeLines = [];
        i++;
        while (i < lines.length && !lines[i].trim().startsWith("```")) {
          codeLines.push(lines[i]);
          i++;
        }
        i++;
        const rawBlock = codeLines.join("\n");
        if (fenceLang === "mermaid") {
          container.appendChild(renderMermaidDiagramBlock(rawBlock));
          continue;
        }
        const pre = document.createElement("pre");
        const code = document.createElement("code");
        code.textContent = rawBlock;
        pre.appendChild(code);
        container.appendChild(pre);
        continue;
      }

      if (trimmed === "---" || trimmed === "***") {
        const hr = document.createElement("hr");
        hr.className = "axl-hr";
        container.appendChild(hr);
        i++;
        continue;
      }

      const hm = /^(#{1,4})\s+(.+)$/.exec(trimmed);
      if (hm) {
        const level = hm[1].length;
        const h = document.createElement(`h${level}`);
        headingCounter++;
        const secID = `axl-sec-${headingCounter}`;
        h.id = secID;
        appendInlineTokens(h, hm[2]);
        outlineItems.push({
          id: secID,
          level,
          text: hm[2].replace(/\[\[([^\]|]+)(?:\|([^\]]+))?\]\]/g, (_, a, b) => b || a).replace(/[`*]/g, "").trim(),
        });
        container.appendChild(h);
        i++;
        continue;
      }

      if (trimmed.startsWith(">")) {
        const quoteLines = [];
        while (i < lines.length && lines[i].trim().startsWith(">")) {
          quoteLines.push(lines[i].trim().replace(/^>\s?/, ""));
          i++;
        }
        const box = document.createElement("div");
        box.className = "axl-callout";
        const cm = /^\[!([a-zA-Z]+)\]\s*(.*)$/.exec(quoteLines[0] || "");
        if (cm) {
          const titleDiv = document.createElement("div");
          titleDiv.className = "axl-callout-title";
          titleDiv.textContent = cm[2] || cm[1];
          box.appendChild(titleDiv);
          for (const ql of quoteLines.slice(1)) {
            if (!ql) continue;
            const p = document.createElement("p");
            p.className = "axl-callout-p";
            appendInlineTokens(p, ql);
            box.appendChild(p);
          }
        } else {
          for (const ql of quoteLines) {
            const p = document.createElement("p");
            p.className = "axl-callout-p";
            appendInlineTokens(p, ql);
            box.appendChild(p);
          }
        }
        container.appendChild(box);
        continue;
      }

      if (trimmed.startsWith("|") && i + 1 < lines.length && /^\|\s*[:\-| ]+\|\s*$/.test(lines[i + 1].trim())) {
        const wrap = document.createElement("div");
        wrap.className = "axl-table-scroll";
        const table = document.createElement("table");
        const thead = document.createElement("thead");
        const trh = document.createElement("tr");
        for (const cell of splitTableCells(trimmed)) {
          const th = document.createElement("th");
          appendInlineTokens(th, cell);
          trh.appendChild(th);
        }
        thead.appendChild(trh);
        table.appendChild(thead);

        i += 2;
        const tbody = document.createElement("tbody");
        while (i < lines.length && lines[i].trim().startsWith("|")) {
          const tr = document.createElement("tr");
          for (const cell of splitTableCells(lines[i].trim())) {
            const td = document.createElement("td");
            appendInlineTokens(td, cell);
            tr.appendChild(td);
          }
          tbody.appendChild(tr);
          i++;
        }
        table.appendChild(tbody);
        wrap.appendChild(table);
        container.appendChild(wrap);
        continue;
      }

      if (/^(?:[-*+]|\d+\.)\s+/.test(trimmed)) {
        const ordered = /^\d+\.\s+/.test(trimmed);
        const list = document.createElement(ordered ? "ol" : "ul");
        while (i < lines.length && /^(?:[-*+]|\d+\.)\s+/.test(lines[i].trim())) {
          const li = document.createElement("li");
          const itemText = lines[i].trim().replace(/^(?:[-*+]|\d+\.)\s+/, "");
          appendInlineTokens(li, itemText);
          list.appendChild(li);
          i++;
        }
        container.appendChild(list);
        continue;
      }

      const pLines = [];
      while (
        i < lines.length &&
        lines[i].trim() !== "" &&
        !lines[i].trim().startsWith("#") &&
        !lines[i].trim().startsWith("```") &&
        !lines[i].trim().startsWith(">") &&
        !lines[i].trim().startsWith("|") &&
        !/^(?:[-*+]|\d+\.)\s+/.test(lines[i].trim())
      ) {
        pLines.push(lines[i].trim());
        i++;
      }
      const p = document.createElement("p");
      appendInlineTokens(p, pLines.join(" "));
      container.appendChild(p);
    }

    if (container === els.preview) {
      renderDocumentOutline(outlineItems);
    }
  }

  function renderDocumentOutline(items) {
    if (!els.ctxOutlineSection || !els.ctxOutlineList) return;
    els.ctxOutlineList.replaceChildren();
    if (!items || items.length < 2) {
      els.ctxOutlineSection.hidden = true;
      return;
    }
    els.ctxOutlineSection.hidden = false;
    els.ctxOutlineCount.textContent = String(items.length);
    for (const it of items) {
      const li = document.createElement("li");
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "axl-outline-btn axl-truncate";
      btn.dataset.level = String(it.level);
      btn.textContent = it.text;
      btn.addEventListener("click", () => {
        const targetEl = document.getElementById(it.id);
        if (targetEl) {
          targetEl.scrollIntoView({ behavior: "smooth", block: "start" });
        }
      });
      li.appendChild(btn);
      els.ctxOutlineList.appendChild(li);
    }
  }

  // Pure-SVG Offline Mermaid Renderer (Flowchart / Graph TD/LR & Sequence Diagram, Zero CDN, CSP-Safe)
  function renderMermaidDiagramBlock(source) {
    const box = document.createElement("div");
    box.className = "axl-mermaid-box";

    const bar = document.createElement("div");
    bar.className = "axl-mermaid-bar";
    const lbl = document.createElement("span");
    lbl.className = "axl-panel-meta";
    lbl.textContent = "Mermaid diagram";
    const toggleBtn = document.createElement("button");
    toggleBtn.type = "button";
    toggleBtn.className = "axl-link-btn";
    toggleBtn.textContent = "Source";
    bar.append(lbl, toggleBtn);

    const stage = document.createElement("div");
    stage.className = "axl-mermaid-stage";

    const pre = document.createElement("pre");
    pre.hidden = true;
    const code = document.createElement("code");
    code.textContent = source;
    pre.appendChild(code);

    const svgEl = buildMermaidSVG(source);
    if (!svgEl) {
      pre.hidden = false;
      stage.hidden = true;
      toggleBtn.hidden = true;
    } else {
      stage.appendChild(svgEl);
      toggleBtn.addEventListener("click", () => {
        const showRaw = pre.hidden;
        pre.hidden = !showRaw;
        stage.hidden = showRaw;
        toggleBtn.textContent = showRaw ? "Diagram" : "Source";
      });
    }

    box.append(bar, stage, pre);
    return box;
  }

  function cleanMermaidLabel(raw) {
    return String(raw || "")
      .replace(/^["'(\[{]+|["')\]}]+$/g, "")
      .replace(/<br\s*\/?>/gi, "\n")
      .replace(/\[\[([^\]|]+)(?:\|([^\]]+))?\]\]/g, (_, a, b) => b || a)
      .trim();
  }

  function buildMermaidSVG(source) {
    const lines = String(source || "")
      .split("\n")
      .map((l) => l.trim())
      .filter((l) => l && !l.startsWith("%%"));
    if (lines.length === 0) return null;

    const header = lines[0];
    if (/^sequenceDiagram\b/i.test(header)) {
      return buildSequenceSVG(lines.slice(1));
    }
    const fm = /^(?:flowchart|graph)\s*(TD|TB|BT|LR|RL)?/i.exec(header);
    if (!fm) return null;
    const dir = (fm[1] || "TD").toUpperCase();
    const horizontal = dir === "LR" || dir === "RL";

    const nodes = new Map();
    const edges = [];

    const ensureNode = (id, rawLabel) => {
      const cleanID = id.trim();
      if (!cleanID) return null;
      if (!nodes.has(cleanID)) {
        nodes.set(cleanID, { id: cleanID, label: cleanID });
      }
      if (rawLabel) {
        const cleaned = cleanMermaidLabel(rawLabel);
        if (cleaned) nodes.get(cleanID).label = cleaned;
      }
      return nodes.get(cleanID);
    };

    const parseEndpoint = (expr) => {
      const m = /^([A-Za-z0-9_-]+)\s*(\["[^"]*"\]|\['[^']*'\]|\[[^\]]*\]|\("[^"]*"\)|\([^\)]*\)|\{[^\}]*\})?$/.exec(
        expr.trim()
      );
      if (!m) return null;
      return ensureNode(m[1], m[2] || "");
    };

    for (const ln of lines.slice(1)) {
      if (/^(?:subgraph|end|classDef|class|style|linkStyle|click)\b/i.test(ln)) continue;

      // Match A["..."] -. "lbl" .-> B["..."] or A -->|lbl| B or A --> B
      const edgeMatch =
        /^(.+?)\s*(-\.\s*"[^"]*"\s*\.->|--\s*"[^"]*"\s*-->|==>|-\.->|-->|---)\s*(?:\|([^|]+)\|)?\s*(.+)$/.exec(ln);
      if (edgeMatch) {
        const left = parseEndpoint(edgeMatch[1]);
        const right = parseEndpoint(edgeMatch[4]);
        if (left && right) {
          const op = edgeMatch[2];
          let lbl = edgeMatch[3] ? edgeMatch[3].trim() : "";
          const quotedInOp = /"([^"]+)"/.exec(op);
          if (!lbl && quotedInOp) lbl = quotedInOp[1];
          edges.push({
            from: left.id,
            to: right.id,
            label: lbl,
            dashed: op.includes("."),
          });
          continue;
        }
      }
      parseEndpoint(ln);
    }

    if (nodes.size === 0) return null;

    // Topological BFS rank layout
    const inDeg = new Map();
    const adj = new Map();
    for (const id of nodes.keys()) {
      inDeg.set(id, 0);
      adj.set(id, []);
    }
    for (const e of edges) {
      adj.get(e.from).push(e.to);
      inDeg.set(e.to, (inDeg.get(e.to) || 0) + 1);
    }

    const rank = new Map();
    const queue = [];
    for (const [id, d] of inDeg.entries()) {
      if (d === 0) {
        rank.set(id, 0);
        queue.push(id);
      }
    }
    if (queue.length === 0) {
      const first = nodes.keys().next().value;
      rank.set(first, 0);
      queue.push(first);
    }
    while (queue.length > 0) {
      const cur = queue.shift();
      const r = rank.get(cur) || 0;
      for (const nxt of adj.get(cur) || []) {
        if (!rank.has(nxt) || (rank.get(nxt) < r + 1 && r < 8)) {
          rank.set(nxt, r + 1);
          queue.push(nxt);
        }
      }
    }
    for (const id of nodes.keys()) {
      if (!rank.has(id)) rank.set(id, 0);
    }

    const byRank = new Map();
    let maxRank = 0;
    for (const [id, r] of rank.entries()) {
      if (!byRank.has(r)) byRank.set(r, []);
      byRank.get(r).push(id);
      if (r > maxRank) maxRank = r;
    }

    const nodeW = 216;
    const nodeH = 56;
    const gapMain = horizontal ? 92 : 68;
    const gapCross = horizontal ? 24 : 32;

    let maxPerLayer = 1;
    for (const arr of byRank.values()) {
      if (arr.length > maxPerLayer) maxPerLayer = arr.length;
    }

    const totalW = horizontal
      ? (maxRank + 1) * nodeW + maxRank * gapMain + 48
      : maxPerLayer * nodeW + (maxPerLayer - 1) * gapCross + 48;
    const totalH = horizontal
      ? maxPerLayer * nodeH + (maxPerLayer - 1) * gapCross + 48
      : (maxRank + 1) * nodeH + maxRank * gapMain + 48;

    const coords = new Map();
    for (let r = 0; r <= maxRank; r++) {
      const layerIDs = byRank.get(r) || [];
      const count = layerIDs.length;
      layerIDs.forEach((id, idx) => {
        if (horizontal) {
          const spanH = count * nodeH + (count - 1) * gapCross;
          const startY = (totalH - spanH) / 2;
          coords.set(id, {
            x: 24 + r * (nodeW + gapMain),
            y: startY + idx * (nodeH + gapCross),
          });
        } else {
          const spanW = count * nodeW + (count - 1) * gapCross;
          const startX = (totalW - spanW) / 2;
          coords.set(id, {
            x: startX + idx * (nodeW + gapCross),
            y: 24 + r * (nodeH + gapMain),
          });
        }
      });
    }

    const svg = document.createElementNS(SVG_NS, "svg");
    svg.setAttribute("viewBox", `0 0 ${Math.round(totalW)} ${Math.round(totalH)}`);
    svg.setAttribute("width", String(Math.round(totalW)));
    svg.setAttribute("height", String(Math.round(totalH)));
    svg.setAttribute("class", "axl-mermaid-svg");

    const markerID = `axl-mm-arr-${Math.random().toString(36).slice(2, 8)}`;
    const defs = document.createElementNS(SVG_NS, "defs");
    const marker = document.createElementNS(SVG_NS, "marker");
    marker.setAttribute("id", markerID);
    marker.setAttribute("viewBox", "0 0 10 10");
    marker.setAttribute("refX", "9");
    marker.setAttribute("refY", "5");
    marker.setAttribute("markerWidth", "6");
    marker.setAttribute("markerHeight", "6");
    marker.setAttribute("orient", "auto-start-reverse");
    const mPath = document.createElementNS(SVG_NS, "path");
    mPath.setAttribute("d", "M 0 1 L 10 5 L 0 9 z");
    mPath.setAttribute("fill", "var(--axl-ink-muted)");
    marker.appendChild(mPath);
    defs.appendChild(marker);
    svg.appendChild(defs);

    for (const e of edges) {
      const a = coords.get(e.from);
      const b = coords.get(e.to);
      if (!a || !b) continue;
      const sx = horizontal ? a.x + nodeW : a.x + nodeW / 2;
      const sy = horizontal ? a.y + nodeH / 2 : a.y + nodeH;
      const tx = horizontal ? b.x : b.x + nodeW / 2;
      const ty = horizontal ? b.y + nodeH / 2 : b.y;
      const mx = (sx + tx) / 2;
      const my = (sy + ty) / 2;

      const path = document.createElementNS(SVG_NS, "path");
      const dStr = horizontal
        ? `M ${sx} ${sy} C ${mx} ${sy}, ${mx} ${ty}, ${tx} ${ty}`
        : `M ${sx} ${sy} C ${sx} ${my}, ${tx} ${my}, ${tx} ${ty}`;
      path.setAttribute("d", dStr);
      path.setAttribute("fill", "none");
      path.setAttribute("stroke", "var(--axl-ink-muted)");
      path.setAttribute("stroke-width", "1.4");
      if (e.dashed) path.setAttribute("stroke-dasharray", "4 3");
      path.setAttribute("marker-end", `url(#${markerID})`);
      svg.appendChild(path);

      if (e.label) {
        const lblText = document.createElementNS(SVG_NS, "text");
        lblText.setAttribute("x", String(mx));
        lblText.setAttribute("y", String(my - 4));
        lblText.setAttribute("text-anchor", "middle");
        lblText.setAttribute("fill", "var(--axl-ink-secondary)");
        lblText.setAttribute("font-size", "10.5");
        lblText.textContent = e.label.slice(0, 36);
        svg.appendChild(lblText);
      }
    }

    for (const [id, n] of nodes.entries()) {
      const pos = coords.get(id);
      if (!pos) continue;
      const g = document.createElementNS(SVG_NS, "g");
      const rect = document.createElementNS(SVG_NS, "rect");
      rect.setAttribute("x", String(pos.x));
      rect.setAttribute("y", String(pos.y));
      rect.setAttribute("width", String(nodeW));
      rect.setAttribute("height", String(nodeH));
      rect.setAttribute("rx", "6");
      rect.setAttribute("fill", "var(--axl-surface)");
      rect.setAttribute("stroke", "var(--axl-border-strong)");
      rect.setAttribute("stroke-width", "1.2");
      g.appendChild(rect);

      const rawLines = n.label.split("\n").flatMap((part) => {
        if (part.length <= 28) return [part];
        const mid = part.lastIndexOf(" ", 28);
        return mid > 8 ? [part.slice(0, mid), part.slice(mid + 1)] : [part.slice(0, 28), part.slice(28, 56)];
      }).slice(0, 2);

      const textEl = document.createElementNS(SVG_NS, "text");
      textEl.setAttribute("x", String(pos.x + nodeW / 2));
      textEl.setAttribute("text-anchor", "middle");
      textEl.setAttribute("fill", "var(--axl-ink)");
      textEl.setAttribute("font-size", "11.5");
      textEl.setAttribute("font-weight", "550");

      const startY = rawLines.length === 1 ? pos.y + 32 : pos.y + 24;
      rawLines.forEach((lnText, idx) => {
        const tsp = document.createElementNS(SVG_NS, "tspan");
        tsp.setAttribute("x", String(pos.x + nodeW / 2));
        tsp.setAttribute("y", String(startY + idx * 15));
        tsp.textContent = lnText.length > 30 ? lnText.slice(0, 29) + "…" : lnText;
        textEl.appendChild(tsp);
      });
      g.appendChild(textEl);
      svg.appendChild(g);
    }

    return svg;
  }

  function buildSequenceSVG(lines) {
    const participants = new Map();
    const messages = [];
    const ensureActor = (id, label) => {
      if (!participants.has(id)) participants.set(id, label || id);
      else if (label) participants.set(id, label);
    };

    for (const ln of lines) {
      const pm = /^participant\s+([A-Za-z0-9_-]+)(?:\s+as\s+(.+))?$/i.exec(ln);
      if (pm) {
        ensureActor(pm[1], cleanMermaidLabel(pm[2] || pm[1]));
        continue;
      }
      const mm = /^([A-Za-z0-9_-]+)\s*(-->>|->>|-->|->)\s*([A-Za-z0-9_-]+)\s*:\s*(.+)$/.exec(ln);
      if (mm) {
        ensureActor(mm[1]);
        ensureActor(mm[3]);
        messages.push({ from: mm[1], to: mm[3], dashed: mm[2].startsWith("--"), text: mm[4].trim() });
      }
    }
    if (participants.size === 0) return null;

    const actors = Array.from(participants.entries());
    const colW = 168;
    const totalW = actors.length * colW + 40;
    const totalH = 84 + messages.length * 44 + 28;
    const xOf = new Map();

    const svg = document.createElementNS(SVG_NS, "svg");
    svg.setAttribute("viewBox", `0 0 ${totalW} ${totalH}`);
    svg.setAttribute("width", String(totalW));
    svg.setAttribute("height", String(totalH));
    svg.setAttribute("class", "axl-mermaid-svg");

    actors.forEach(([id, label], idx) => {
      const cx = 20 + idx * colW + colW / 2;
      xOf.set(id, cx);

      const line = document.createElementNS(SVG_NS, "line");
      line.setAttribute("x1", String(cx));
      line.setAttribute("y1", "48");
      line.setAttribute("x2", String(cx));
      line.setAttribute("y2", String(totalH - 16));
      line.setAttribute("stroke", "var(--axl-border-strong)");
      line.setAttribute("stroke-dasharray", "4 3");
      svg.appendChild(line);

      const rect = document.createElementNS(SVG_NS, "rect");
      rect.setAttribute("x", String(cx - 68));
      rect.setAttribute("y", "12");
      rect.setAttribute("width", "136");
      rect.setAttribute("height", "36");
      rect.setAttribute("rx", "6");
      rect.setAttribute("fill", "var(--axl-surface)");
      rect.setAttribute("stroke", "var(--axl-border-strong)");
      svg.appendChild(rect);

      const txt = document.createElementNS(SVG_NS, "text");
      txt.setAttribute("x", String(cx));
      txt.setAttribute("y", "34");
      txt.setAttribute("text-anchor", "middle");
      txt.setAttribute("fill", "var(--axl-ink)");
      txt.setAttribute("font-size", "11.5");
      txt.setAttribute("font-weight", "600");
      txt.textContent = label.slice(0, 20);
      svg.appendChild(txt);
    });

    messages.forEach((m, idx) => {
      const y = 78 + idx * 44;
      const x1 = xOf.get(m.from) || 60;
      const x2 = xOf.get(m.to) || 180;
      const ln = document.createElementNS(SVG_NS, "line");
      ln.setAttribute("x1", String(x1));
      ln.setAttribute("y1", String(y));
      ln.setAttribute("x2", String(x2));
      ln.setAttribute("y2", String(y));
      ln.setAttribute("stroke", "var(--axl-accent)");
      ln.setAttribute("stroke-width", "1.4");
      if (m.dashed) ln.setAttribute("stroke-dasharray", "4 3");
      svg.appendChild(ln);

      const lbl = document.createElementNS(SVG_NS, "text");
      lbl.setAttribute("x", String((x1 + x2) / 2));
      lbl.setAttribute("y", String(y - 6));
      lbl.setAttribute("text-anchor", "middle");
      lbl.setAttribute("fill", "var(--axl-ink-secondary)");
      lbl.setAttribute("font-size", "11");
      lbl.textContent = m.text.slice(0, 42);
      svg.appendChild(lbl);
    });

    return svg;
  }

  function splitTableCells(row) {
    return row
      .replace(/^\|/, "")
      .replace(/\|$/, "")
      .split(/(?<!\\)\|/)
      .map((c) => c.replace(/\\\|/g, "|").trim());
  }

  const inlineTokenRe = /(\!\[[^\]]*\]\([^)]+\)|\!\[\[[^\]]+\]\]|\[\[[^\]]+\]\]|`[^`]+`|\*\*[^*]+\*\*|\*[^*]+\*)/g;

  function isImageAssetPath(p) {
    return /\.(png|jpe?g|webp|gif)$/i.test(String(p || "").trim());
  }

  function appendInlineTokens(parent, text) {
    let last = 0;
    let m;
    inlineTokenRe.lastIndex = 0;
    while ((m = inlineTokenRe.exec(text)) !== null) {
      if (m.index > last) {
        parent.appendChild(document.createTextNode(text.slice(last, m.index)));
      }
      const tok = m[0];
      if (tok.startsWith("![") && tok.includes("](")) {
        const im = /^\!\[([^\]]*)\]\(([^)]+)\)$/.exec(tok);
        if (im) {
          const alt = im[1] || "Image";
          const srcPath = im[2].trim();
          if (!/^https?:\/\//i.test(srcPath) && isImageAssetPath(srcPath)) {
            const img = document.createElement("img");
            img.className = "axl-vault-img";
            img.alt = alt;
            img.loading = "lazy";
            img.src = `/api/v1/assets?path=${encodeURIComponent(srcPath)}`;
            parent.appendChild(img);
            last = inlineTokenRe.lastIndex;
            continue;
          }
        }
        parent.appendChild(document.createTextNode(tok));
      } else if (tok.startsWith("![[") || tok.startsWith("[[")) {
        const isEmbed = tok.startsWith("![[");
        const inner = tok.replace(/^\!?\[\[/, "").replace(/\]\]$/, "");
        const [rawTarget, alias] = inner.split("|");
        if (isEmbed && isImageAssetPath(rawTarget)) {
          const img = document.createElement("img");
          img.className = "axl-vault-img";
          img.alt = alias || rawTarget;
          img.loading = "lazy";
          img.src = `/api/v1/assets?path=${encodeURIComponent(rawTarget.trim())}`;
          parent.appendChild(img);
        } else {
          const cleanTarget = rawTarget.split("#")[0].split("/").pop().trim();
          const btn = document.createElement("button");
          btn.type = "button";
          btn.className = "axl-wikilink";
          btn.textContent = (alias || cleanTarget || inner).trim();
          btn.addEventListener("click", () => openNote(cleanTarget, true));
          parent.appendChild(btn);
        }
      } else if (tok.startsWith("`")) {
        const inner = tok.slice(1, -1);
        const linkedSym = state.knownCodeNames.get(inner.toLowerCase());
        if (linkedSym) {
          const btn = document.createElement("button");
          btn.type = "button";
          btn.className = "axl-code-chip";
          btn.textContent = inner;
          btn.title = `Verified live symbol at ${linkedSym.path}:${linkedSym.line_start}`;
          btn.addEventListener("click", () => inspectCodeSymbol(linkedSym.path, linkedSym.line_start, linkedSym.name));
          parent.appendChild(btn);
        } else if (state.staleCodeNames.has(inner.toLowerCase())) {
          const stale = document.createElement("span");
          stale.className = "axl-code-stale";
          stale.textContent = inner;
          stale.title = "Doc-to-code drift: referenced file not found in indexed repositories";
          parent.appendChild(stale);
        } else {
          const code = document.createElement("code");
          code.textContent = inner;
          parent.appendChild(code);
        }
      } else if (tok.startsWith("**")) {
        const strong = document.createElement("strong");
        strong.textContent = tok.slice(2, -2);
        parent.appendChild(strong);
      } else if (tok.startsWith("*")) {
        const em = document.createElement("em");
        em.textContent = tok.slice(1, -1);
        parent.appendChild(em);
      }
      last = m.index + tok.length;
    }
    if (last < text.length) {
      parent.appendChild(document.createTextNode(text.slice(last)));
    }
  }

  function toggleColorScheme() {
    const meta = document.querySelector('meta[name="color-scheme"]');
    const sysDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
    let stored = null;
    try {
      stored = localStorage.getItem("color-scheme");
    } catch (_) {}
    const currentDark = stored ? stored === "dark" : sysDark;
    const target = currentDark ? "light" : "dark";
    const sysScheme = sysDark ? "dark" : "light";

    try {
      if (target === sysScheme) {
        localStorage.removeItem("color-scheme");
        meta.content = "light dark";
      } else {
        localStorage.setItem("color-scheme", target);
        meta.content = target;
      }
    } catch (_) {
      meta.content = target;
    }
    mainGraphEngine.draw();
    localGraphEngine.draw();
  }

  function applySurfaceTheme(theme) {
    document.documentElement.dataset.axlTheme = theme;
    els.surfaceThemeSelect.value = theme;
    try {
      localStorage.setItem("axl-surface-theme", theme);
    } catch (_) {}
    mainGraphEngine.draw();
    localGraphEngine.draw();
  }

  let searchTimer = null;
  function openSearchPalette() {
    els.searchDialog.showModal();
    els.searchInput.focus();
    els.searchInput.select();
  }

  async function runGlobalSearch(q) {
    els.searchResults.replaceChildren();
    if (!q.trim()) return;
    const params = new URLSearchParams({ q });
    if (state.projectLock) params.set("project", state.projectLock);
    const data = await apiJSON(`/api/v1/search?${params.toString()}`);

    for (const n of data.notes || []) {
      const li = document.createElement("li");
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "axl-ctx-card";
      const t = document.createElement("span");
      t.className = "axl-ctx-card-title axl-title-sans";
      t.textContent = `[Note] ${n.title}`;
      const m = document.createElement("span");
      m.className = "axl-ctx-card-meta";
      m.textContent = n.rel_path || "";
      btn.append(t, m);
      btn.addEventListener("click", () => {
        els.searchDialog.close();
        openNote(n.id, true);
      });
      li.appendChild(btn);
      els.searchResults.appendChild(li);
    }

    for (const c of data.code_symbols || []) {
      const li = document.createElement("li");
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "axl-ctx-card";
      const t = document.createElement("span");
      t.className = "axl-ctx-card-title";
      t.textContent = `[${c.kind}] ${c.name}`;
      const m = document.createElement("span");
      m.className = "axl-ctx-card-meta";
      m.textContent = `${c.path}:${c.line_start}`;
      btn.append(t, m);
      btn.addEventListener("click", () => {
        els.searchDialog.close();
        inspectCodeSymbol(c.path, c.line_start, c.name);
      });
      li.appendChild(btn);
      els.searchResults.appendChild(li);
    }
  }

  // Wire Event Listeners
  document.getElementById("toggle-sidebar-btn").addEventListener("click", () => {
    const cur = els.shell.dataset.sidebarCollapsed === "true";
    els.shell.dataset.sidebarCollapsed = cur ? "false" : "true";
    setTimeout(() => {
      mainGraphEngine.resizeAndDraw();
      localGraphEngine.resizeAndDraw();
      whiteboardEngine.resizeAndDraw();
    }, 30);
  });

  els.projectSelect.addEventListener("change", () => setProjectLock(els.projectSelect.value));
  els.guardrailPill.addEventListener("click", () => switchSurface("agent", true));

  els.surfaceThemeSelect.value = document.documentElement.dataset.axlTheme || "neutral";
  els.surfaceThemeSelect.addEventListener("change", () => applySurfaceTheme(els.surfaceThemeSelect.value));
  document.getElementById("theme-toggle-btn").addEventListener("click", toggleColorScheme);

  for (const b of document.querySelectorAll("[data-surface-btn]")) {
    b.addEventListener("click", () => switchSurface(b.dataset.surfaceBtn, true));
  }
  for (const b of document.querySelectorAll("[data-graph-panel]")) {
    b.addEventListener("click", () => switchGraphPanel(b.dataset.graphPanel));
  }
  for (const b of document.querySelectorAll("[data-mobile-nav]")) {
    b.addEventListener("click", () => switchMobileTab(b.dataset.mobileNav));
  }

  document.getElementById("ov-open-graph-btn").addEventListener("click", () => {
    state.graphFocus = "";
    state.activatedSet.clear();
    switchSurface("graph", true);
  });
  document.getElementById("ov-open-agent-btn").addEventListener("click", () => switchSurface("agent", true));

  document.getElementById("expand-all-btn").addEventListener("click", () => {
    state.collapsedFolders.clear();
    renderNestedTree();
  });
  document.getElementById("collapse-all-btn").addEventListener("click", () => {
    state.collapsedFolders = collectAllFolderPaths(state.tree);
    renderNestedTree();
  });

  els.treeFilter.addEventListener("input", renderNestedTree);

  for (const b of document.querySelectorAll("[data-view-mode]")) {
    b.addEventListener("click", () => setViewMode(b.dataset.viewMode, true));
  }

  // Editor Inline Autocomplete ([[WikiLinks]] & `CodeSymbols`) + Cmd+V Screenshot Paste
  let acState = { open: false, mode: "", triggerStart: 0, items: [], activeIdx: 0 };
  let acTimer = null;

  function detectEditorTrigger() {
    const pos = els.editor.selectionStart || 0;
    const before = els.editor.value.slice(Math.max(0, pos - 64), pos);
    const offsetBase = Math.max(0, pos - 64);

    const wikiMatch = /\[\[([^\]\n|]{0,48})$/.exec(before);
    if (wikiMatch) {
      return {
        mode: "note",
        query: wikiMatch[1],
        triggerStart: offsetBase + wikiMatch.index,
      };
    }

    // Odd count of backticks on current line means inside an open inline `CodeSymbol`
    const lineStart = before.lastIndexOf("\n") + 1;
    const lineBefore = before.slice(lineStart);
    if (!lineBefore.startsWith("```")) {
      const btCount = (lineBefore.match(/`/g) || []).length;
      if (btCount % 2 === 1) {
        const codeMatch = /`([A-Za-z0-9_./-]{1,48})$/.exec(lineBefore);
        if (codeMatch) {
          return {
            mode: "code",
            query: codeMatch[1],
            triggerStart: offsetBase + lineStart + codeMatch.index,
          };
        }
      }
    }
    return null;
  }

  function closeEditorAutocomplete() {
    acState.open = false;
    acState.items = [];
    if (els.editorAutocomplete) {
      els.editorAutocomplete.hidden = true;
      els.editorAutocomplete.replaceChildren();
    }
  }

  function applyAutocompleteSelection(idx) {
    const item = acState.items[idx];
    if (!item) return;
    const curPos = els.editor.selectionStart || 0;
    const val = els.editor.value;
    const replacement = acState.mode === "note" ? `[[${item.value}]]` : `\`${item.value}\``;
    let afterPos = curPos;
    if (acState.mode === "note" && val.slice(curPos, curPos + 2) === "]]") afterPos += 2;
    if (acState.mode === "code" && val.slice(curPos, curPos + 1) === "`") afterPos += 1;

    els.editor.value = val.slice(0, acState.triggerStart) + replacement + val.slice(afterPos);
    const nextCursor = acState.triggerStart + replacement.length;
    els.editor.focus();
    els.editor.setSelectionRange(nextCursor, nextCursor);
    closeEditorAutocomplete();
    state.dirty = true;
    updateSaveIndicator();
    if (state.mode === "split") {
      renderMarkdownSafe(els.editor.value, els.preview);
    }
  }

  function renderEditorAutocomplete() {
    if (!els.editorAutocomplete || !acState.open || acState.items.length === 0) {
      closeEditorAutocomplete();
      return;
    }
    els.editorAutocomplete.hidden = false;
    els.editorAutocomplete.replaceChildren();

    const hint = document.createElement("span");
    hint.className = "axl-ac-hint";
    hint.textContent = acState.mode === "note" ? "Link note (Tab/Enter):" : "Weave AST symbol (Tab/Enter):";
    els.editorAutocomplete.appendChild(hint);

    acState.items.forEach((it, idx) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "axl-ac-option";
      btn.setAttribute("role", "option");
      btn.setAttribute("aria-selected", idx === acState.activeIdx ? "true" : "false");
      btn.textContent = acState.mode === "note" ? it.label : `${it.label} (${it.kind})`;
      btn.addEventListener("mousedown", (ev) => {
        ev.preventDefault();
        applyAutocompleteSelection(idx);
      });
      els.editorAutocomplete.appendChild(btn);
    });
  }

  async function refreshEditorAutocomplete() {
    if (els.editor.readOnly) {
      closeEditorAutocomplete();
      return;
    }
    const trig = detectEditorTrigger();
    if (!trig) {
      closeEditorAutocomplete();
      return;
    }
    const proj = (state.activeNote && state.activeNote.project) || state.projectLock || "";
    try {
      const res = await apiJSON(
        `/api/v1/autocomplete?mode=${encodeURIComponent(trig.mode)}&q=${encodeURIComponent(trig.query)}&project=${encodeURIComponent(proj)}`
      );
      const items = res.items || [];
      if (items.length === 0) {
        closeEditorAutocomplete();
        return;
      }
      acState = {
        open: true,
        mode: trig.mode,
        triggerStart: trig.triggerStart,
        items: items.slice(0, 6),
        activeIdx: 0,
      };
      renderEditorAutocomplete();
    } catch (_) {
      closeEditorAutocomplete();
    }
  }

  els.editor.addEventListener("input", () => {
    state.dirty = true;
    updateSaveIndicator();
    if (state.mode === "split") {
      renderMarkdownSafe(els.editor.value, els.preview);
    }
    clearTimeout(acTimer);
    acTimer = setTimeout(refreshEditorAutocomplete, 60);
  });

  els.editor.addEventListener("keydown", (ev) => {
    if (!acState.open || acState.items.length === 0) return;
    if (ev.key === "ArrowDown" || ev.key === "ArrowRight") {
      ev.preventDefault();
      acState.activeIdx = (acState.activeIdx + 1) % acState.items.length;
      renderEditorAutocomplete();
    } else if (ev.key === "ArrowUp" || ev.key === "ArrowLeft") {
      ev.preventDefault();
      acState.activeIdx = (acState.activeIdx - 1 + acState.items.length) % acState.items.length;
      renderEditorAutocomplete();
    } else if (ev.key === "Tab" || ev.key === "Enter") {
      ev.preventDefault();
      applyAutocompleteSelection(acState.activeIdx);
    } else if (ev.key === "Escape") {
      ev.preventDefault();
      closeEditorAutocomplete();
    }
  });

  els.editor.addEventListener("paste", async (ev) => {
    if (els.editor.readOnly || !ev.clipboardData || !ev.clipboardData.items) return;
    for (const item of ev.clipboardData.items) {
      if (item.kind === "file" && item.type.startsWith("image/")) {
        ev.preventDefault();
        const blob = item.getAsFile();
        if (!blob) return;
        setAgentState("busy", "Saving pasted image");
        try {
          const buf = await blob.arrayBuffer();
          const res = await apiJSON("/api/v1/assets", {
            method: "POST",
            headers: { "Content-Type": item.type || "application/octet-stream" },
            body: buf,
          });
          const pos = els.editor.selectionStart || 0;
          const end = els.editor.selectionEnd || pos;
          const v = els.editor.value;
          const mdImg = res.markdown || `![Screenshot](${res.rel_path})`;
          els.editor.value = v.slice(0, pos) + mdImg + v.slice(end);
          state.dirty = true;
          updateSaveIndicator();
          if (state.mode === "split") {
            renderMarkdownSafe(els.editor.value, els.preview);
          }
          announce(`Saved pasted image to ${res.rel_path}`);
        } catch (err) {
          window.alert(err.message);
        } finally {
          updateAgentReadyBadge();
        }
        return;
      }
    }
  });

  els.saveBtn.addEventListener("click", () => {
    saveActiveNote().catch((e) => window.alert(e.message));
  });

  document.getElementById("open-note-graph-btn").addEventListener("click", () => {
    if (state.activeNote) focusInMainGraph(state.activeNote.id);
  });
  document.getElementById("expand-local-graph-btn").addEventListener("click", () => {
    if (state.activeNote) focusInMainGraph(state.activeNote.id);
  });

  for (const b of document.querySelectorAll("[data-graph-layout]")) {
    b.addEventListener("click", () => {
      state.graphLayout = b.dataset.graphLayout;
      for (const peer of document.querySelectorAll("[data-graph-layout]")) {
        peer.setAttribute("aria-pressed", peer.dataset.graphLayout === state.graphLayout ? "true" : "false");
      }
      if (state.graphLayout === "layers") {
        switchGraphPanel("blueprint");
        if (state.graphFocus === "__drift__") state.graphFocus = "";
        loadMainGraph();
      } else if (state.graphLayout === "drift") {
        switchGraphPanel("drift");
        state.graphFocus = "";
        loadMainGraph();
        loadDriftRadar();
      } else {
        if (state.graphFocus === "__drift__") state.graphFocus = "";
        state.activatedSet.clear();
        loadMainGraph();
      }
    });
  }

  els.bpPrevBtn.addEventListener("click", () => {
    activateWalkthroughStep(state.tourIdx <= 0 ? (state.tours.length || 1) - 1 : state.tourIdx - 1);
  });
  els.bpNextBtn.addEventListener("click", () => {
    activateWalkthroughStep(state.tourIdx + 1);
  });

  document.getElementById("sync-harnesses-btn").addEventListener("click", async () => {
    setAgentState("busy", "Syncing harnesses");
    const rep = await apiJSON("/api/v1/harness/sync", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({}),
    });
    state.harnessReport = rep;
    renderHarnessCards(rep);
    updateAgentReadyBadge();
    announce(`Synchronized sovereign bootstrap across ${rep.updated_files.length} files`);
  });

  document.getElementById("preview-bootstrap-btn").addEventListener("click", async () => {
    if (!state.harnessReport) {
      await loadAgentHubData();
    }
    if (state.harnessReport) {
      els.bootstrapCode.textContent = state.harnessReport.compiled_markdown || "";
      els.bootstrapDialog.showModal();
    }
  });

  document.getElementById("copy-bootstrap-block-btn").addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(els.bootstrapCode.textContent || "");
      announce("Compiled bootstrap Markdown copied");
    } catch (_) {
      announce("Clipboard copy failed");
    }
  });

  els.dirForm.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const payload = {
      scope: els.dirScope.value.trim() || "global",
      category: els.dirCategory.value,
      title: els.dirTitle.value.trim(),
      body: els.dirBody.value.trim(),
    };
    if (!payload.title || !payload.body) return;
    await apiJSON("/api/v1/directives", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    els.dirTitle.value = "";
    els.dirBody.value = "";
    await loadAgentHubData();
    await runAgentPacket();
    announce(`Saved directive ${payload.title}`);
  });

  for (const chip of document.querySelectorAll("[data-kind-toggle]")) {
    chip.addEventListener("click", () => {
      const k = chip.dataset.kindToggle;
      if (state.enabledKinds.has(k) && state.enabledKinds.size > 1) {
        state.enabledKinds.delete(k);
        chip.setAttribute("aria-pressed", "false");
      } else {
        state.enabledKinds.add(k);
        chip.setAttribute("aria-pressed", "true");
      }
      loadMainGraph();
    });
  }

  els.graphSearchInput.addEventListener("input", () => {
    state.graphHighlight = els.graphSearchInput.value;
    mainGraphEngine.fireSynapticWave(3500);
    mainGraphEngine.draw();
  });

  els.graphPulseBtn.addEventListener("click", () => {
    const running = mainGraphEngine.togglePulse();
    els.graphPulseBtn.setAttribute("aria-pressed", running ? "true" : "false");
    els.graphPulseBtn.textContent = running ? "Pulse: On" : "Pulse: Paused";
  });

  els.graphResetFocusBtn.addEventListener("click", () => {
    state.graphFocus = "";
    state.activatedSet.clear();
    loadMainGraph();
    syncURL();
  });

  document.getElementById("graph-zoom-in-btn").addEventListener("click", () => mainGraphEngine.zoomBy(1.22));
  document.getElementById("graph-zoom-out-btn").addEventListener("click", () => mainGraphEngine.zoomBy(0.82));
  document.getElementById("graph-zoom-fit-btn").addEventListener("click", () => mainGraphEngine.fitView());

  els.gnPrimaryBtn.addEventListener("click", () => {
    const n = state.selectedGraphNode;
    if (!n) return;
    if (n.kind === "note") {
      openNote(n.id, true);
    } else {
      inspectCodeSymbol(n.path, n.line_start, n.name);
    }
  });

  els.gnEgoBtn.addEventListener("click", () => {
    if (state.selectedGraphNode) {
      focusInMainGraph(state.selectedGraphNode.id);
    }
  });

  els.graphPathForm.addEventListener("submit", (ev) => {
    ev.preventDefault();
    const fromQ = els.pathFromInput.value.trim();
    const toQ = els.pathToInput.value.trim();
    if (fromQ && toQ) runNeuralPathFinder(fromQ, toQ);
  });

  els.codeDialogGraphBtn.addEventListener("click", () => {
    els.codeDialog.close();
    if (state.inspectedSymbol) {
      focusInMainGraph(state.inspectedSymbol);
    }
  });

  els.agentForm.addEventListener("submit", (ev) => {
    ev.preventDefault();
    runAgentPacket();
  });

  document.getElementById("copy-mcp-config-btn").addEventListener("click", async () => {
    const cfg = JSON.stringify(
      {
        mcpServers: {
          axoloom: {
            command: "axoloom",
            args: ["mcp", "--dir", "."],
          },
        },
      },
      null,
      2
    );
    try {
      await navigator.clipboard.writeText(cfg);
      announce("MCP configuration JSON copied to clipboard");
    } catch (_) {
      announce("Clipboard copy failed");
    }
  });

  document.getElementById("copy-packet-md-btn").addEventListener("click", async () => {
    if (!state.lastPacket) return;
    const p = state.lastPacket;
    const lines = [`# Axoloom Context Packet (${p.estimated_tokens} / ${p.token_budget} tokens)`, ""];
    for (const g of p.guardrails || []) {
      lines.push(`- [Guardrail ${g.project}] ${g.title}: ${g.body}`);
    }
    for (const n of p.notes || []) {
      lines.push(`- [Note / ${n.via || "seed"}] ${n.title} (${n.path}): ${n.summary}`);
    }
    for (const c of p.code_symbols || []) {
      lines.push(`- [${c.kind} / ${c.via || "seed"}] ${c.name} (${c.path}:${c.line_start})`);
    }
    try {
      await navigator.clipboard.writeText(lines.join("\n"));
      announce("Context packet copied to clipboard");
    } catch (_) {
      announce("Clipboard copy failed");
    }
  });

  document.getElementById("open-search-btn").addEventListener("click", openSearchPalette);
  els.searchInput.addEventListener("input", () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => runGlobalSearch(els.searchInput.value), 120);
  });

  // =========================================================================
  // Vault Productivity Surfaces: Templates, Bases, JSON Canvas & Git Source Control
  // =========================================================================

  function randomHex16() {
    const arr = new Uint8Array(8);
    if (window.crypto && window.crypto.getRandomValues) {
      window.crypto.getRandomValues(arr);
    } else {
      for (let i = 0; i < 8; i++) arr[i] = Math.floor(Math.random() * 256);
    }
    return Array.from(arr, (b) => b.toString(16).padStart(2, "0")).join("");
  }

  function snapGrid(v) {
    return Math.round(v / 20) * 20;
  }

  async function loadTemplatesCatalog() {
    try {
      const res = await apiJSON("/api/v1/templates");
      state.templates = res.templates || [];
    } catch (_) {
      state.templates = [];
    }

    els.newNoteTemplateSelect.replaceChildren();
    const blankOpt = document.createElement("option");
    blankOpt.value = "";
    blankOpt.textContent = "Clean Markdown note";
    els.newNoteTemplateSelect.appendChild(blankOpt);

    els.insertTemplateSelect.replaceChildren();
    for (const tpl of state.templates) {
      const opt1 = document.createElement("option");
      opt1.value = tpl.id;
      opt1.textContent = tpl.name;
      els.newNoteTemplateSelect.appendChild(opt1);

      const opt2 = document.createElement("option");
      opt2.value = tpl.id;
      opt2.textContent = tpl.name;
      els.insertTemplateSelect.appendChild(opt2);
    }
    syncTemplateDescription();
  }

  function syncTemplateDescription() {
    const chosen = state.templates.find((t) => t.id === els.insertTemplateSelect.value);
    els.insertTemplateDesc.textContent = chosen ? chosen.description : "";
  }

  els.insertTemplateSelect.addEventListener("change", syncTemplateDescription);

  document.getElementById("insert-template-btn").addEventListener("click", async () => {
    if (!state.activeNote) {
      announce("Select or create a Markdown note first");
      return;
    }
    if (state.templates.length === 0) {
      await loadTemplatesCatalog();
    }
    els.templateDialog.showModal();
  });

  els.templateInsertForm.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    if (!state.activeNote) return;
    const tplID = els.insertTemplateSelect.value;
    if (!tplID) return;
    try {
      const rendered = await apiJSON("/api/v1/templates/render", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          template_id: tplID,
          title: state.activeNote.title || state.activeNote.name || "Untitled",
          project: state.activeNote.project || state.projectLock || "workspace",
        }),
      });
      let snippet = rendered.markdown || "";
      if (els.editor.value.trim().startsWith("---") && snippet.startsWith("---\n")) {
        const fmEnd = snippet.indexOf("\n---\n", 4);
        if (fmEnd >= 0) {
          snippet = snippet.slice(fmEnd + 5).trimStart();
        }
      }
      const start = els.editor.selectionStart || els.editor.value.length;
      const end = els.editor.selectionEnd || start;
      const before = els.editor.value.slice(0, start);
      const after = els.editor.value.slice(end);
      const pad = before && !before.endsWith("\n") ? "\n\n" : "";
      els.editor.value = `${before}${pad}${snippet}${after}`;
      state.dirty = true;
      updateSaveIndicator();
      if (state.mode === "read") {
        setViewMode("split", true);
      }
      renderMarkdownSafe(els.editor.value, els.preview);
      els.templateDialog.close();
      announce(`Inserted ${rendered.name} template`);
    } catch (err) {
      window.alert(err.message);
    }
  });

  // Bases (.base) Database Table & Status Kanban
  let baseSearchTimer = null;

  async function loadBasesView() {
    const params = new URLSearchParams();
    if (state.projectLock) params.set("project", state.projectLock);
    if (els.baseStatusSelect.value) params.set("status", els.baseStatusSelect.value);
    if (els.baseSearchInput.value.trim()) params.set("q", els.baseSearchInput.value.trim());

    try {
      const payload = await apiJSON(`/api/v1/bases?${params.toString()}`);
      state.basePayload = payload;
      renderBasesSurface();
    } catch (err) {
      console.error(err);
    }
  }

  function renderBasesSurface() {
    const rows = (state.basePayload && state.basePayload.rows) || [];
    els.baseRowCount.textContent = `${formatNumber(rows.length)} items`;
    els.baseTableWrap.hidden = state.baseViewMode !== "table";
    els.baseKanbanWrap.hidden = state.baseViewMode !== "kanban";

    if (state.baseViewMode === "table") {
      els.baseRowsBody.replaceChildren();
      if (rows.length === 0) {
        const tr = document.createElement("tr");
        const td = document.createElement("td");
        td.colSpan = 6;
        td.className = "axl-empty-hint";
        td.textContent = "No notes or canvases match the current filter.";
        tr.appendChild(td);
        els.baseRowsBody.appendChild(tr);
        return;
      }

      for (const r of rows) {
        const tr = document.createElement("tr");

        const tdTitle = document.createElement("td");
        const openBtn = document.createElement("button");
        openBtn.type = "button";
        openBtn.className = "axl-row-title-btn";
        const kindTag = document.createElement("span");
        kindTag.className = "axl-kind-tag";
        kindTag.textContent = r.kind === "canvas" ? "canvas" : r.kind === "pdf" ? "pdf" : "md";
        const titleSpan = document.createElement("span");
        titleSpan.textContent = r.title.replace(/\s*\[(Canvas|PDF)\]$/, "");
        openBtn.append(kindTag, titleSpan);
        openBtn.addEventListener("click", () => {
          if (r.kind === "canvas") {
            openCanvasBoard(r.rel_path, true);
          } else {
            openNote(r.id, true);
          }
        });
        tdTitle.appendChild(openBtn);

        const tdProj = document.createElement("td");
        tdProj.textContent = r.project || "root";

        const tdStatus = document.createElement("td");
        if (r.kind === "canvas" || r.kind === "pdf") {
          const pill = document.createElement("span");
          pill.className = "axl-count-pill";
          pill.textContent = r.kind === "pdf" ? "PDF" : "Canvas";
          tdStatus.appendChild(pill);
        } else {
          tdStatus.appendChild(buildInlineStatusSelect(r));
        }

        const tdGuards = document.createElement("td");
        tdGuards.textContent = String(r.guardrails || 0);

        const tdCode = document.createElement("td");
        tdCode.textContent = String(r.code_links || 0);

        const tdFolder = document.createElement("td");
        tdFolder.className = "axl-doc-path";
        tdFolder.textContent = r.folder || "/";

        tr.append(tdTitle, tdProj, tdStatus, tdGuards, tdCode, tdFolder);
        els.baseRowsBody.appendChild(tr);
      }
      return;
    }

    // 4-Column Status Kanban
    els.baseKanbanWrap.replaceChildren();
    const columns = ["Planned", "In Progress", "Active", "Completed"];
    for (const colStatus of columns) {
      const col = document.createElement("div");
      col.className = "axl-kanban-col";

      const colItems = rows.filter((r) => {
        if (r.kind === "canvas") return colStatus === "Active";
        return (r.status || "Active").toLowerCase() === colStatus.toLowerCase();
      });

      const head = document.createElement("div");
      head.className = "axl-kanban-head";
      const hTitle = document.createElement("h3");
      hTitle.className = "axl-ctx-title";
      hTitle.textContent = colStatus;
      const hCount = document.createElement("span");
      hCount.className = "axl-count-pill";
      hCount.textContent = String(colItems.length);
      head.append(hTitle, hCount);

      const list = document.createElement("ul");
      list.className = "axl-kanban-cards";

      if (colItems.length === 0) {
        list.appendChild(emptyItem(`No ${colStatus.toLowerCase()} items`));
      } else {
        for (const item of colItems.slice(0, 40)) {
          const li = document.createElement("li");
          li.className = "axl-kanban-card";

          const titleBtn = document.createElement("button");
          titleBtn.type = "button";
          titleBtn.className = "axl-row-title-btn";
          titleBtn.textContent = item.title;
          titleBtn.addEventListener("click", () => {
            if (item.kind === "canvas") {
              openCanvasBoard(item.rel_path, true);
            } else {
              openNote(item.id, true);
            }
          });

          const meta = document.createElement("span");
          meta.className = "axl-ctx-card-meta";
          meta.textContent = `${item.project || "root"} / ${item.code_links || 0} AST links`;

          li.append(titleBtn, meta);
          if (item.kind !== "canvas" && item.kind !== "pdf") {
            li.appendChild(buildInlineStatusSelect(item));
          }
          list.appendChild(li);
        }
      }

      col.append(head, list);
      els.baseKanbanWrap.appendChild(col);
    }
  }

  function buildInlineStatusSelect(row) {
    const sel = document.createElement("select");
    sel.className = "axl-status-select";
    sel.setAttribute("aria-label", `Status for ${row.title}`);
    const opts = ["Planned", "In Progress", "Active", "Completed"];
    if (row.status && !opts.includes(row.status)) {
      opts.push(row.status);
    }
    for (const st of opts) {
      const opt = document.createElement("option");
      opt.value = st;
      opt.textContent = st;
      sel.appendChild(opt);
    }
    sel.value = row.status || "Active";
    sel.addEventListener("change", async () => {
      try {
        await apiJSON("/api/v1/bases/status", {
          method: "PATCH",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ rel_path: row.rel_path, status: sel.value }),
        });
        row.status = sel.value;
        announce(`Updated ${row.title} status to ${sel.value}`);
        if (state.baseViewMode === "kanban") {
          renderBasesSurface();
        }
      } catch (err) {
        window.alert(err.message);
      }
    });
    return sel;
  }

  for (const b of document.querySelectorAll("[data-base-view]")) {
    b.addEventListener("click", () => {
      state.baseViewMode = b.dataset.baseView;
      for (const peer of document.querySelectorAll("[data-base-view]")) {
        peer.setAttribute("aria-pressed", peer.dataset.baseView === state.baseViewMode ? "true" : "false");
      }
      renderBasesSurface();
    });
  }

  els.baseSearchInput.addEventListener("input", () => {
    clearTimeout(baseSearchTimer);
    baseSearchTimer = setTimeout(loadBasesView, 140);
  });
  els.baseStatusSelect.addEventListener("change", loadBasesView);

  document.getElementById("save-base-file-btn").addEventListener("click", async () => {
    const suggested = state.projectLock ? `Bases/${state.projectLock} Tracker.base` : "Bases/Workspace Tracker.base";
    const rel = window.prompt("Save .base view definition inside vault:", suggested);
    if (!rel) return;
    try {
      const saved = await apiJSON("/api/v1/bases", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          rel_path: rel,
          project: state.projectLock,
          status: els.baseStatusSelect.value,
        }),
      });
      await loadAllWorkspaceData();
      await loadBasesView();
      announce(`Saved ${saved.rel_path}`);
    } catch (err) {
      window.alert(err.message);
    }
  });

  // Interactive JSON Canvas 1.0 Whiteboard Engine (CSP-Compliant HiDPI 2D Canvas)
  function canvasPresetColor(pal, code) {
    switch (String(code || "")) {
      case "1":
        return pal.endpoint;
      case "2":
        return pal.type;
      case "3":
        return pal.table;
      case "4":
        return pal.note;
      case "5":
        return pal.func;
      case "6":
        return pal.edgeWeave;
      default:
        return pal.border;
    }
  }

  function cardDisplayTitle(node) {
    if (node.type === "group") return node.label || "Group";
    if (node.type === "file") return node.file || "Note card";
    if (node.type === "link") return node.url || "Link card";
    const first = String(node.text || "")
      .split("\n")
      .map((l) => l.replace(/^#+\s*/, "").trim())
      .find(Boolean);
    return first ? first.slice(0, 44) : "Text card";
  }

  function createWhiteboardEngine(canvasEl, wrapEl) {
    let width = 800;
    let height = 560;
    let dpr = window.devicePixelRatio || 1;
    let camX = 40;
    let camY = 40;
    let zoom = 1;
    let dragState = null;

    function toWorld(sx, sy) {
      return { x: (sx - camX) / zoom, y: (sy - camY) / zoom };
    }

    function resizeAndDraw() {
      const rect = wrapEl.getBoundingClientRect();
      if (rect.width < 20 || rect.height < 20) return;
      width = rect.width;
      height = rect.height;
      dpr = window.devicePixelRatio || 1;
      canvasEl.width = Math.round(width * dpr);
      canvasEl.height = Math.round(height * dpr);
      draw();
    }

    function fitView() {
      const nodes = (state.activeBoard && state.activeBoard.nodes) || [];
      if (nodes.length === 0) {
        camX = 60;
        camY = 60;
        zoom = 1;
        draw();
        return;
      }
      let minX = Infinity;
      let minY = Infinity;
      let maxX = -Infinity;
      let maxY = -Infinity;
      for (const n of nodes) {
        minX = Math.min(minX, n.x);
        minY = Math.min(minY, n.y);
        maxX = Math.max(maxX, n.x + n.width);
        maxY = Math.max(maxY, n.y + n.height);
      }
      const bw = Math.max(200, maxX - minX + 120);
      const bh = Math.max(160, maxY - minY + 120);
      zoom = Math.max(0.4, Math.min(1.25, Math.min(width / bw, height / bh)));
      camX = Math.round((width - (maxX - minX) * zoom) / 2 - minX * zoom);
      camY = Math.round((height - (maxY - minY) * zoom) / 2 - minY * zoom);
      draw();
    }

    function anchorPoint(node, side) {
      switch (side) {
        case "left":
          return { x: node.x, y: node.y + node.height / 2, dx: -1, dy: 0 };
        case "top":
          return { x: node.x + node.width / 2, y: node.y, dx: 0, dy: -1 };
        case "bottom":
          return { x: node.x + node.width / 2, y: node.y + node.height, dx: 0, dy: 1 };
        default:
          return { x: node.x + node.width, y: node.y + node.height / 2, dx: 1, dy: 0 };
      }
    }

    function drawWrappedLines(ctx, text, x, y, maxW, lineH, maxLines) {
      const paragraphs = String(text || "").split("\n");
      let lineCount = 0;
      for (const rawPara of paragraphs) {
        const clean = rawPara.replace(/^#+\s*/, "").replace(/\*\*/g, "");
        if (!clean.trim()) {
          y += lineH * 0.55;
          continue;
        }
        const words = clean.split(/\s+/);
        let cur = "";
        for (const w of words) {
          const test = cur ? `${cur} ${w}` : w;
          if (ctx.measureText(test).width > maxW && cur) {
            ctx.fillText(cur, x, y);
            y += lineH;
            lineCount++;
            cur = w;
            if (lineCount >= maxLines) return;
          } else {
            cur = test;
          }
        }
        if (cur && lineCount < maxLines) {
          ctx.fillText(cur, x, y);
          y += lineH;
          lineCount++;
          if (lineCount >= maxLines) return;
        }
      }
    }

    function draw() {
      const ctx = canvasEl.getContext("2d");
      if (!ctx) return;
      const pal = readCanvasPalette();

      ctx.save();
      ctx.scale(dpr, dpr);
      ctx.fillStyle = pal.surface;
      ctx.fillRect(0, 0, width, height);

      // Subtle 20px architectural dot grid
      const step = 20 * zoom;
      if (step >= 10) {
        ctx.fillStyle = pal.edgeDim;
        const startX = ((camX % step) + step) % step;
        const startY = ((camY % step) + step) % step;
        for (let gx = startX; gx < width; gx += step) {
          for (let gy = startY; gy < height; gy += step) {
            ctx.fillRect(gx, gy, 1.4, 1.4);
          }
        }
      }

      const nodes = (state.activeBoard && state.activeBoard.nodes) || [];
      const edges = (state.activeBoard && state.activeBoard.edges) || [];

      if (!state.activeCanvasPath && nodes.length === 0) {
        ctx.fillStyle = pal.inkMuted;
        ctx.font = `500 14px ${pal.fontSans}`;
        ctx.textAlign = "center";
        ctx.fillText(
          "No .canvas board selected. Click New canvas in the toolbar to design a visual flow.",
          width / 2,
          height / 2
        );
        ctx.restore();
        return;
      }

      ctx.translate(camX, camY);
      ctx.scale(zoom, zoom);

      const byId = new Map(nodes.map((n) => [n.id, n]));
      const groups = nodes.filter((n) => n.type === "group");
      const cards = nodes.filter((n) => n.type !== "group");

      // 1. Draw Group enclosures
      for (const g of groups) {
        const accent = canvasPresetColor(pal, g.color);
        const isSel = g.id === state.selectedCanvasNodeId;
        ctx.save();
        ctx.fillStyle = pal.lobeAura;
        ctx.strokeStyle = isSel ? pal.pulseCore : accent;
        ctx.lineWidth = isSel ? 2.2 : 1.3;
        ctx.beginPath();
        ctx.roundRect(g.x, g.y, g.width, g.height, 12);
        ctx.fill();
        ctx.stroke();

        ctx.fillStyle = pal.ink;
        ctx.font = `600 13px ${pal.fontSans}`;
        ctx.fillText(g.label || "Group", g.x + 14, g.y + 24);
        ctx.restore();
      }

      // 2. Draw Directional Edges
      for (const e of edges) {
        const src = byId.get(e.fromNode);
        const dst = byId.get(e.toNode);
        if (!src || !dst) continue;
        const a = anchorPoint(src, e.fromSide || "right");
        const b = anchorPoint(dst, e.toSide || "left");
        const dist = Math.max(48, Math.hypot(b.x - a.x, b.y - a.y) * 0.42);
        const c1x = a.x + a.dx * dist;
        const c1y = a.y + a.dy * dist;
        const c2x = b.x + b.dx * dist;
        const c2y = b.y + b.dy * dist;

        ctx.save();
        ctx.strokeStyle = e.color ? canvasPresetColor(pal, e.color) : pal.edgeWeave;
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.moveTo(a.x, a.y);
        ctx.bezierCurveTo(c1x, c1y, c2x, c2y, b.x, b.y);
        ctx.stroke();

        // Arrowhead
        const ang = Math.atan2(b.y - c2y, b.x - c2x);
        ctx.fillStyle = ctx.strokeStyle;
        ctx.beginPath();
        ctx.moveTo(b.x, b.y);
        ctx.lineTo(b.x - 10 * Math.cos(ang - 0.42), b.y - 10 * Math.sin(ang - 0.42));
        ctx.lineTo(b.x - 10 * Math.cos(ang + 0.42), b.y - 10 * Math.sin(ang + 0.42));
        ctx.closePath();
        ctx.fill();

        if (e.label) {
          const mx = (a.x + b.x) / 2;
          const my = (a.y + b.y) / 2;
          ctx.font = `600 11px ${pal.fontSans}`;
          const tw = ctx.measureText(e.label).width + 12;
          ctx.fillStyle = pal.labelBg;
          ctx.beginPath();
          ctx.roundRect(mx - tw / 2, my - 10, tw, 20, 6);
          ctx.fill();
          ctx.fillStyle = pal.ink;
          ctx.textAlign = "center";
          ctx.textBaseline = "middle";
          ctx.fillText(e.label, mx, my);
        }
        ctx.restore();
      }

      // 3. Draw Text / File / Link Cards
      for (const c of cards) {
        const accent = canvasPresetColor(pal, c.color);
        const isSel = c.id === state.selectedCanvasNodeId;
        ctx.save();
        ctx.fillStyle = pal.labelBg;
        ctx.strokeStyle = isSel ? pal.pulseCore : pal.border;
        ctx.lineWidth = isSel ? 2.4 : 1.2;
        ctx.beginPath();
        ctx.roundRect(c.x, c.y, c.width, c.height, 10);
        ctx.fill();
        ctx.stroke();

        // Top color bar
        ctx.fillStyle = accent;
        ctx.beginPath();
        ctx.roundRect(c.x + 1, c.y + 1, c.width - 2, 5, [9, 9, 0, 0]);
        ctx.fill();

        // Clip interior text
        ctx.beginPath();
        ctx.rect(c.x + 12, c.y + 12, c.width - 24, c.height - 20);
        ctx.clip();

        if (c.type === "file") {
          ctx.fillStyle = pal.note;
          ctx.font = `600 11px ${pal.fontMono}`;
          ctx.fillText("Vault note", c.x + 14, c.y + 26);
          ctx.fillStyle = pal.ink;
          ctx.font = `600 13px ${pal.fontSans}`;
          drawWrappedLines(ctx, c.file || "Select note", c.x + 14, c.y + 46, c.width - 28, 18, 4);
        } else {
          const lines = String(c.text || c.url || "").split("\n");
          const firstLine = (lines[0] || "").replace(/^#+\s*/, "").trim();
          const bodyText = lines.slice(1).join("\n").trim();
          ctx.fillStyle = pal.ink;
          ctx.font = `600 13.5px ${pal.fontSans}`;
          ctx.fillText(firstLine || "Card", c.x + 14, c.y + 28);

          ctx.fillStyle = pal.inkMuted;
          ctx.font = `400 12.5px ${pal.fontSans}`;
          drawWrappedLines(ctx, bodyText, c.x + 14, c.y + 48, c.width - 28, 17, Math.max(2, Math.floor((c.height - 56) / 17)));
        }
        ctx.restore();

        // Resize grip on selected card
        if (isSel) {
          ctx.save();
          ctx.fillStyle = pal.pulseCore;
          ctx.fillRect(c.x + c.width - 10, c.y + c.height - 10, 8, 8);
          ctx.restore();
        }
      }

      // Draw selection grip for selected group as well
      const selGroup = groups.find((g) => g.id === state.selectedCanvasNodeId);
      if (selGroup) {
        ctx.save();
        ctx.fillStyle = pal.pulseCore;
        ctx.fillRect(selGroup.x + selGroup.width - 10, selGroup.y + selGroup.height - 10, 8, 8);
        ctx.restore();
      }

      ctx.restore();
    }

    function hitTest(wx, wy) {
      const nodes = (state.activeBoard && state.activeBoard.nodes) || [];
      const cards = nodes.filter((n) => n.type !== "group");
      const groups = nodes.filter((n) => n.type === "group");
      const ordered = [...cards.slice().reverse(), ...groups.slice().reverse()];
      for (const n of ordered) {
        if (wx >= n.x && wx <= n.x + n.width && wy >= n.y && wy <= n.y + n.height) {
          const onResize =
            n.id === state.selectedCanvasNodeId &&
            wx >= n.x + n.width - 18 &&
            wy >= n.y + n.height - 18;
          return { node: n, resize: onResize };
        }
      }
      return null;
    }

    canvasEl.addEventListener("pointerdown", (ev) => {
      const rect = canvasEl.getBoundingClientRect();
      const sx = ev.clientX - rect.left;
      const sy = ev.clientY - rect.top;
      const w = toWorld(sx, sy);
      const hit = hitTest(w.x, w.y);
      canvasEl.setPointerCapture(ev.pointerId);

      if (hit) {
        selectCanvasNode(hit.node.id);
        dragState = {
          mode: hit.resize ? "resize" : "move",
          node: hit.node,
          startSX: sx,
          startSY: sy,
          origX: hit.node.x,
          origY: hit.node.y,
          origW: hit.node.width,
          origH: hit.node.height,
        };
      } else {
        selectCanvasNode("");
        dragState = {
          mode: "pan",
          startSX: sx,
          startSY: sy,
          origCamX: camX,
          origCamY: camY,
        };
      }
      draw();
    });

    canvasEl.addEventListener("pointermove", (ev) => {
      if (!dragState) return;
      const rect = canvasEl.getBoundingClientRect();
      const sx = ev.clientX - rect.left;
      const sy = ev.clientY - rect.top;
      const dx = sx - dragState.startSX;
      const dy = sy - dragState.startSY;

      if (dragState.mode === "pan") {
        camX = dragState.origCamX + dx;
        camY = dragState.origCamY + dy;
      } else if (dragState.mode === "move") {
        dragState.node.x = snapGrid(dragState.origX + dx / zoom);
        dragState.node.y = snapGrid(dragState.origY + dy / zoom);
        markCanvasDirty(true);
      } else if (dragState.mode === "resize") {
        dragState.node.width = Math.max(140, snapGrid(dragState.origW + dx / zoom));
        dragState.node.height = Math.max(80, snapGrid(dragState.origH + dy / zoom));
        markCanvasDirty(true);
      }
      draw();
    });

    canvasEl.addEventListener("pointerup", () => {
      dragState = null;
    });

    canvasEl.addEventListener("dblclick", (ev) => {
      const rect = canvasEl.getBoundingClientRect();
      const w = toWorld(ev.clientX - rect.left, ev.clientY - rect.top);
      const hit = hitTest(w.x, w.y);
      if (hit && hit.node.type === "file" && hit.node.file) {
        openNote(hit.node.file, true);
      } else if (hit) {
        els.cvTextInput.focus();
      }
    });

    canvasEl.addEventListener(
      "wheel",
      (ev) => {
        ev.preventDefault();
        const rect = canvasEl.getBoundingClientRect();
        const mx = ev.clientX - rect.left;
        const my = ev.clientY - rect.top;
        const factor = ev.deltaY < 0 ? 1.1 : 0.9;
        const nextZoom = Math.max(0.35, Math.min(2.4, zoom * factor));
        camX = mx - ((mx - camX) / zoom) * nextZoom;
        camY = my - ((my - camY) / zoom) * nextZoom;
        zoom = nextZoom;
        draw();
      },
      { passive: false }
    );

    if (window.ResizeObserver) {
      new ResizeObserver(() => {
        if (state.surface === "canvas") resizeAndDraw();
      }).observe(wrapEl);
    }

    function viewportCenterWorld() {
      return toWorld(width / 2, height / 2);
    }

    return { resizeAndDraw, draw, fitView, viewportCenterWorld };
  }

  const whiteboardEngine = createWhiteboardEngine(els.whiteboardCanvas, els.whiteboardWrap);

  function markCanvasDirty(flag) {
    state.canvasDirty = flag;
    els.canvasSaveBtn.textContent = flag ? "Save .canvas *" : "Save .canvas";
  }

  async function refreshCanvasBoardsList() {
    const res = await apiJSON("/api/v1/canvases");
    state.canvasBoards = res.boards || [];
    els.canvasBoardSelect.replaceChildren();
    if (state.canvasBoards.length === 0) {
      const opt = document.createElement("option");
      opt.value = "";
      opt.textContent = "No .canvas board yet";
      els.canvasBoardSelect.appendChild(opt);
      return;
    }
    for (const b of state.canvasBoards) {
      const opt = document.createElement("option");
      opt.value = b.rel_path;
      opt.textContent = `${b.name} (${b.node_count} cards)`;
      els.canvasBoardSelect.appendChild(opt);
    }
    if (state.activeCanvasPath) {
      els.canvasBoardSelect.value = state.activeCanvasPath;
    }
  }

  async function ensureCanvasLoaded() {
    await refreshCanvasBoardsList();
    if (!state.activeCanvasPath && state.canvasBoards.length > 0) {
      await openCanvasBoard(state.canvasBoards[0].rel_path, false);
    } else {
      renderCanvasInspector();
      whiteboardEngine.resizeAndDraw();
    }
  }

  async function openCanvasBoard(relPath, pushURL = true) {
    if (!relPath) return;
    if (state.canvasDirty && !window.confirm("Discard unsaved changes on the current canvas?")) {
      return;
    }
    const data = await apiJSON(`/api/v1/canvas?rel_path=${encodeURIComponent(relPath)}`);
    state.activeCanvasPath = data.rel_path;
    state.activeBoard = data.board || { nodes: [], edges: [] };
    state.selectedCanvasNodeId = "";
    markCanvasDirty(false);
    await refreshCanvasBoardsList();
    els.canvasBoardSelect.value = state.activeCanvasPath;
    els.canvasStatusReadout.textContent = `${state.activeBoard.nodes.length} cards, ${state.activeBoard.edges.length} edges`;
    renderCanvasInspector();
    if (state.surface !== "canvas") {
      switchSurface("canvas", pushURL);
    } else if (pushURL) {
      syncURL();
    }
    setTimeout(() => whiteboardEngine.fitView(), 20);
  }

  function selectCanvasNode(nodeId) {
    state.selectedCanvasNodeId = nodeId || "";
    renderCanvasInspector();
  }

  function renderCanvasInspector() {
    const nodes = (state.activeBoard && state.activeBoard.nodes) || [];
    const edges = (state.activeBoard && state.activeBoard.edges) || [];
    const sel = nodes.find((n) => n.id === state.selectedCanvasNodeId);

    if (!sel) {
      els.cvInspectorTitle.textContent = state.activeCanvasPath || "Canvas inspector";
      els.cvNodeTypePill.textContent = "Board";
      els.cvEmptyHint.hidden = false;
      els.cvCardForm.hidden = true;
      els.cvConnectSection.hidden = true;
      return;
    }

    els.cvInspectorTitle.textContent = cardDisplayTitle(sel);
    els.cvNodeTypePill.textContent = sel.type;
    els.cvEmptyHint.hidden = true;
    els.cvCardForm.hidden = false;
    els.cvConnectSection.hidden = false;

    if (sel.type === "group") {
      els.cvTextInput.value = sel.label || "";
    } else if (sel.type === "file") {
      els.cvTextInput.value = sel.file || "";
    } else if (sel.type === "link") {
      els.cvTextInput.value = sel.url || "";
    } else {
      els.cvTextInput.value = sel.text || "";
    }
    els.cvColorSelect.value = sel.color || "";
    els.cvOpenNoteBtn.hidden = sel.type !== "file" || !sel.file;

    // Populate target card dropdown for arrow creation
    els.cvTargetSelect.replaceChildren();
    for (const peer of nodes) {
      if (peer.id === sel.id) continue;
      const opt = document.createElement("option");
      opt.value = peer.id;
      opt.textContent = `[${peer.type}] ${cardDisplayTitle(peer)}`;
      els.cvTargetSelect.appendChild(opt);
    }

    // List connected arrows
    els.cvEdgesList.replaceChildren();
    const byId = new Map(nodes.map((n) => [n.id, n]));
    const connected = edges.filter((e) => e.fromNode === sel.id || e.toNode === sel.id);
    if (connected.length === 0) {
      els.cvEdgesList.appendChild(emptyItem("No arrows attached to this card yet."));
    } else {
      for (const e of connected) {
        const li = document.createElement("li");
        li.className = "axl-hub-item";
        const row = document.createElement("div");
        row.className = "axl-ctx-heading";
        const other = byId.get(e.fromNode === sel.id ? e.toNode : e.fromNode);
        const dir = e.fromNode === sel.id ? "to" : "from";
        const txt = document.createElement("span");
        txt.className = "axl-doc-path";
        txt.textContent = `${dir} ${other ? cardDisplayTitle(other) : e.toNode}${e.label ? ` (${e.label})` : ""}`;

        const delBtn = document.createElement("button");
        delBtn.type = "button";
        delBtn.className = "axl-link-btn";
        delBtn.textContent = "Remove";
        delBtn.addEventListener("click", () => {
          state.activeBoard.edges = state.activeBoard.edges.filter((ed) => ed.id !== e.id);
          markCanvasDirty(true);
          renderCanvasInspector();
          whiteboardEngine.draw();
        });
        row.append(txt, delBtn);
        li.appendChild(row);
        els.cvEdgesList.appendChild(li);
      }
    }
  }

  els.cvTextInput.addEventListener("input", () => {
    const sel = (state.activeBoard.nodes || []).find((n) => n.id === state.selectedCanvasNodeId);
    if (!sel) return;
    if (sel.type === "group") sel.label = els.cvTextInput.value;
    else if (sel.type === "file") sel.file = els.cvTextInput.value.trim();
    else if (sel.type === "link") sel.url = els.cvTextInput.value.trim();
    else sel.text = els.cvTextInput.value;
    els.cvInspectorTitle.textContent = cardDisplayTitle(sel);
    markCanvasDirty(true);
    whiteboardEngine.draw();
  });

  els.cvColorSelect.addEventListener("change", () => {
    const sel = (state.activeBoard.nodes || []).find((n) => n.id === state.selectedCanvasNodeId);
    if (!sel) return;
    sel.color = els.cvColorSelect.value;
    markCanvasDirty(true);
    whiteboardEngine.draw();
  });

  els.cvOpenNoteBtn.addEventListener("click", () => {
    const sel = (state.activeBoard.nodes || []).find((n) => n.id === state.selectedCanvasNodeId);
    if (sel && sel.file) openNote(sel.file, true);
  });

  els.cvDeleteCardBtn.addEventListener("click", () => {
    const id = state.selectedCanvasNodeId;
    if (!id) return;
    state.activeBoard.nodes = (state.activeBoard.nodes || []).filter((n) => n.id !== id);
    state.activeBoard.edges = (state.activeBoard.edges || []).filter((e) => e.fromNode !== id && e.toNode !== id);
    state.selectedCanvasNodeId = "";
    markCanvasDirty(true);
    renderCanvasInspector();
    whiteboardEngine.draw();
  });

  els.cvEdgeForm.addEventListener("submit", (ev) => {
    ev.preventDefault();
    const fromID = state.selectedCanvasNodeId;
    const toID = els.cvTargetSelect.value;
    if (!fromID || !toID) return;
    const fromNode = state.activeBoard.nodes.find((n) => n.id === fromID);
    const toNode = state.activeBoard.nodes.find((n) => n.id === toID);
    let fromSide = "right";
    let toSide = "left";
    if (fromNode && toNode && Math.abs(toNode.y - fromNode.y) > Math.abs(toNode.x - fromNode.x)) {
      fromSide = toNode.y >= fromNode.y ? "bottom" : "top";
      toSide = toNode.y >= fromNode.y ? "top" : "bottom";
    }
    state.activeBoard.edges.push({
      id: randomHex16(),
      fromNode: fromID,
      fromSide,
      toNode: toID,
      toSide,
      toEnd: "arrow",
      label: els.cvEdgeLabel.value.trim(),
    });
    els.cvEdgeLabel.value = "";
    markCanvasDirty(true);
    renderCanvasInspector();
    whiteboardEngine.draw();
  });

  function addCardToCanvas(kind) {
    if (!state.activeCanvasPath) {
      els.newCanvasInput.value = state.projectLock
        ? `Canvases/${state.projectLock} Architecture.canvas`
        : "Canvases/Architecture Flow.canvas";
      els.newCanvasDialog.showModal();
      return;
    }
    const c = whiteboardEngine.viewportCenterWorld();
    const node = {
      id: randomHex16(),
      type: kind,
      x: snapGrid(c.x - 130),
      y: snapGrid(c.y - 80),
      width: kind === "group" ? 520 : 260,
      height: kind === "group" ? 280 : 160,
      color: kind === "group" ? "5" : "4",
    };
    if (kind === "group") {
      node.label = "Subsystem Boundary";
    } else if (kind === "file") {
      node.file = (state.activeNote && state.activeNote.rel_path) || (state.tree[0] && state.tree[0].rel_path) || "README.md";
      node.color = "6";
    } else {
      node.text = "## Component Step\n\nDescribe responsibility and cite `FunctionName` in backticks.";
    }
    state.activeBoard.nodes.push(node);
    selectCanvasNode(node.id);
    markCanvasDirty(true);
    whiteboardEngine.draw();
    els.cvTextInput.focus();
  }

  document.getElementById("canvas-add-text-btn").addEventListener("click", () => addCardToCanvas("text"));
  document.getElementById("canvas-add-group-btn").addEventListener("click", () => addCardToCanvas("group"));
  document.getElementById("canvas-add-file-btn").addEventListener("click", () => addCardToCanvas("file"));
  document.getElementById("canvas-fit-btn").addEventListener("click", () => whiteboardEngine.fitView());

  els.canvasBoardSelect.addEventListener("change", () => {
    if (els.canvasBoardSelect.value) {
      openCanvasBoard(els.canvasBoardSelect.value, true);
    }
  });

  document.getElementById("new-canvas-btn").addEventListener("click", () => {
    els.newCanvasInput.value = state.projectLock
      ? `Canvases/${state.projectLock} Flow.canvas`
      : "Canvases/System Flow.canvas";
    els.newCanvasDialog.showModal();
  });

  els.newCanvasForm.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const rel = els.newCanvasInput.value.trim();
    if (!rel) return;
    try {
      const created = await apiJSON("/api/v1/canvas", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ rel_path: rel, project: state.projectLock }),
      });
      els.newCanvasDialog.close();
      state.canvasDirty = false;
      await loadAllWorkspaceData();
      await openCanvasBoard(created.rel_path, true);
      announce(`Created JSON Canvas ${created.rel_path}`);
    } catch (err) {
      window.alert(err.message);
    }
  });

  async function saveActiveCanvas() {
    if (!state.activeCanvasPath) return;
    const saved = await apiJSON("/api/v1/canvas", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        rel_path: state.activeCanvasPath,
        board: state.activeBoard,
      }),
    });
    state.activeBoard = saved.board || state.activeBoard;
    markCanvasDirty(false);
    await loadAllWorkspaceData();
    await refreshCanvasBoardsList();
    els.canvasStatusReadout.textContent = `Saved & indexed ${saved.rel_path} into connectome`;
    announce(`Saved ${saved.rel_path} and updated AI synapses`);
  }

  els.canvasSaveBtn.addEventListener("click", () => {
    saveActiveCanvas().catch((err) => window.alert(err.message));
  });

  // Stage 7: Git Source Control & Unified Diff Viewer
  async function loadGitControl() {
    try {
      const res = await apiJSON("/api/v1/git/status");
      state.gitRepos = res.repos || [];
      renderGitControl();
    } catch (err) {
      console.error(err);
    }
  }

  function renderGitControl() {
    const repos = state.gitRepos || [];
    const vaultRepo = repos.find((r) => r.kind === "vault");
    if (vaultRepo) {
      const syncMeta =
        vaultRepo.ahead || vaultRepo.behind
          ? ` (+${vaultRepo.ahead} / -${vaultRepo.behind})`
          : "";
      els.gitVaultBranch.textContent = `${vaultRepo.branch}${syncMeta}`;
    } else {
      els.gitVaultBranch.textContent = "no-git";
    }

    let totalChanges = 0;
    let firstDirty = null;
    for (const r of repos) {
      const chs = r.changes || [];
      totalChanges += chs.length;
      if (!firstDirty && chs.length > 0) {
        firstDirty = { repoID: r.id, repoName: r.name, relPath: chs[0].rel_path };
      }
    }
    els.gitDirtyTotal.textContent = `${totalChanges} changed across ${repos.length} repos`;

    els.gitReposList.replaceChildren();
    if (repos.length === 0) {
      els.gitReposList.appendChild(emptyItem("No Git repositories detected in workspace."));
      return;
    }

    for (const r of repos) {
      const changes = r.changes || [];
      const headerLi = document.createElement("li");
      headerLi.className = "axl-git-repo-head";
      const title = document.createElement("span");
      title.textContent = `${r.kind === "vault" ? "Vault:" : "Repo:"} ${r.name} (${r.branch})`;
      const badge = document.createElement("span");
      badge.className = "axl-count-pill";
      badge.textContent = r.clean ? "Clean" : String(changes.length);
      headerLi.append(title, badge);
      els.gitReposList.appendChild(headerLi);

      for (const ch of changes) {
        const li = document.createElement("li");
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "axl-git-file-btn";
        const key = `${r.id}:${ch.rel_path}`;
        btn.dataset.gitKey = key;
        btn.setAttribute("aria-current", state.activeGitDiff === key ? "true" : "false");

        const code = document.createElement("span");
        code.className = "axl-git-status-code";
        code.textContent = ch.status;

        const nm = document.createElement("span");
        nm.className = "axl-truncate";
        nm.textContent = ch.rel_path;

        btn.append(code, nm);
        btn.addEventListener("click", () => inspectGitDiff(r.id, r.name, ch.rel_path));
        li.appendChild(btn);
        els.gitReposList.appendChild(li);
      }
    }

    if (firstDirty && !state.activeGitDiff) {
      inspectGitDiff(firstDirty.repoID, firstDirty.repoName, firstDirty.relPath);
    } else if (!firstDirty) {
      state.activeGitDiff = null;
      els.gitDiffTitle.textContent = "Working trees clean";
      els.gitDiffRepo.textContent = `${repos.length} repositories verified`;
      els.gitImpactBar.hidden = true;
      els.gitDiffBox.replaceChildren(emptyItem("No uncommitted changes in the vault or indexed code repositories."));
    }
  }

  async function inspectGitDiff(repoID, repoName, relPath) {
    const key = `${repoID}:${relPath}`;
    state.activeGitDiff = key;
    for (const b of els.gitReposList.querySelectorAll(".axl-git-file-btn")) {
      b.setAttribute("aria-current", b.dataset.gitKey === key ? "true" : "false");
    }

    els.gitDiffTitle.textContent = relPath;
    els.gitDiffRepo.textContent = repoName;
    els.gitImpactBar.hidden = true;
    els.gitImpactBar.replaceChildren();
    els.gitDiffBox.replaceChildren();
    try {
      const res = await apiJSON(
        `/api/v1/git/diff?repo_id=${encodeURIComponent(repoID)}&rel_path=${encodeURIComponent(relPath)}`
      );

      const imp = res.impact || {};
      const syms = (imp.matched_nodes || []).filter((n) => n.kind !== "file");
      const callers = imp.callers || [];
      const tests = imp.related_tests || [];
      const notes = imp.linked_notes || [];

      if (syms.length > 0 || callers.length > 0 || notes.length > 0 || tests.length > 0) {
        els.gitImpactBar.hidden = false;
        const label = document.createElement("strong");
        label.textContent = "Diff impact:";
        els.gitImpactBar.appendChild(label);

        const statsSpan = document.createElement("span");
        statsSpan.textContent = `${syms.length} symbols, ${callers.length} upstream callers, ${tests.length} tests, ${notes.length} vault notes`;
        els.gitImpactBar.appendChild(statsSpan);

        for (const n of notes.slice(0, 2)) {
          const nb = document.createElement("button");
          nb.type = "button";
          nb.className = "axl-link-btn";
          nb.textContent = `Doc: ${n.title}`;
          nb.addEventListener("click", () => openNote(n.id, true));
          els.gitImpactBar.appendChild(nb);
        }
      }

      const raw = res.diff || "(No diff output)";
      const lines = raw.split("\n");
      let ln = 1;
      for (const line of lines) {
        const div = document.createElement("div");
        div.className = "axl-diff-line";
        const num = document.createElement("span");
        num.className = "axl-diff-ln";
        const code = document.createElement("span");
        if (line.startsWith("+") && !line.startsWith("+++")) {
          div.classList.add("axl-diff-add");
          num.textContent = String(ln++);
        } else if (line.startsWith("-") && !line.startsWith("---")) {
          div.classList.add("axl-diff-del");
          num.textContent = "-";
        } else if (line.startsWith("@@")) {
          div.classList.add("axl-diff-hunk");
          num.textContent = "@@";
        } else if (line.startsWith("---") || line.startsWith("+++") || line.startsWith("diff ") || line.startsWith("index ")) {
          num.textContent = "";
        } else {
          num.textContent = String(ln++);
        }
        code.textContent = line || " ";
        div.append(num, code);
        els.gitDiffBox.appendChild(div);
      }
    } catch (err) {
      els.gitDiffBox.appendChild(emptyItem(err.message));
    }
  }

  document.getElementById("git-refresh-btn").addEventListener("click", () => {
    loadGitControl();
    announce("Refreshed Git working-tree status");
  });

  document.getElementById("git-pull-vault-btn").addEventListener("click", async () => {
    setAgentState("busy", "Pulling vault");
    try {
      const res = await apiJSON("/api/v1/git/pull", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ repo_id: "vault" }),
      });
      await loadAllWorkspaceData();
      await loadGitControl();
      announce(res.output || "Fast-forward pull completed");
    } catch (err) {
      window.alert(err.message);
      updateAgentReadyBadge();
    }
  });

  els.gitCommitForm.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const msg = els.gitCommitMsg.value.trim();
    if (!msg) return;
    try {
      const res = await apiJSON("/api/v1/git/commit", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ message: msg }),
      });
      els.gitCommitMsg.value = "";
      await loadAllWorkspaceData();
      await loadGitControl();
      announce(`Committed vault changes: ${res.output.split("\n")[0]}`);
    } catch (err) {
      window.alert(err.message);
    }
  });

  document.getElementById("open-new-note-btn").addEventListener("click", async () => {
    if (state.templates.length === 0) {
      await loadTemplatesCatalog();
    }
    els.newNoteInput.value = "";
    els.newNoteProjectInput.value = state.projectLock || "";
    els.newNoteTemplateSelect.value = "";
    els.newNoteDialog.showModal();
  });

  els.newNoteForm.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const rel = els.newNoteInput.value.trim();
    if (!rel) return;
    const tplID = els.newNoteTemplateSelect.value;
    const projScope = els.newNoteProjectInput.value.trim() || state.projectLock || "";
    const baseName = rel.split("/").pop().replace(/\.md$/i, "") || "Untitled";
    try {
      let initialContent = "";
      if (tplID) {
        const rendered = await apiJSON("/api/v1/templates/render", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            template_id: tplID,
            title: baseName,
            project: projScope || "workspace",
          }),
        });
        initialContent = rendered.markdown || "";
      } else if (projScope) {
        initialContent = `---\nproject: ${projScope}\nstatus: Active\n---\n\n# ${baseName}\n\n`;
      }
      const created = await apiJSON("/api/v1/note", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ rel_path: rel, content: initialContent }),
      });
      els.newNoteDialog.close();
      await loadAllWorkspaceData();
      await openNote(created.id || created.rel_path, true);
      setViewMode("split", true);
    } catch (err) {
      window.alert(err.message);
    }
  });

  document.getElementById("reindex-btn").addEventListener("click", async () => {
    setAgentState("busy", "Syncing index");
    await apiJSON("/api/v1/reindex", { method: "POST" });
    await loadAllWorkspaceData();
    if (state.surface === "graph") loadMainGraph();
    announce("Workspace index synchronized");
  });

  document.getElementById("open-clip-btn").addEventListener("click", () => {
    els.clipUrlInput.value = "";
    els.clipProjectInput.value = state.projectLock || "";
    els.clipDialog.showModal();
  });

  els.clipForm.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const url = els.clipUrlInput.value.trim();
    if (!url) return;
    els.clipSubmitBtn.disabled = true;
    setAgentState("busy", "Clipping article");
    try {
      const created = await apiJSON("/api/v1/clip", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          url,
          folder: els.clipFolderInput.value.trim() || "Inbox",
          project: els.clipProjectInput.value.trim(),
        }),
      });
      els.clipDialog.close();
      await loadAllWorkspaceData();
      await openNote(created.id || created.rel_path, true);
      announce(`Clipped ${created.title || created.rel_path}`);
    } catch (err) {
      window.alert(err.message);
      updateAgentReadyBadge();
    } finally {
      els.clipSubmitBtn.disabled = false;
    }
  });

  els.moveBtn.addEventListener("click", () => {
    if (!state.activeNote) return;
    els.moveNoteInput.value = state.activeNote.rel_path;
    els.moveNoteDialog.showModal();
  });

  els.moveNoteForm.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    if (!state.activeNote) return;
    const toRel = els.moveNoteInput.value.trim();
    if (!toRel || toRel === state.activeNote.rel_path) {
      els.moveNoteDialog.close();
      return;
    }
    try {
      const moved = await apiJSON("/api/v1/note", {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          from_rel_path: state.activeNote.rel_path,
          to_rel_path: toRel,
        }),
      });
      els.moveNoteDialog.close();
      state.dirty = false;
      await loadAllWorkspaceData();
      await openNote(moved.id || moved.rel_path, true);
      announce(`Moved note to ${moved.rel_path}`);
    } catch (err) {
      window.alert(err.message);
    }
  });

  els.deleteBtn.addEventListener("click", () => {
    if (!state.activeNote) return;
    els.deleteNoteDesc.textContent = `Move "${state.activeNote.rel_path}" safely to .axoloom/trash/ and remove it from active search and the connectome?`;
    els.deleteNoteDialog.showModal();
  });

  els.confirmDeleteNoteBtn.addEventListener("click", async () => {
    if (!state.activeNote) return;
    const targetRel = state.activeNote.rel_path;
    try {
      await apiJSON(`/api/v1/note?rel_path=${encodeURIComponent(targetRel)}`, {
        method: "DELETE",
      });
      els.deleteNoteDialog.close();
      state.activeNote = null;
      state.dirty = false;
      els.moveBtn.hidden = true;
      els.deleteBtn.hidden = true;
      els.saveBtn.hidden = true;
      await loadAllWorkspaceData();
      if (state.tree.length > 0) {
        await openNote(state.tree[0].id, true);
      } else {
        switchSurface("overview", true);
      }
      announce(`Moved ${targetRel} to Axoloom trash`);
    } catch (err) {
      window.alert(err.message);
    }
  });

  window.addEventListener("keydown", (ev) => {
    if ((ev.metaKey || ev.ctrlKey) && ev.key.toLowerCase() === "k") {
      ev.preventDefault();
      openSearchPalette();
    } else if ((ev.metaKey || ev.ctrlKey) && ev.key.toLowerCase() === "s") {
      if (state.surface === "canvas" && state.activeCanvasPath) {
        ev.preventDefault();
        saveActiveCanvas().catch((e) => window.alert(e.message));
      } else if (state.activeNote && (state.dirty || state.mode !== "read")) {
        ev.preventDefault();
        saveActiveNote().catch((e) => window.alert(e.message));
      }
    }
  });

  window.addEventListener("storage", (ev) => {
    if (ev.key === "color-scheme") {
      const meta = document.querySelector('meta[name="color-scheme"]');
      meta.content = ev.newValue ?? "light dark";
      mainGraphEngine.draw();
      localGraphEngine.draw();
      whiteboardEngine.draw();
    } else if (ev.key === "axl-surface-theme" && ev.newValue) {
      document.documentElement.dataset.axlTheme = ev.newValue;
      els.surfaceThemeSelect.value = ev.newValue;
      mainGraphEngine.draw();
      localGraphEngine.draw();
      whiteboardEngine.draw();
    }
  });

  (async () => {
    try {
      await Promise.all([loadAllWorkspaceData(), loadTemplatesCatalog()]);
      const params = new URLSearchParams(window.location.search);
      const proj = params.get("project");
      if (proj) {
        state.projectLock = proj;
        els.projectSelect.value = proj;
        updateAgentReadyBadge();
        renderNestedTree();
      }
      const initialMode = params.get("mode");
      if (initialMode === "edit" || initialMode === "split" || initialMode === "read") {
        setViewMode(initialMode, false);
      }
      const targetNote = params.get("note");
      const targetCanvas = params.get("canvas");
      const view = params.get("view");
      const focus = params.get("focus");
      if (focus) {
        state.graphFocus = focus;
      }

      if (targetCanvas) {
        await openCanvasBoard(targetCanvas, false);
      } else if (targetNote) {
        await openNote(targetNote, false);
      } else if (view === "bases") {
        switchSurface("bases", false);
      } else if (view === "canvas") {
        switchSurface("canvas", false);
      } else if (view === "git") {
        switchSurface("git", false);
      } else if (view === "graph" || focus) {
        switchSurface("graph", false);
      } else if (view === "agent") {
        switchSurface("agent", false);
      } else if (view === "vault" && state.tree.length > 0) {
        await openNote(state.tree[0].id, false);
      } else {
        switchSurface("overview", false);
      }
    } catch (err) {
      setAgentState("busy", "Index error");
      console.error(err);
    }
  })();
})();
