// Local dashboard for gh actions-cost. It reads only this server's API, keeps
// the month's report in memory and renders every value as text. Switching
// tabs, metrics, chart modes, sorting and selections never reads GitHub
// again; only a month change or Refresh does.

import { h, fill, t, setCatalog, clock, addMonths } from "./lib.js";
import { renderOverview } from "./overview.js";
import { renderDaily } from "./daily.js";
import { renderRepositories } from "./repos.js";
import { renderCosts } from "./costs.js";

const TABS = [
  { id: "overview", label: "tab.overview", render: renderOverview },
  { id: "daily", label: "tab.daily", render: renderDaily },
  { id: "repositories", label: "tab.repositories", render: renderRepositories },
  { id: "costs", label: "tab.costs", render: renderCosts },
];

// Each language is named in itself.
const LANG_NAMES = { en: "English", ja: "日本語" };

const state = {
  boot: null,
  lang: "en",
  catalogs: {},
  month: "",
  report: null,
  loading: false,
  refreshing: false,
  error: null, // {code, message} of the latest failed read
  langError: null, // {lang, code, message} of a failed language switch
  tab: "overview",
  metric: "minutes", // or "net"
  mode: "daily", // or "cumulative"
  selectedDay: null,
  selectedRepo: null, // {name} of the selected repository; name is null for unattributed usage
  repoSort: { key: "metric", desc: true },
};

const $ = (id) => document.getElementById(id);

// Live regions announce every change, so text is set only when it differs.
function setText(el, text) {
  if (el.textContent !== text) {
    el.textContent = text;
  }
}
let seq = 0;
let inflight = null;

class APIError extends Error {
  constructor(code, message) {
    super(message);
    this.code = code;
  }
}

async function api(path, init) {
  let res;
  try {
    res = await fetch(path, { credentials: "same-origin", cache: "no-store", ...init });
  } catch (err) {
    if (err.name === "AbortError") {
      throw err;
    }
    throw new APIError("network", err.message);
  }
  let body = null;
  try {
    body = await res.json();
  } catch {
    // Reported below.
  }
  if (!res.ok || body == null) {
    const e = body && body.error;
    throw new APIError(e ? e.code : "read_failed", e ? e.message : res.statusText);
  }
  return body;
}

async function loadCatalog(lang) {
  if (!state.catalogs[lang]) {
    state.catalogs[lang] = await api("/api/i18n/" + encodeURIComponent(lang));
  }
  return state.catalogs[lang];
}

/** Reads a month. refresh asks the server to read GitHub again. */
async function load(month, refresh) {
  const id = ++seq;
  if (inflight) {
    inflight.abort();
  }
  inflight = new AbortController();
  if (month !== state.month) {
    // Never show another month's values under this month's title.
    state.report = null;
    state.selectedDay = null;
    state.selectedRepo = null;
  }
  state.month = month;
  state.error = null;
  state.loading = !state.report;
  state.refreshing = !!state.report;
  render();
  const path = "/api/" + (refresh ? "refresh" : "report") + "?month=" + encodeURIComponent(month);
  const init = { signal: inflight.signal };
  if (refresh) {
    init.method = "POST";
    init.headers = { "X-Requested-With": "gh-actions-cost" };
  }
  try {
    const report = await api(path, init);
    if (id !== seq) {
      return;
    }
    state.report = report;
    if (state.selectedDay != null && !report.display.days[state.selectedDay]) {
      state.selectedDay = null;
    }
    // Keep the selected repository by name, since a refresh can reorder
    // or drop rows.
    if (state.selectedRepo && !report.report.result.repositories.some((r) => r.name === state.selectedRepo.name)) {
      state.selectedRepo = null;
    }
  } catch (err) {
    if (err.name === "AbortError" || id !== seq) {
      return;
    }
    state.error = { code: err.code || "read_failed", message: err.message };
  }
  state.loading = false;
  state.refreshing = false;
  render();
}

/** Updates the view state and re-renders without reading GitHub. */
function set(patch) {
  Object.assign(state, patch);
  render();
}

/** Switches the page's language. A failure never touches the report. */
async function setLang(lang) {
  try {
    setCatalog(lang, await loadCatalog(lang));
    state.lang = lang;
    state.langError = null;
  } catch (err) {
    state.langError = { lang, code: err.code || "read_failed", message: err.message };
  }
  render();
}

// --- Rendering ---

function render() {
  document.documentElement.lang = state.lang;
  document.title = t("web.title") + " · gh actions-cost";
  renderHeader();
  renderStatus();
  renderTabs();
  renderPanel();
}

function renderHeader() {
  const boot = state.boot;
  setText($("title"), t("web.title"));
  setText($("month"), t("header.month", { month: state.month }));
  for (const [id, key] of [["prev", "web.month.previous"], ["next", "web.month.next"]]) {
    $(id).setAttribute("aria-label", t(key));
    $(id).title = t(key);
  }
  // Later months have not started (UTC).
  $("next").disabled = state.month >= boot.currentMonth;
  setText($("refresh"), t("web.refresh"));
  $("refresh").disabled = state.loading || state.refreshing;
  setText($("lang-label"), t("web.language"));

  let read = "";
  if (state.loading || state.refreshing) {
    read = t("status.loading");
  } else if (state.report && state.report.fetchedAt) {
    read = t("status.read_at", { time: clock(state.report.fetchedAt) });
  }
  setText($("read"), read);
  const sel = $("lang");
  if (sel.options.length === 0) {
    for (const l of boot.langs) {
      sel.append(h("option", { value: l, text: LANG_NAMES[l] || l }));
    }
  }
  sel.value = state.lang;
}

const WARNINGS = {
  partial_report: "warn.partial",
  unknown_value: "warn.unknown_value",
  invalid_date: "warn.invalid_date",
  out_of_period: "warn.out_of_period",
};

/** Lists loading, failures, stale data and warnings in words. */
function renderStatus() {
  const items = [];
  const r = state.report;
  if (state.loading) {
    items.push(note("info", t("state.loading", { month: state.month })));
  }
  if (state.error) {
    const msg = r
      ? t("web.refresh_failed", { error: errorHint(state.error) })
      : t("web.read_failed", { month: state.month, error: errorHint(state.error) });
    const retry = h("button", { type: "button", class: "btn", text: t("web.retry"), on: { click: () => load(state.month, !!r) } });
    items.push(note("error", msg, retry));
  }
  if (state.langError) {
    const e = state.langError;
    const retry = h("button", { type: "button", class: "btn", text: t("web.retry"), on: { click: () => setLang(e.lang) } });
    items.push(note("error", t("web.lang_failed", { language: LANG_NAMES[e.lang] || e.lang, error: errorHint(e) }), retry));
  }
  if (r) {
    if (r.stale) {
      items.push(
        note(
          "warn",
          t("warn.stale", {
            time: r.fetchedAt ? clock(r.fetchedAt) : t("value.unknown"),
            error: r.staleError ? r.staleError.message : t("value.unknown"),
          }),
        ),
      );
    }
    for (const w of r.report.meta.warnings) {
      if (WARNINGS[w.code]) {
        items.push(note("warn", t(WARNINGS[w.code], { rows: w.rows })));
      }
    }
    if (r.month === state.boot.currentMonth) {
      items.push(note("info", t("status.provisional")));
    }
  }
  // Rebuild the list only when its text changes, so screen readers do not
  // announce the same warnings after every click.
  const box = $("status");
  const key = items.map((li) => li.textContent).join("\n");
  if (box.dataset.text !== key) {
    box.dataset.text = key;
    fill(box, ...items);
  }
}

function errorHint(e) {
  const key = "web.error." + e.code;
  let hint = t(key);
  if (hint === key) {
    hint = t("web.error.read_failed");
  }
  return e.message ? hint + " (" + e.message + ")" : hint;
}

/** A status line. kind is "info", "warn" or "error"; its label says so in words. */
function note(kind, text, action) {
  return h(
    "li",
    { class: "note note-" + kind },
    h("span", { class: "note-label", text: t("web.status." + kind) }),
    h("span", { class: "note-text", text }),
    action || null,
  );
}

function renderTabs() {
  const list = $("tabs");
  list.setAttribute("aria-label", t("web.tabs"));
  if (list.childElementCount === 0) {
    for (const tab of TABS) {
      list.append(
        h("button", {
          type: "button",
          id: "tab-" + tab.id,
          class: "tab",
          attrs: { role: "tab", "aria-controls": "panel" },
          on: { click: () => set({ tab: tab.id }), keydown: tabKeys },
        }),
      );
    }
  }
  for (const tab of TABS) {
    const b = $("tab-" + tab.id);
    const on = tab.id === state.tab;
    b.textContent = t(tab.label);
    b.setAttribute("aria-selected", String(on));
    b.tabIndex = on ? 0 : -1;
  }
  $("panel").setAttribute("aria-labelledby", "tab-" + state.tab);
}

function tabKeys(e) {
  const i = TABS.findIndex((tab) => tab.id === state.tab);
  let j;
  switch (e.key) {
    case "ArrowRight":
      j = (i + 1) % TABS.length;
      break;
    case "ArrowLeft":
      j = (i + TABS.length - 1) % TABS.length;
      break;
    case "Home":
      j = 0;
      break;
    case "End":
      j = TABS.length - 1;
      break;
    default:
      return;
  }
  e.preventDefault();
  set({ tab: TABS[j].id });
  $("tab-" + TABS[j].id).focus();
}

function renderPanel() {
  const panel = $("panel");
  panel.setAttribute("aria-busy", String(state.loading));
  if (!state.report) {
    fill(panel);
    return;
  }
  // Keep focus on the same control across re-renders when it still exists.
  const active = document.activeElement;
  const focusKey = active && panel.contains(active) ? active.dataset.focus : null;
  const scroll = window.scrollY;
  const tab = TABS.find((x) => x.id === state.tab) || TABS[0];
  fill(panel, tab.render({ state, report: state.report, set, billingUrl: state.boot.billingUrl }));
  if (focusKey) {
    const again = panel.querySelector('[data-focus="' + CSS.escape(focusKey) + '"]');
    if (again) {
      again.focus({ preventScroll: true });
    }
  }
  window.scrollTo(0, scroll);
}

// --- Start ---

async function start() {
  try {
    const boot = await api("/api/bootstrap");
    state.boot = boot;
    state.lang = boot.lang;
    setCatalog(boot.lang, await loadCatalog(boot.lang));
  } catch (err) {
    fill($("status"), h("li", { class: "note note-error", text: err.message }));
    return;
  }
  $("app").hidden = false;
  $("prev").addEventListener("click", () => load(addMonths(state.month, -1), false));
  $("next").addEventListener("click", () => {
    if (state.month < state.boot.currentMonth) {
      load(addMonths(state.month, 1), false);
    }
  });
  $("refresh").addEventListener("click", () => load(state.month, true));
  $("lang").addEventListener("change", (e) => setLang(e.target.value));
  await load(state.boot.month, false);
}

start();
