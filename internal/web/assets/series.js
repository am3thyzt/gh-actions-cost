// Daily series: chart controls, charts, their table equivalents and the
// selected day's details.

import { h, t, shortDate, shown } from "./lib.js";
import { lineChart } from "./chart.js";
import { dayNote, fact, metricName, panel, table, td, th } from "./ui.js";

/** Titles a chart of the active metric and mode. */
export function chartTitle(state) {
  return t(state.mode === "cumulative" ? "chart.cumulative" : "chart.daily", { metric: metricName(state) });
}

/** The point of a series day in the active mode, or null. */
function point(d, state) {
  return d ? (state.mode === "cumulative" ? d.cumulative : d.daily) : null;
}

/** The formatted text of a point in the active metric; null when unknown. */
function pointText(p, state) {
  return state.metric === "net" ? p.netText : p.minutesText;
}

/** Turns a display series into chart values in the active metric and mode. */
function chartValues(series, state) {
  return series.map((d) => {
    const p = point(d, state);
    if (!p) {
      return null;
    }
    const net = state.metric === "net";
    return { value: Number(net ? p.net : p.minutes), text: pointText(p, state), breakdown: net ? undefined : p.breakdown };
  });
}

/** A group of toggle buttons. */
function toggle(label, focus, options, current, onPick) {
  return h(
    "div",
    { class: "toggle", attrs: { role: "group", "aria-label": label } },
    h("span", { class: "toggle-label", attrs: { "aria-hidden": "true" }, text: label }),
    options.map(([value, text]) =>
      h("button", {
        type: "button",
        class: "btn toggle-btn",
        text,
        attrs: { "aria-pressed": String(value === current), "data-focus": focus + "-" + value },
        on: { click: () => onPick(value) },
      }),
    ),
  );
}

/** Metric and chart mode controls. Switching them reads nothing. */
export function chartControls(ctx) {
  const { state, set } = ctx;
  return h(
    "div",
    { class: "controls" },
    toggle(t("web.metric"), "metric", [["minutes", t("summary.minutes")], ["net", t("summary.net")]], state.metric, (metric) => set({ metric })),
    toggle(t("web.mode"), "mode", [["daily", t("web.mode.daily")], ["cumulative", t("web.mode.cumulative")]], state.mode, (mode) => set({ mode })),
  );
}

/**
 * A chart of a daily display series in the active metric and mode. days
 * and title default to the month's days and the chart title.
 */
export function seriesChart(ctx, key, series, height, selected, onSelect, days, title) {
  const { state, report } = ctx;
  days = days || report.report.result.daily;
  return lineChart({
    key,
    days,
    values: chartValues(series, state),
    kind: state.metric === "net" ? "usd" : "minutes",
    title: title || chartTitle(state),
    yLabel: t(state.metric === "net" ? "web.axis.net" : "web.axis.minutes"),
    selected,
    onSelect,
    note: (i) => dayNote(days[i]),
    height,
  });
}

/** Pairs each chart marker with its meaning. */
export function legend() {
  const item = (cls, key) => h("span", { class: "legend-item" }, h("span", { class: "swatch " + cls, attrs: { "aria-hidden": "true" } }), t(key));
  return h(
    "p",
    { class: "legend" },
    item("swatch-reported", "web.legend.reported"),
    item("swatch-empty", "web.legend.empty"),
    item("swatch-provisional", "web.legend.provisional"),
    item("swatch-warn", "web.legend.warn"),
  );
}

/** The values of a series as a table, for readers who cannot see the chart. */
export function seriesTable(ctx, series) {
  const { state, report } = ctx;
  const suffix = state.mode === "cumulative" ? t("column.cumulative_suffix") : "";
  const rows = report.report.result.daily.map((day, i) => {
    const p = point(series[i], state);
    return h("tr", null, h("th", { attrs: { scope: "row" }, text: shortDate(day.date) }), td(p ? shown(pointText(p, state)) : "", true), td(dayNote(day)));
  });
  const head = [th(t("column.date")), th(t(state.metric === "net" ? "column.net" : "column.minutes") + suffix, true), th(t("column.note"))];
  return h("details", { class: "values" }, h("summary", { text: t("web.table.show") }), table(chartTitle(state), head, rows, "compact"));
}

/** The selected day's totals, or a hint when none is selected. */
export function dayDetails(ctx) {
  const { state, report, set } = ctx;
  const i = state.selectedDay;
  if (i == null || !report.display.days[i]) {
    return panel(t("web.day.details"), h("p", { class: "muted", text: t("web.day.hint") }));
  }
  const day = report.report.result.daily[i];
  const p = report.display.days[i].daily;
  const note = dayNote(day);
  return panel(
    t("web.day.details") + " · " + shortDate(day.date),
    h("dl", { class: "facts" }, fact(t("summary.minutes"), shown(p.minutesText)), fact(t("summary.net"), shown(p.netText)), note ? fact(t("column.note"), note) : null),
    h("button", {
      type: "button",
      class: "btn",
      text: t("web.day.clear"),
      attrs: { "data-focus": "clear-day" },
      on: { click: () => set({ selectedDay: null }) },
    }),
  );
}
