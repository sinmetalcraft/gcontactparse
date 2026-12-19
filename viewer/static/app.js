(() => {
  "use strict";

  const CATEGORY_ORDER = [
    "ALL",
    "SECURITY",
    "SUSPENSION",
    "TECHNICAL_INCIDENTS",
    "BILLING",
    "TECHNICAL",
    "PRODUCT_UPDATES",
    "LEGAL",
    "UNKNOWN",
  ];

  const CATEGORY_LABELS = {
    ALL: "All",
    BILLING: "Billing",
    LEGAL: "Legal",
    PRODUCT_UPDATES: "Product Updates",
    SECURITY: "Security",
    SUSPENSION: "Suspension",
    TECHNICAL: "Technical",
    TECHNICAL_INCIDENTS: "Technical Incidents",
    UNKNOWN: "Unknown",
  };

  const state = {
    all: [],
    filtered: [],
    category: "ALL",
    project: "",
    language: "",
    query: "",
    sortCol: 0,
    sortDir: "descending",
    source: "",
    canRefresh: false,
  };

  const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });

  const el = {
    sourceLabel: document.getElementById("source-label"),
    fileInput: document.getElementById("file-input"),
    exportBtn: document.getElementById("export-btn"),
    refreshBtn: document.getElementById("refresh-btn"),
    themeToggle: document.getElementById("theme-toggle"),
    statTotal: document.getElementById("stat-total"),
    statFilteredHint: document.getElementById("stat-filtered-hint"),
    statProjects: document.getElementById("stat-projects"),
    statBilling: document.getElementById("stat-billing"),
    statActionable: document.getElementById("stat-actionable"),
    categoryChips: document.getElementById("category-chips"),
    searchInput: document.getElementById("search-input"),
    projectSelect: document.getElementById("project-select"),
    langSelect: document.getElementById("lang-select"),
    clearFiltersBtn: document.getElementById("clear-filters-btn"),
    tableStatus: document.getElementById("table-status"),
    table: document.getElementById("notifications-table"),
    tbody: document.getElementById("notifications-tbody"),
    emptyState: document.getElementById("empty-state"),
    emptyTitle: document.getElementById("empty-title"),
    emptyDesc: document.getElementById("empty-desc"),
    dropZone: document.getElementById("drop-zone"),
    dialog: document.getElementById("detail-dialog"),
    detailBadges: document.getElementById("detail-badges"),
    detailTitle: document.getElementById("detail-title"),
    detailMeta: document.getElementById("detail-meta"),
    detailBody: document.getElementById("detail-body"),
  };

  function setupThemeToggle() {
    const meta = document.querySelector('meta[name="color-scheme"]');
    const mediaDark = window.matchMedia("(prefers-color-scheme: dark)");

    const applySaved = () => {
      try {
        const saved = localStorage.getItem("color-scheme");
        meta.content = saved === "light" || saved === "dark" ? saved : "light dark";
      } catch (_) {
        meta.content = "light dark";
      }
    };

    el.themeToggle.addEventListener("click", () => {
      let saved = null;
      try {
        saved = localStorage.getItem("color-scheme");
      } catch (_) {}

      const systemScheme = mediaDark.matches ? "dark" : "light";
      const currentRendered = saved === "light" || saved === "dark" ? saved : systemScheme;
      const target = currentRendered === "dark" ? "light" : "dark";

      try {
        if (target === systemScheme) {
          localStorage.removeItem("color-scheme");
          meta.content = "light dark";
        } else {
          localStorage.setItem("color-scheme", target);
          meta.content = target;
        }
      } catch (_) {
        meta.content = target;
      }
    });

    window.addEventListener("storage", (event) => {
      if (event.key === "color-scheme") applySaved();
    });
  }

  function setupDialogFallbacks() {
    // Fallback light-dismiss for browsers without <dialog closedby="any">
    if (!("closedBy" in HTMLDialogElement.prototype)) {
      const outside = (e, dialog) => {
        const r = dialog.getBoundingClientRect();
        return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
      };
      let pressedOutside = false;
      el.dialog.addEventListener("pointerdown", (e) => {
        pressedOutside = outside(e, el.dialog);
      });
      el.dialog.addEventListener("pointerup", (e) => {
        if (pressedOutside && outside(e, el.dialog)) {
          el.dialog.close();
        }
      });
    }

    el.dialog.addEventListener("close", () => {
      el.dialog.returnValue = "";
    });
  }

  function setupSortableTable() {
    el.table.addEventListener("command", (event) => {
      if (event.command === "--sort") {
        sortByButton(event.source);
      }
    });

    // Fallback when invoker commands (command/commandfor) are not natively supported.
    if (!("commandForElement" in HTMLButtonElement.prototype)) {
      for (const button of el.table.tHead.querySelectorAll('button[command="--sort"]')) {
        button.addEventListener("click", () => sortByButton(button));
      }
    }
  }

  function sortByButton(button) {
    const th = button.closest("th");
    if (!th) return;
    const nextDir = th.getAttribute("aria-sort") === "ascending" ? "descending" : "ascending";
    for (const header of el.table.tHead.rows[0].cells) {
      header.removeAttribute("aria-sort");
    }
    th.setAttribute("aria-sort", nextDir);
    state.sortCol = th.cellIndex;
    state.sortDir = nextDir;

    const rows = Array.from(el.tbody.rows);
    const type = th.dataset.type || "text";
    const factor = nextDir === "ascending" ? 1 : -1;

    rows.sort((a, b) => {
      const av = a.cells[th.cellIndex].dataset.value ?? a.cells[th.cellIndex].textContent.trim();
      const bv = b.cells[th.cellIndex].dataset.value ?? b.cells[th.cellIndex].textContent.trim();
      if (type === "number") {
        return factor * (Number(av) - Number(bv));
      }
      return factor * collator.compare(av, bv);
    });

    const moveRow = (row) => {
      if ("moveBefore" in Element.prototype) {
        el.tbody.moveBefore(row, null);
      } else {
        el.tbody.appendChild(row);
      }
    };
    for (const row of rows) {
      moveRow(row);
    }

    el.tableStatus.textContent = `Sorted by ${button.textContent.trim()}, ${nextDir}, ${rows.length} rows`;
  }

  function normalizeNotification(n) {
    return {
      messageId: n.messageId || "",
      subject: n.subject || "(No subject)",
      cleanSubject: n.cleanSubject || n.subject || "(No subject)",
      from: n.from || "",
      date: n.date || "",
      language: n.language || "",
      category: n.category || "UNKNOWN",
      categories: Array.isArray(n.categories) ? n.categories : [],
      categorySource: n.categorySource || "",
      subjectTags: Array.isArray(n.subjectTags) ? n.subjectTags : [],
      isReminder: Boolean(n.isReminder),
      isCorrection: Boolean(n.isCorrection),
      content: {
        summary: n.content?.summary || "",
        whatYouNeedToKnow: n.content?.whatYouNeedToKnow || "",
        whatYouNeedToDo: n.content?.whatYouNeedToDo || "",
        deadlines: Array.isArray(n.content?.deadlines) ? n.content.deadlines : [],
        body: n.content?.body || "",
        links: Array.isArray(n.content?.links) ? n.content.links : [],
      },
      projects: Array.isArray(n.projects) ? n.projects : [],
      projectGroups: Array.isArray(n.projectGroups) ? n.projectGroups : [],
      billingAccounts: Array.isArray(n.billingAccounts) ? n.billingAccounts : [],
    };
  }

  function isActionable(n) {
    if (n.category === "SECURITY" || n.category === "SUSPENSION" || n.category === "TECHNICAL_INCIDENTS") {
      return true;
    }
    return n.subjectTags.some((t) => {
      const l = t.toLowerCase();
      return l.includes("action required") || l.includes("act now") || t.includes("要対応") || t.includes("ご対応のお願い");
    });
  }

  function formatDateParts(iso) {
    if (!iso) return { dateStr: "-", timeStr: "", epoch: 0 };
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return { dateStr: iso, timeStr: "", epoch: 0 };
    const y = d.getFullYear();
    const m = String(d.getMonth() + 1).padStart(2, "0");
    const day = String(d.getDate()).padStart(2, "0");
    const hh = String(d.getHours()).padStart(2, "0");
    const mm = String(d.getMinutes()).padStart(2, "0");
    return {
      dateStr: `${y}-${m}-${day}`,
      timeStr: `${hh}:${mm}`,
      epoch: d.getTime(),
    };
  }

  function createBadge(category) {
    const span = document.createElement("span");
    span.className = `badge badge-${CATEGORY_LABELS[category] ? category : "UNKNOWN"}`;
    span.textContent = CATEGORY_LABELS[category] || category;
    return span;
  }

  function populateProjectSelect() {
    const counts = new Map();
    for (const n of state.all) {
      for (const p of n.projects) {
        counts.set(p, (counts.get(p) || 0) + 1);
      }
    }
    const projects = Array.from(counts.keys()).sort((a, b) => collator.compare(a, b));
    const prev = state.project;

    el.projectSelect.replaceChildren();
    const allOpt = document.createElement("option");
    allOpt.value = "";
    allOpt.textContent = `All projects (${projects.length})`;
    el.projectSelect.appendChild(allOpt);

    for (const p of projects) {
      const opt = document.createElement("option");
      opt.value = p;
      opt.textContent = `${p} (${counts.get(p)})`;
      el.projectSelect.appendChild(opt);
    }

    if (prev && counts.has(prev)) {
      el.projectSelect.value = prev;
    } else {
      state.project = "";
      el.projectSelect.value = "";
    }
  }

  function renderCategoryChips() {
    const counts = new Map();
    counts.set("ALL", state.all.length);
    for (const n of state.all) {
      counts.set(n.category, (counts.get(n.category) || 0) + 1);
    }

    el.categoryChips.replaceChildren();
    for (const cat of CATEGORY_ORDER) {
      const count = counts.get(cat) || 0;
      if (cat !== "ALL" && count === 0) continue;

      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "chip";
      btn.setAttribute("aria-pressed", String(state.category === cat));

      const label = document.createElement("span");
      label.textContent = CATEGORY_LABELS[cat] || cat;
      const cnt = document.createElement("span");
      cnt.className = "chip-count";
      cnt.textContent = String(count);

      btn.append(label, cnt);
      btn.addEventListener("click", () => {
        state.category = cat;
        applyFiltersAndRender();
      });
      el.categoryChips.appendChild(btn);
    }
  }

  function matchesFilters(n) {
    if (state.category !== "ALL") {
      const inCats = n.category === state.category || n.categories.includes(state.category);
      if (!inCats) return false;
    }
    if (state.project && !n.projects.includes(state.project)) {
      return false;
    }
    if (state.language && n.language !== state.language) {
      return false;
    }
    if (state.query) {
      const q = state.query.toLowerCase();
      const hay = [
        n.subject,
        n.cleanSubject,
        n.from,
        n.category,
        n.content.summary,
        n.content.whatYouNeedToKnow,
        n.content.whatYouNeedToDo,
        n.content.body,
        ...n.projects,
        ...n.billingAccounts,
        ...n.content.deadlines,
      ]
        .join("\n")
        .toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  }

  function renderStats() {
    const visible = state.filtered;
    el.statTotal.textContent = String(visible.length);
    el.statFilteredHint.textContent =
      visible.length === state.all.length
        ? `All ${state.all.length} items`
        : `Filtered from ${state.all.length} items`;

    const uniqueProj = new Set();
    const uniqueBill = new Set();
    let actionable = 0;
    for (const n of visible) {
      for (const p of n.projects) uniqueProj.add(p);
      for (const b of n.billingAccounts) uniqueBill.add(b);
      if (isActionable(n)) actionable++;
    }
    el.statProjects.textContent = String(uniqueProj.size);
    el.statBilling.textContent = String(uniqueBill.size);
    el.statActionable.textContent = String(actionable);

    const hasActiveFilter =
      state.category !== "ALL" || state.project !== "" || state.language !== "" || state.query !== "";
    el.clearFiltersBtn.hidden = !hasActiveFilter;
  }

  function sortFilteredList(list) {
    const factor = state.sortDir === "ascending" ? 1 : -1;
    return list.slice().sort((a, b) => {
      switch (state.sortCol) {
        case 0:
          return factor * (formatDateParts(a.date).epoch - formatDateParts(b.date).epoch);
        case 1:
          return factor * collator.compare(a.category, b.category);
        case 2:
          return factor * collator.compare(a.cleanSubject, b.cleanSubject);
        case 3:
          return factor * (a.projects.length - b.projects.length);
        default:
          return 0;
      }
    });
  }

  function buildRow(n) {
    const tr = document.createElement("tr");
    tr.addEventListener("click", (e) => {
      if (e.target.closest("button, a")) return;
      openDetail(n);
    });

    // 1. Date
    const { dateStr, timeStr, epoch } = formatDateParts(n.date);
    const tdDate = document.createElement("td");
    tdDate.className = "col-date";
    tdDate.dataset.value = String(epoch);
    const timeEl = document.createElement("time");
    if (n.date) timeEl.dateTime = n.date;
    const dateMain = document.createElement("span");
    dateMain.className = "date-main";
    dateMain.textContent = dateStr;
    const dateSub = document.createElement("span");
    dateSub.className = "date-time";
    dateSub.textContent = timeStr;
    timeEl.append(dateMain, dateSub);
    tdDate.appendChild(timeEl);

    // 2. Category
    const tdCat = document.createElement("td");
    tdCat.className = "col-category";
    tdCat.dataset.value = n.category;
    const catStack = document.createElement("div");
    catStack.className = "badge-stack";
    catStack.appendChild(createBadge(n.category));
    for (const extra of n.categories) {
      if (extra !== n.category) {
        catStack.appendChild(createBadge(extra));
      }
    }
    tdCat.appendChild(catStack);

    // 3. Subject & Content preview
    const tdSubj = document.createElement("td");
    tdSubj.className = "col-subject";
    tdSubj.dataset.value = n.cleanSubject;

    const title = document.createElement("p");
    title.className = "subject-title";
    title.textContent = n.cleanSubject;
    tdSubj.appendChild(title);

    const tagRow = document.createElement("div");
    tagRow.className = "badge-stack";
    if (n.language) {
      const langTag = document.createElement("span");
      langTag.className = "tag";
      langTag.textContent = n.language.toUpperCase();
      tagRow.appendChild(langTag);
    }
    for (const t of n.subjectTags) {
      const tag = document.createElement("span");
      tag.className = "tag";
      tag.textContent = t;
      tagRow.appendChild(tag);
    }
    if (n.content.deadlines.length > 0) {
      const dl = document.createElement("span");
      dl.className = "tag tag-deadline";
      dl.textContent = `Due: ${n.content.deadlines[0]}`;
      tagRow.appendChild(dl);
    }
    if (tagRow.childElementCount > 0) {
      tdSubj.appendChild(tagRow);
    }

    if (n.content.summary) {
      const summ = document.createElement("p");
      summ.className = "subject-summary";
      summ.textContent = n.content.summary;
      tdSubj.appendChild(summ);
    }

    // 4. Projects / Billing Accounts
    const tdProj = document.createElement("td");
    tdProj.className = "col-projects";
    tdProj.dataset.value = String(n.projects.length);

    if (n.projects.length > 0) {
      const list = document.createElement("div");
      list.className = "proj-list";
      const preview = n.projects.slice(0, 3);
      for (const p of preview) {
        const chip = document.createElement("button");
        chip.type = "button";
        chip.className = "proj-chip";
        chip.textContent = p;
        chip.title = `Filter by project ${p}`;
        chip.addEventListener("click", (e) => {
          e.stopPropagation();
          state.project = p;
          el.projectSelect.value = p;
          applyFiltersAndRender();
        });
        list.appendChild(chip);
      }
      if (n.projects.length > preview.length) {
        const more = document.createElement("span");
        more.className = "proj-more";
        more.textContent = `+${n.projects.length - preview.length} more`;
        list.appendChild(more);
      }
      tdProj.appendChild(list);
    } else if (n.billingAccounts.length > 0) {
      const list = document.createElement("div");
      list.className = "proj-list";
      for (const b of n.billingAccounts) {
        const tag = document.createElement("span");
        tag.className = "tag";
        tag.textContent = `Billing: ${b}`;
        list.appendChild(tag);
      }
      tdProj.appendChild(list);
    } else {
      const none = document.createElement("span");
      none.className = "muted-none";
      none.textContent = "Org / Global";
      tdProj.appendChild(none);
    }

    // 5. Action button
    const tdAct = document.createElement("td");
    tdAct.className = "col-action";
    const viewBtn = document.createElement("button");
    viewBtn.type = "button";
    viewBtn.className = "btn btn-sm";
    viewBtn.textContent = "Detail";
    viewBtn.addEventListener("click", (e) => {
      e.stopPropagation();
      openDetail(n);
    });
    tdAct.appendChild(viewBtn);

    tr.append(tdDate, tdCat, tdSubj, tdProj, tdAct);
    return tr;
  }

  function applyFiltersAndRender() {
    state.filtered = sortFilteredList(state.all.filter(matchesFilters));
    renderCategoryChips();
    renderStats();

    const frag = document.createDocumentFragment();
    for (const n of state.filtered) {
      frag.appendChild(buildRow(n));
    }
    el.tbody.replaceChildren(frag);

    const isEmpty = state.filtered.length === 0;
    el.emptyState.hidden = !isEmpty;
    if (isEmpty && state.all.length === 0) {
      el.emptyTitle.textContent = "No notifications loaded";
      el.emptyDesc.textContent = 'Click "Load JSON / NDJSON" or drag and drop a parsed JSON / NDJSON file here.';
    } else if (isEmpty) {
      el.emptyTitle.textContent = "No matching notifications";
      el.emptyDesc.textContent = "Try clearing filters or changing your search keyword.";
    }

    el.tableStatus.textContent = `Showing ${state.filtered.length} of ${state.all.length} notifications`;
  }

  function createDetailSection(title, bodyNode, extraActionNode) {
    const sec = document.createElement("section");
    sec.className = "detail-section";

    const head = document.createElement("div");
    head.className = "detail-section-head";

    const h = document.createElement("h2");
    h.className = "detail-section-title";
    h.textContent = title;
    head.appendChild(h);

    if (extraActionNode) {
      head.appendChild(extraActionNode);
    }
    sec.append(head, bodyNode);
    return sec;
  }

  function createCopyButton(textToCopy, label) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "btn btn-sm";
    btn.textContent = label;
    btn.addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(textToCopy);
        btn.textContent = "Copied!";
        setTimeout(() => {
          btn.textContent = label;
        }, 1500);
      } catch (_) {
        btn.textContent = "Copy failed";
      }
    });
    return btn;
  }

  function isSafeHTTPURL(raw) {
    try {
      const u = new URL(raw);
      return u.protocol === "https:" || u.protocol === "http:";
    } catch (_) {
      return false;
    }
  }

  function openDetail(n) {
    el.detailBadges.replaceChildren();
    el.detailBadges.appendChild(createBadge(n.category));
    for (const extra of n.categories) {
      if (extra !== n.category) {
        el.detailBadges.appendChild(createBadge(extra));
      }
    }
    if (n.categorySource) {
      const srcTag = document.createElement("span");
      srcTag.className = "tag";
      srcTag.textContent = `source: ${n.categorySource}`;
      el.detailBadges.appendChild(srcTag);
    }
    for (const t of n.subjectTags) {
      const tag = document.createElement("span");
      tag.className = "tag";
      tag.textContent = t;
      el.detailBadges.appendChild(tag);
    }

    el.detailTitle.textContent = n.subject;
    const { dateStr, timeStr } = formatDateParts(n.date);
    const metaParts = [];
    if (dateStr !== "-") metaParts.push(`${dateStr} ${timeStr}`.trim());
    if (n.from) metaParts.push(n.from);
    if (n.language) metaParts.push(`lang: ${n.language}`);
    if (n.messageId) metaParts.push(`ID: ${n.messageId}`);
    el.detailMeta.textContent = metaParts.join("  •  ");

    const bodyFrag = document.createDocumentFragment();

    // Deadlines
    if (n.content.deadlines.length > 0) {
      const wrap = document.createElement("div");
      wrap.className = "badge-stack";
      for (const d of n.content.deadlines) {
        const tag = document.createElement("span");
        tag.className = "tag tag-deadline";
        tag.textContent = d;
        wrap.appendChild(tag);
      }
      bodyFrag.appendChild(createDetailSection("Key Dates / Deadlines", wrap));
    }

    // Projects (grouped or flat)
    if (n.projects.length > 0) {
      const container = document.createElement("div");
      const makeProjectChips = (projList) => {
        const list = document.createElement("div");
        list.className = "proj-list";
        for (const p of projList) {
          const chip = document.createElement("button");
          chip.type = "button";
          chip.className = "proj-chip";
          chip.textContent = p;
          chip.title = `Filter table by ${p}`;
          chip.addEventListener("click", () => {
            state.project = p;
            el.projectSelect.value = p;
            el.dialog.close();
            applyFiltersAndRender();
          });
          list.appendChild(chip);
        }
        return list;
      };

      if (n.projectGroups.length > 0) {
        for (const g of n.projectGroups) {
          const block = document.createElement("div");
          block.className = "group-block";
          const gt = document.createElement("p");
          gt.className = "group-title";
          gt.textContent = `${g.name} (${g.projects.length})`;
          block.append(gt, makeProjectChips(g.projects));
          container.appendChild(block);
        }
      } else {
        container.appendChild(makeProjectChips(n.projects));
      }

      const copyBtn = createCopyButton(n.projects.join("\n"), `Copy ${n.projects.length} IDs`);
      bodyFrag.appendChild(createDetailSection(`Affected Projects (${n.projects.length})`, container, copyBtn));
    }

    // Billing Accounts
    if (n.billingAccounts.length > 0) {
      const list = document.createElement("div");
      list.className = "proj-list";
      for (const b of n.billingAccounts) {
        const tag = document.createElement("span");
        tag.className = "tag";
        tag.textContent = b;
        list.appendChild(tag);
      }
      const copyBtn = createCopyButton(n.billingAccounts.join("\n"), "Copy IDs");
      bodyFrag.appendChild(createDetailSection(`Billing Accounts (${n.billingAccounts.length})`, list, copyBtn));
    }

    // Structured content sections
    if (n.content.summary) {
      const p = document.createElement("p");
      p.className = "detail-text";
      p.textContent = n.content.summary;
      bodyFrag.appendChild(createDetailSection("Summary", p));
    }

    if (n.content.whatYouNeedToKnow) {
      const p = document.createElement("p");
      p.className = "detail-text";
      p.textContent = n.content.whatYouNeedToKnow;
      bodyFrag.appendChild(createDetailSection("What You Need to Know", p));
    }

    if (n.content.whatYouNeedToDo) {
      const p = document.createElement("p");
      p.className = "detail-text";
      p.textContent = n.content.whatYouNeedToDo;
      bodyFrag.appendChild(createDetailSection("What You Need to Do", p));
    }

    // Links
    const safeLinks = n.content.links.filter(isSafeHTTPURL);
    if (safeLinks.length > 0) {
      const ul = document.createElement("ul");
      ul.className = "link-list";
      for (const href of safeLinks) {
        const li = document.createElement("li");
        const a = document.createElement("a");
        a.href = href;
        a.target = "_blank";
        a.rel = "noopener noreferrer";
        a.textContent = href;
        li.appendChild(a);
        ul.appendChild(li);
      }
      bodyFrag.appendChild(createDetailSection(`Links (${safeLinks.length})`, ul));
    }

    // Full cleaned body inside collapsible <details>
    if (n.content.body) {
      const details = document.createElement("details");
      details.className = "body-details";
      const summ = document.createElement("summary");
      summ.textContent = "Full cleaned body";
      const p = document.createElement("p");
      p.className = "detail-text";
      p.textContent = n.content.body;
      details.append(summ, p);
      bodyFrag.appendChild(details);
    }

    el.detailBody.replaceChildren(bodyFrag);
    el.dialog.showModal();
  }

  function loadData(items, sourceLabel, canRefresh) {
    state.all = (items || []).map(normalizeNotification);
    state.source = sourceLabel || "";
    state.canRefresh = Boolean(canRefresh);

    el.sourceLabel.textContent = state.source
      ? `${state.source} (${state.all.length} items)`
      : `${state.all.length} notifications loaded`;
    el.refreshBtn.hidden = !state.canRefresh;

    populateProjectSelect();
    applyFiltersAndRender();
  }

  async function fetchFromServer() {
    try {
      const res = await fetch("/api/notifications", { cache: "no-store" });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const payload = await res.json();
      loadData(payload.notifications, payload.source, payload.canRefresh);
    } catch (err) {
      el.sourceLabel.textContent = `Failed to load notifications: ${err.message}`;
      loadData([], "", false);
    }
  }

  function parseUploadedText(text) {
    const trimmed = text.trim();
    if (!trimmed) return [];
    if (trimmed.startsWith("[")) {
      return JSON.parse(trimmed);
    }
    const out = [];
    for (const line of trimmed.split(/\r?\n/)) {
      const s = line.trim();
      if (!s) continue;
      out.push(JSON.parse(s));
    }
    return out;
  }

  async function handleLocalFile(file) {
    if (!file) return;
    try {
      const text = await file.text();
      const parsed = parseUploadedText(text);
      if (!Array.isArray(parsed)) {
        throw new Error("Expected a JSON array or NDJSON file");
      }
      state.category = "ALL";
      state.project = "";
      state.language = "";
      state.query = "";
      el.searchInput.value = "";
      el.langSelect.value = "";
      loadData(parsed, `Local file: ${file.name}`, state.canRefresh);
    } catch (err) {
      el.sourceLabel.textContent = `Could not parse ${file.name}: ${err.message}`;
    }
  }

  function exportFilteredNDJSON() {
    const lines = state.filtered.map((item) => JSON.stringify(item)).join("\n") + (state.filtered.length ? "\n" : "");
    const blob = new Blob([lines], { type: "application/x-ndjson;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "notifications.ndjson";
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  }

  function setupEvents() {
    el.searchInput.addEventListener("input", () => {
      state.query = el.searchInput.value.trim();
      applyFiltersAndRender();
    });

    el.projectSelect.addEventListener("change", () => {
      state.project = el.projectSelect.value;
      applyFiltersAndRender();
    });

    el.langSelect.addEventListener("change", () => {
      state.language = el.langSelect.value;
      applyFiltersAndRender();
    });

    el.clearFiltersBtn.addEventListener("click", () => {
      state.category = "ALL";
      state.project = "";
      state.language = "";
      state.query = "";
      el.searchInput.value = "";
      el.projectSelect.value = "";
      el.langSelect.value = "";
      applyFiltersAndRender();
    });

    el.exportBtn.addEventListener("click", exportFilteredNDJSON);

    el.fileInput.addEventListener("change", () => {
      const file = el.fileInput.files?.[0];
      handleLocalFile(file);
      el.fileInput.value = "";
    });

    el.refreshBtn.addEventListener("click", async () => {
      el.refreshBtn.disabled = true;
      el.refreshBtn.textContent = "Refreshing…";
      try {
        const res = await fetch("/api/refresh", { method: "POST" });
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        const payload = await res.json();
        loadData(payload.notifications, payload.source, payload.canRefresh);
      } catch (err) {
        el.sourceLabel.textContent = `Refresh failed: ${err.message}`;
      } finally {
        el.refreshBtn.disabled = false;
        el.refreshBtn.textContent = "Refresh";
      }
    });

    // Drag & drop local JSON / NDJSON file onto the table area
    el.dropZone.addEventListener("dragover", (e) => {
      e.preventDefault();
      el.dropZone.classList.add("is-dragover");
    });
    el.dropZone.addEventListener("dragleave", () => {
      el.dropZone.classList.remove("is-dragover");
    });
    el.dropZone.addEventListener("drop", (e) => {
      e.preventDefault();
      el.dropZone.classList.remove("is-dragover");
      const file = e.dataTransfer?.files?.[0];
      handleLocalFile(file);
    });
  }

  setupThemeToggle();
  setupDialogFallbacks();
  setupSortableTable();
  setupEvents();
  fetchFromServer();
})();
