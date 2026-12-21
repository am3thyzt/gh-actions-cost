// Costs: gross cost, discounts and net cost, the optional local budget and a
// breakdown by runner and storage category and SKU.

import { h, t, shown } from "./lib.js";
import { budgetSummary, card, panel, table, td, th, understated } from "./ui.js";

const CATEGORIES = ["runner", "storage", "other"];

export function renderCosts(ctx) {
  const { report } = ctx;
  const sum = report.report.result.summary;
  const d = report.display;

  const budget =
    report.budget.state === "none"
      ? [h("p", { text: t("budget.none") }), h("p", { class: "muted" }, h("code", { text: t("budget.setup") }))]
      : [budgetSummary(report), h("p", { class: "muted", text: t("budget.local_only") })];

  return h(
    "div",
    { class: "view" },
    h("h2", { class: "visually-hidden", text: t("costs.title", { month: report.month }) }),
    h(
      "div",
      { class: "cards" },
      card(t("costs.gross"), shown(d.grossCost)),
      card(t("costs.discounts"), shown(d.discounts)),
      card(t("costs.net"), shown(d.netCost), understated(sum)),
    ),
    h(
      "div",
      { class: "split" },
      panel(t("summary.budget"), ...budget),
      panel(t("costs.title", { month: report.month }), h("p", { text: t("costs.note") }), billingLink(ctx.billingUrl)),
    ),
    breakdown(report),
  );
}

/** Links to GitHub Billing, where the shared allowance and credits are shown. */
function billingLink(url) {
  if (typeof url !== "string" || !url.startsWith("https://")) {
    return null;
  }
  return h("p", null, h("a", { href: url, text: t("web.costs.billing"), attrs: { target: "_blank", rel: "noopener noreferrer" } }));
}

/**
 * Lists each category with its SKUs. Quantities are shown only in their own
 * unit: runner minutes for the runner category and each SKU's unit for SKUs.
 */
function breakdown(report) {
  const sum = report.report.result.summary;
  const skus = report.report.result.skus;
  const d = report.display;
  const rows = [];
  for (const cat of CATEGORIES) {
    const totals = sum.categories[cat];
    const items = skus.map((s, i) => ({ s, disp: d.skus[i] })).filter((x) => x.s.category === cat);
    // Runner and storage are always listed; other only when it has rows.
    if (cat === "other" && totals.rows === 0 && items.length === 0) {
      continue;
    }
    const v = d.categories[cat];
    const qty = cat === "runner" && v.runnerMinutes != null ? v.runnerMinutes + " " + t("unit.minutes") : "";
    rows.push(costRow("category", h("span", { class: "category", text: t("category." + cat) }), qty, v, totals));
    for (const { s, disp } of items) {
      const name = h("span", { class: "sku" }, h("span", { class: "repo-name", text: s.sku }));
      const q = disp.quantity == null ? t("value.unknown") : disp.quantity + " " + s.unit;
      rows.push(costRow("sku-row", name, q, disp, s));
    }
  }
  const title = t("costs.breakdown");
  const head = [th(t("column.item")), th(t("column.quantity"), true), th(t("column.gross"), true), th(t("column.discounts"), true), th(t("column.net"), true)];
  return panel(title, table(title, head, rows, "costs"));
}

function costRow(cls, name, qty, v, totals) {
  return h(
    "tr",
    { class: cls },
    h("th", { attrs: { scope: "row" } }, name, understated(totals)),
    td(qty, true),
    td(shown(v.grossCost), true),
    td(shown(v.discounts), true),
    td(shown(v.netCost), true),
  );
}
