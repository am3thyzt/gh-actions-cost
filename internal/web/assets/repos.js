// Repositories: a sortable table of the month's repositories and the daily
// trend of a selected one.

import { h, t, shortDate, shown } from "./lib.js";
import { compareNames, dayNote, metricName, panel, repoName, table, td, understated } from "./ui.js";
import { chartControls, chartTitle, legend, seriesChart } from "./series.js";

// Sortable columns. "share" sorts like the active metric.
const COLUMNS = [
  { key: "name", label: "column.repository" },
  { key: "minutes", label: "column.minutes", num: true },
  { key: "net", label: "column.net", num: true },
  { key: "share", label: "column.share", num: true },
];

function sortValue(row, key, state) {
  if (key === "share") {
    key = state.metric;
  }
  const v = key === "net" ? row.totals.netAmount : row.totals.runnerMinutes;
  return v == null ? null : Number(v);
}

/** Sorts rows by the chosen column. Unattributed usage always stays last. */
function sortRows(rows, sort, state) {
  const dir = sort.desc ? -1 : 1;
  return rows.slice().sort((a, b) => {
    if ((a.name == null) !== (b.name == null)) {
      return a.name == null ? 1 : -1;
    }
    if (sort.key !== "name") {
      const va = sortValue(a, sort.key, state);
      const vb = sortValue(b, sort.key, state);
      if ((va == null) !== (vb == null)) {
        return va == null ? 1 : -1; // unknown values last in both directions
      }
      if (va != null && va !== vb) {
        return (va - vb) * dir;
      }
      return compareNames(a.name, b.name);
    }
    return compareNames(a.name, b.name) * dir;
  });
}

export function renderRepositories(ctx) {
  const { state, report, set } = ctx;
  const disp = report.display.repositories;
  const rows = report.report.result.repositories.map((r, i) => ({ index: i, name: r.name, totals: r, display: disp[i] }));
  const sort = state.repoSort.key === "metric" ? { key: state.metric, desc: true } : state.repoSort;
  const sorted = sortRows(rows, sort, state);
  const share = (r) => (state.metric === "net" ? r.display.share.netCost : r.display.share.runnerMinutes);
  const showShare = rows.some((r) => share(r) != null);

  const head = COLUMNS.filter((c) => c.key !== "share" || showShare).map((c) => {
    const active = sort.key === c.key || (c.key === "share" && sort.key === state.metric && state.repoSort.key === "share");
    const label = c.key === "share" ? t(c.label) + " · " + metricName(state) : t(c.label);
    return h(
      "th",
      { attrs: { scope: "col", "aria-sort": active ? (sort.desc ? "descending" : "ascending") : null }, class: c.num ? "num" : "" },
      h(
        "button",
        {
          type: "button",
          class: "sort-btn",
          attrs: { "data-focus": "sort-" + c.key },
          on: {
            click: () => {
              const desc = active ? !sort.desc : c.key !== "name";
              set({ repoSort: { key: c.key, desc } });
            },
          },
        },
        label,
        h("span", { class: "sort-mark", attrs: { "aria-hidden": "true" }, text: active ? (sort.desc ? " ▼" : " ▲") : "" }),
      ),
    );
  });

  const body = sorted.map((r) => {
    // The selection is kept by name, so a reorder never switches repositories.
    const selected = state.selectedRepo != null && state.selectedRepo.name === r.name;
    return h(
      "tr",
      { class: (selected ? "selected " : "") + (r.name == null ? "unattributed-row" : "") },
      h(
        "th",
        { attrs: { scope: "row" }, class: "name" },
        h(
          "button",
          {
            type: "button",
            class: "link-btn name-btn",
            attrs: { "aria-pressed": String(selected), "data-focus": "repo-" + (r.name == null ? "" : r.name) },
            on: { click: () => set({ selectedRepo: selected ? null : { name: r.name } }) },
          },
          repoName(r.name),
        ),
        understated(r.totals),
      ),
      td(shown(r.display.runnerMinutes), true),
      td(shown(r.display.netCost), true),
      showShare ? td(share(r) == null ? "" : share(r), true) : null,
    );
  });

  const title = t("repos.title", { count: String(rows.length) });
  const list =
    rows.length === 0
      ? panel(title, h("p", { class: "muted", text: t("repos.none") }))
      : panel(title, h("p", { class: "muted", text: t("web.repo.hint") }), table(title, head, body, "repos"));
  const open = state.selectedRepo && rows.find((r) => r.name === state.selectedRepo.name);
  return h("div", { class: "view" }, list, open ? trend(ctx, open) : null);
}

/** The selected repository's daily trend, as a chart and a table. */
function trend(ctx, row) {
  const { state, report, set } = ctx;
  const days = report.report.result.daily;
  // The repository's own rows decide whether a day had usage.
  const own = days.map((day, i) => {
    const entry = report.dayRepositories[i].repositories.find((r) => r.name === row.name);
    return { ...day, rows: entry ? entry.rows : 0, incomplete: entry ? entry.incomplete : false };
  });
  const series = row.display.days;
  const cumulative = state.mode === "cumulative";
  const suffix = cumulative ? t("column.cumulative_suffix") : "";
  const name = row.name == null ? t("repo.unattributed") : row.name;
  const rows = own.map((day, i) => {
    const p = series[i] && (cumulative ? series[i].cumulative : series[i].daily);
    return h(
      "tr",
      { class: series[i] ? "" : "future" },
      h("th", { attrs: { scope: "row" }, text: shortDate(day.date) }),
      td(p ? shown(p.minutesText) : "", true),
      td(p ? shown(p.netText) : "", true),
      td(dayNote(day)),
    );
  });
  const title = t("detail.repo_title", { name });
  return panel(
    title,
    h("div", { class: "controls" }, chartControls(ctx), h("button", { type: "button", class: "btn", text: t("web.repo.close"), attrs: { "data-focus": "close-repo" }, on: { click: () => set({ selectedRepo: null }) } })),
    seriesChart(ctx, "repo", series, 240, state.selectedDay, (i) => set({ selectedDay: i }), own, chartTitle(state) + " · " + name),
    legend(),
    h(
      "details",
      { class: "values", open: true },
      h("summary", { text: t("web.table.show") }),
      table(title, [h("th", { attrs: { scope: "col" }, text: t("column.date") }), h("th", { attrs: { scope: "col" }, class: "num", text: t("column.minutes") + suffix }), h("th", { attrs: { scope: "col" }, class: "num", text: t("column.net") + suffix }), h("th", { attrs: { scope: "col" }, text: t("column.note") })], rows, "compact"),
    ),
  );
}
