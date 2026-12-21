// Daily: the chart above a keyboard-accessible date table, and the selected
// day's repositories.

import { h, t, shortDate, shown } from "./lib.js";
import { dayNote, panel, ranking, table, td, th } from "./ui.js";
import { chartControls, dayDetails, legend, seriesChart, chartTitle } from "./series.js";

export function renderDaily(ctx) {
  const { state, report, set } = ctx;
  const series = report.display.days;
  const cumulative = state.mode === "cumulative";
  const suffix = cumulative ? t("column.cumulative_suffix") : "";
  const pick = (i) => set({ selectedDay: i });

  const rows = report.report.result.daily.map((day, i) => {
    const sd = series[i];
    const p = sd && (cumulative ? sd.cumulative : sd.daily);
    const selected = i === state.selectedDay;
    // Days that have not started cannot be selected.
    const date = sd
      ? h("button", {
          type: "button",
          class: "link-btn",
          text: shortDate(day.date),
          attrs: { "aria-pressed": String(selected), "aria-label": t("web.day.select", { date: shortDate(day.date) }), "data-focus": "day-" + i },
          on: { click: () => pick(selected ? null : i) },
        })
      : shortDate(day.date);
    return h(
      "tr",
      { class: (selected ? "selected " : "") + (sd ? "" : "future") },
      h("th", { attrs: { scope: "row" } }, date),
      td(p ? shown(p.minutesText) : "", true),
      td(p ? shown(p.netText) : "", true),
      td(dayNote(day)),
    );
  });
  const title = t("daily.title", { month: report.month });
  const head = [th(t("column.date")), th(t("column.minutes") + suffix, true), th(t("column.net") + suffix, true), th(t("column.note"))];

  // The breakdown always shows the day's own values, also when the chart
  // is cumulative. Without a selection it shows the month.
  const selected = state.selectedDay != null && series[state.selectedDay];
  const side = selected ? [ranking(ctx, 0), dayDetails(ctx)] : [dayDetails(ctx), ranking(ctx, 0)];
  return h(
    "div",
    { class: "view" },
    panel(chartTitle(state), chartControls(ctx), seriesChart(ctx, "daily", series, 300, state.selectedDay, pick), legend()),
    h("div", { class: "split" }, panel(title, table(title, head, rows, "days")), h("div", { class: "stack" }, side)),
  );
}
