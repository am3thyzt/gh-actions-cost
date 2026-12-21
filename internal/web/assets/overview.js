// Overview: the month's totals, forecast and budget, the daily chart, a
// repository ranking and the selected day.

import { h, t, shortDate, shown } from "./lib.js";
import { budgetSummary, card, panel, ranking, understated } from "./ui.js";
import { chartControls, chartTitle, dayDetails, legend, seriesChart, seriesTable } from "./series.js";

export function renderOverview(ctx) {
  const { state, report, set } = ctx;
  const sum = report.report.result.summary;
  const d = report.display;
  const cards = [card(t("summary.minutes"), shown(d.runnerMinutes), understated(sum)), card(t("summary.net"), shown(d.netCost), understated(sum))];
  const f = d.forecast;
  if (f.state === "available") {
    const v = f.minutes == null ? t("value.unknown") : t("forecast.value", { minutes: f.minutes, date: shortDate(f.date) });
    cards.push(card(t("summary.forecast"), v, f.incomplete ? h("span", { class: "flag", text: "! " + t("day.incomplete") }) : null, "small"));
  } else if (f.state === "later") {
    cards.push(card(t("summary.forecast"), t("forecast.later"), null, "small muted"));
  }
  if (report.budget.state !== "none") {
    cards.push(h("div", { class: "card" }, h("p", { class: "card-label", text: t("summary.budget") }), budgetSummary(report)));
  }

  return h(
    "div",
    { class: "view" },
    h("h2", { class: "visually-hidden", text: t("tab.overview") + " · " + t("header.month", { month: report.month }) }),
    h("div", { class: "cards" }, cards),
    panel(
      chartTitle(state),
      chartControls(ctx),
      sum.rows === 0 ? h("p", { class: "muted", text: t("web.month_empty") }) : null,
      seriesChart(ctx, "overview", d.days, 240, state.selectedDay, (i) => set({ selectedDay: i })),
      legend(),
      seriesTable(ctx, d.days),
    ),
    h("div", { class: "split" }, ranking(ctx, 10), dayDetails(ctx)),
  );
}
