// Building blocks shared by the views. Values come formatted from the
// server; numbers from the API are used only to draw, sort and size bars.

import { h, t, shown, shortDate } from "./lib.js";

/** Names the active metric. */
export function metricName(state) {
  return t(state.metric === "net" ? "metric.net" : "metric.minutes");
}

/** The numeric value of export totals in the active metric, or null. */
export function metricNumber(totals, state) {
  const v = state.metric === "net" ? totals.netAmount : totals.runnerMinutes;
  return v == null ? null : Number(v);
}

/** Explains a day's state in words, never only by color. */
export function dayNote(day) {
  if (day.status === "future" && day.rows === 0) {
    return t("day.future");
  }
  const notes = [];
  if (day.status === "provisional") {
    notes.push(t("day.provisional"));
  }
  if (day.rows === 0) {
    notes.push(t("day.empty"));
  }
  if (day.incomplete) {
    notes.push(t("day.incomplete"));
  }
  return notes.join(" · ");
}

/** A repository name as text, with a label for usage without a repository. */
export function repoName(name) {
  if (name == null) {
    return h("span", { class: "unattributed", text: t("repo.unattributed") });
  }
  return h("span", { class: "repo-name", text: name });
}

/** Flags totals that may be understated, in words. */
export function understated(totals) {
  return totals && totals.incomplete ? h("span", { class: "flag", text: "! " + t("day.incomplete") }) : null;
}

export function compareNames(a, b) {
  if (a == null || b == null) {
    return a == null ? (b == null ? 0 : 1) : -1;
  }
  return a < b ? -1 : a > b ? 1 : 0;
}

/**
 * Orders rows by a numeric value, largest first, with unknown values after
 * known ones, unattributed usage last and names as the tie-break.
 */
export function rankRows(rows, value) {
  return rows.slice().sort((a, b) => {
    if ((a.name == null) !== (b.name == null)) {
      return a.name == null ? 1 : -1;
    }
    const va = value(a);
    const vb = value(b);
    if ((va == null) !== (vb == null)) {
      return va == null ? 1 : -1;
    }
    if (va != null && va !== vb) {
      return vb - va;
    }
    return compareNames(a.name, b.name);
  });
}

/** A panel with a heading. */
export function panel(title, ...children) {
  return h("section", { class: "panel" }, h("h2", { class: "panel-title", text: title }), ...children);
}

/** A table that scrolls sideways on narrow screens. */
export function table(caption, head, rows, cls) {
  return h(
    "div",
    { class: "table-wrap" },
    h(
      "table",
      { class: cls || "" },
      caption ? h("caption", { class: "visually-hidden", text: caption }) : null,
      h("thead", null, h("tr", null, head)),
      h("tbody", null, rows),
    ),
  );
}

export function th(text, num) {
  return h("th", { attrs: { scope: "col" }, class: num ? "num" : "", text });
}

export function td(content, num) {
  return h("td", { class: num ? "num" : "" }, content);
}

/** A summary card. */
export function card(label, value, extra, cls) {
  return h(
    "div",
    { class: "card" },
    h("p", { class: "card-label", text: label }),
    h("p", { class: "card-value " + (cls || ""), text: value }),
    extra || null,
  );
}

/** A term and its value in a description list. */
export function fact(label, value) {
  return h("div", null, h("dt", { text: label }), h("dd", { text: value }));
}

/** The local budget comparison in words with a bar capped at 100%. */
export function budgetSummary(report) {
  const b = report.budget;
  const d = report.display.budget;
  let text;
  switch (b.state) {
    case "none":
      return null;
    case "unknown":
      return h("div", { class: "budget" }, h("p", { class: "muted", text: t("budget.unknown", { target: d.target }) }));
    case "under":
    case "at":
      text = d.percent != null ? t("budget.under", { percent: d.percent, target: d.target, remaining: d.remaining }) : t("budget.zero_within", { target: d.target });
      break;
    default:
      text = d.percent != null ? t("budget.over", { percent: d.percent, target: d.target, excess: d.excess }) : t("budget.zero_over", { target: d.target, excess: d.excess });
  }
  const over = b.state === "over";
  const out = h("div", { class: "budget" + (over ? " over" : "") });
  if (b.percent != null) {
    // Only the bar is capped; the text shows the actual percent and excess.
    const bar = h("span", { class: "meter-bar" });
    bar.style.width = Math.min(Number(b.percent), 100) + "%";
    out.append(h("span", { class: "meter", attrs: { "aria-hidden": "true" } }, bar));
  }
  out.append(h("p", { class: "budget-text" }, over ? h("span", { class: "flag", text: t("web.budget.over") + " " }) : null, text));
  if (b.understated) {
    out.append(h("p", null, h("span", { class: "flag", text: "! " + t("day.incomplete") })));
  }
  return out;
}

/**
 * A table of repositories with minutes, net cost and the active metric's
 * share. rows have name, totals, display and share. The share column is
 * left out when every share is hidden, such as for a zero total.
 */
export function repositoryTable(state, title, rows, nameCell) {
  if (rows.length === 0) {
    return panel(title, h("p", { class: "muted", text: t("repos.none") }));
  }
  const share = (r) => (state.metric === "net" ? r.share.netCost : r.share.runnerMinutes);
  const showShare = rows.some((r) => share(r) != null);
  const head = [th(t("column.repository")), th(t("column.minutes"), true), th(t("column.net"), true)];
  if (showShare) {
    head.push(th(t("column.share"), true));
  }
  const body = rows.map((r) =>
    h(
      "tr",
      { class: r.name == null ? "unattributed-row" : "" },
      h("th", { attrs: { scope: "row" }, class: "name" }, nameCell ? nameCell(r) : repoName(r.name), understated(r.totals)),
      td(shown(r.display.runnerMinutes), true),
      td(shown(r.display.netCost), true),
      showShare ? td(share(r) == null ? "" : share(r), true) : null,
    ),
  );
  return panel(title, table(title, head, body));
}

/**
 * Ranks repositories by the active metric: the selected day's when a day is
 * selected, otherwise the month's.
 */
export function ranking(ctx, limit) {
  const { state, report } = ctx;
  const i = state.selectedDay;
  let rows;
  let title;
  if (i != null && report.display.days[i]) {
    rows = report.dayRepositories[i].repositories.map((r) => ({ name: r.name, totals: r, display: r.display, share: r.share }));
    title = t("detail.day_title", { date: shortDateOf(report, i), metric: metricName(state) });
  } else {
    const disp = report.display.repositories;
    rows = report.report.result.repositories.map((r, k) => ({ name: r.name, totals: r, display: disp[k], share: disp[k].share }));
    title = t("overview.top_repos", { metric: metricName(state) });
  }
  rows = rankRows(rows, (r) => metricNumber(r.totals, state));
  return repositoryTable(state, title, limit ? rows.slice(0, limit) : rows);
}

function shortDateOf(report, i) {
  return shortDate(report.report.result.daily[i].date);
}
