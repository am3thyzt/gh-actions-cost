// SVG line chart of one value per UTC day. Days that have not started have
// no point and are never drawn as zero. Every point can be reached with the
// pointer, by touch and from the keyboard, and announces its exact value as
// text formatted by the server.

import { h, s, t, shortDate, dayOfMonth, nextId } from "./lib.js";

// Keyboard positions survive re-rendering, keyed by chart.
const cursors = new Map();

/**
 * Builds a chart.
 *
 * opts.key       identifies the chart across renders
 * opts.days      report.result.daily
 * opts.values    one {value, text, breakdown?} per day, or null for days not started;
 *                text is null for unknown values
 * opts.kind      "minutes" or "usd", for axis labels
 * opts.title     accessible name
 * opts.yLabel    y-axis title with its unit
 * opts.selected  selected day index or null
 * opts.onSelect  called with a day index, or null to clear
 * opts.note      returns a day's status note, or ""
 * opts.height    pixel height
 */
export function lineChart(opts) {
  const tipId = nextId("tip");
  const liveId = nextId("live");
  const fig = h("figure", { class: "chart" });
  const plot = h("div", {
    class: "chart-plot",
    attrs: {
      tabindex: 0,
      role: "group",
      "aria-roledescription": t("web.chart.role"),
      "aria-label": opts.title + ". " + t("web.chart.keys"),
      "aria-describedby": liveId,
      "data-focus": "chart-" + opts.key,
    },
  });
  const tip = h("div", { class: "chart-tip", id: tipId, hidden: true, attrs: { role: "presentation" } });
  const live = h("p", { class: "visually-hidden", id: liveId, attrs: { "aria-live": "polite" } });
  fig.append(plot, tip, live);

  const started = [];
  opts.values.forEach((v, i) => {
    if (v) {
      started.push(i);
    }
  });

  let width = 0;
  let geometry = null;

  function describe(i) {
    const v = opts.values[i];
    const parts = [shortDate(opts.days[i].date)];
    if (v) {
      parts.push(v.text == null ? t("value.unknown") : v.text);
    }
    const note = opts.note(i);
    if (note) {
      parts.push(note);
    }
    if (i === opts.selected) {
      parts.push(t("web.chart.selected"));
    }
    return parts.join(" · ");
  }

  let tipDay = null;
  function showTip(i) {
    if (!geometry) {
      return;
    }
    if (tipDay === i && !tip.hidden) {
      return;
    }
    tipDay = i;
    tip.replaceChildren(h("div", { text: describe(i) }));
    for (const row of opts.values[i]?.breakdown || []) {
      const name = row.name || t("category.other");
      const amount = row.minutes == null ? t("value.unknown") : row.minutes + " " + t("unit.minutes");
      tip.append(h("div", { class: "tip-row" }, h("span", { text: name }), h("strong", { text: amount })));
    }
    tip.hidden = false;
    const x = geometry.x(i);
    const left = Math.min(Math.max(x - tip.offsetWidth / 2, 0), Math.max(width - tip.offsetWidth, 0));
    tip.style.left = left + "px";
    const y = opts.values[i] && geometry.y(opts.values[i].value);
    const below = y != null && y < tip.offsetHeight + 8;
    tip.style.top = below ? Math.min(y + 10, Math.max(0, opts.height - tip.offsetHeight)) + "px" : "0px";
  }

  function hideTip() {
    tip.hidden = true;
  }

  function draw(w) {
    hideTip();
    width = w;
    geometry = render(plot, opts, w, started);
    for (const hit of plot.querySelectorAll(".hit")) {
      const i = Number(hit.dataset.day);
      hit.addEventListener("pointerenter", () => showTip(i));
      hit.addEventListener("pointermove", () => showTip(i));
      hit.addEventListener("click", () => {
        if (opts.values[i]) {
          cursors.set(opts.key, i);
          opts.onSelect(i === opts.selected ? null : i);
        }
      });
    }
    const cur = cursors.get(opts.key);
    if (cur != null && document.activeElement === plot) {
      mark(cur);
    }
  }

  function mark(i) {
    for (const el of plot.querySelectorAll(".cursor")) {
      el.remove();
    }
    if (!geometry || i == null) {
      return;
    }
    const svg = plot.querySelector("svg");
    svg.append(s("line", { class: "cursor", x1: geometry.x(i), x2: geometry.x(i), y1: geometry.top, y2: geometry.bottom }));
    showTip(i);
    live.textContent = tip.innerText;
  }

  plot.addEventListener("pointerleave", hideTip);
  plot.addEventListener("focus", () => {
    let cur = cursors.get(opts.key);
    if (cur == null || !opts.values[cur]) {
      cur = opts.selected != null ? opts.selected : started[started.length - 1];
    }
    if (cur != null) {
      cursors.set(opts.key, cur);
      mark(cur);
    }
  });
  plot.addEventListener("blur", () => {
    mark(null);
    hideTip();
  });
  plot.addEventListener("keydown", (e) => {
    if (started.length === 0) {
      return;
    }
    let pos = started.indexOf(cursors.get(opts.key));
    switch (e.key) {
      case "ArrowLeft":
        pos = pos < 0 ? started.length - 1 : Math.max(pos - 1, 0);
        break;
      case "ArrowRight":
        pos = pos < 0 ? 0 : Math.min(pos + 1, started.length - 1);
        break;
      case "Home":
        pos = 0;
        break;
      case "End":
        pos = started.length - 1;
        break;
      case "Enter":
      case " ": {
        e.preventDefault();
        const i = cursors.get(opts.key);
        if (i != null) {
          opts.onSelect(i === opts.selected ? null : i);
        }
        return;
      }
      case "Escape":
        if (opts.selected != null) {
          e.preventDefault();
          opts.onSelect(null);
        }
        return;
      default:
        return;
    }
    e.preventDefault();
    cursors.set(opts.key, started[pos]);
    mark(started[pos]);
  });

  // Draw at the available width, and again when it changes.
  const ro = new ResizeObserver((entries) => {
    if (!fig.isConnected) {
      ro.disconnect();
      return;
    }
    const w = Math.floor(entries[0].contentRect.width);
    if (w > 0 && w !== width) {
      draw(w);
    }
  });
  ro.observe(plot);
  draw(640);
  return fig;
}

/** Draws the SVG into plot and returns the scales and plot bounds. */
function render(plot, opts, width, started) {
  const height = opts.height;
  const n = opts.days.length;
  let max = 0;
  for (const i of started) {
    max = Math.max(max, opts.values[i].value);
  }
  const ticks = niceTicks(max);
  const top = ticks[ticks.length - 1];
  const step = ticks.length > 1 ? ticks[1] - ticks[0] : 1;
  const labels = ticks.map((v) => tickLabel(v, step, opts.kind));
  const labelW = Math.max(...labels.map((l) => l.length)) * 7 + 8;

  const m = { top: 12, right: 12, bottom: 40, left: labelW + 22 };
  const pw = Math.max(width - m.left - m.right, 40);
  const ph = Math.max(height - m.top - m.bottom, 40);
  const bw = pw / n;
  const x = (i) => m.left + (i + 0.5) * bw;
  const y = (v) => m.top + ph - (top > 0 ? (v / top) * ph : 0);

  const svg = s("svg", {
    width,
    height,
    viewBox: "0 0 " + width + " " + height,
    "aria-hidden": "true",
    focusable: "false",
  });

  // Grid and y axis.
  ticks.forEach((v, k) => {
    const yy = y(v);
    svg.append(
      s("line", { class: k === 0 ? "axis" : "grid", x1: m.left, x2: m.left + pw, y1: yy, y2: yy }),
      s("text", { class: "tick", x: m.left - 6, y: yy, "text-anchor": "end", "dominant-baseline": "middle" }, labels[k]),
    );
  });
  svg.append(
    s(
      "text",
      { class: "axis-title", x: 0, y: 0, transform: "translate(12 " + (m.top + ph / 2) + ") rotate(-90)", "text-anchor": "middle" },
      opts.yLabel,
    ),
  );

  // X axis: day numbers.
  const every = bw >= 22 ? 1 : bw >= 11 ? 5 : 10;
  for (let i = 0; i < n; i++) {
    const day = dayOfMonth(opts.days[i].date);
    if (day === 1 || day % every === 0) {
      svg.append(s("text", { class: "tick", x: x(i), y: m.top + ph + 16, "text-anchor": "middle" }, String(day)));
    }
  }
  svg.append(s("text", { class: "axis-title", x: m.left + pw / 2, y: height - 6, "text-anchor": "middle" }, t("web.axis.day")));

  // Selection.
  if (opts.selected != null && opts.values[opts.selected]) {
    svg.append(s("line", { class: "selection", x1: x(opts.selected), x2: x(opts.selected), y1: m.top, y2: m.top + ph }));
  }

  // Line, broken where days have not started.
  let d = "";
  let pen = false;
  for (let i = 0; i < n; i++) {
    const v = opts.values[i];
    if (!v) {
      pen = false;
      continue;
    }
    d += (pen ? "L" : "M") + x(i).toFixed(1) + " " + y(v.value).toFixed(1);
    pen = true;
  }
  if (d) {
    svg.append(s("path", { class: "line", d }));
  }
  for (const i of started) {
    const day = opts.days[i];
    const cls = ["point"];
    if (day.rows === 0) {
      cls.push("empty");
    }
    if (day.status === "provisional") {
      cls.push("provisional");
    }
    if (i === opts.selected) {
      cls.push("selected");
    }
    const cx = x(i);
    const cy = y(opts.values[i].value);
    const r = i === opts.selected ? 5 : 3;
    if (opts.values[i].text == null || day.incomplete) {
      // A diamond, not only a color, marks a value that is unknown or may
      // be understated.
      cls.push("warn");
      const k = r + 1.5;
      svg.append(s("path", { class: cls.join(" "), d: `M${cx} ${cy - k}L${cx + k} ${cy}L${cx} ${cy + k}L${cx - k} ${cy}Z` }));
    } else {
      svg.append(s("circle", { class: cls.join(" "), cx, cy, r }));
    }
  }

  // Hit areas, one column per day.
  for (let i = 0; i < n; i++) {
    svg.append(s("rect", { class: "hit", "data-day": i, x: m.left + i * bw, y: m.top, width: bw, height: ph }));
  }
  plot.replaceChildren(svg);
  return { x, y, top: m.top, bottom: m.top + ph };
}

/** Returns 3 to 6 evenly spaced tick values from 0 covering max. */
export function niceTicks(max) {
  if (!(max > 0)) {
    return [0, 1];
  }
  const raw = max / 4;
  const mag = Math.pow(10, Math.floor(Math.log10(raw)));
  const step = [1, 2, 2.5, 5, 10].map((f) => f * mag).find((st) => st >= raw);
  const out = [];
  for (let k = 0; k * step < max + step * 1e-9 || out.length < 2; k++) {
    out.push(k * step);
  }
  if (out[out.length - 1] < max) {
    out.push(out.length * step);
  }
  return out;
}

/**
 * Formats an axis tick. Ticks are scale marks, not report values, so they
 * are rounded to the step's precision.
 */
export function tickLabel(v, step, kind) {
  let places = 0;
  if (step < 1) {
    places = Math.min(Math.ceil(-Math.log10(step) - 1e-9), 6);
    if (Math.abs(Math.round(step * Math.pow(10, places)) - step * Math.pow(10, places)) > 1e-6) {
      places++;
    }
  }
  if (kind === "usd") {
    places = Math.max(places, 2);
  }
  const [int, frac] = v.toFixed(places).split(".");
  const grouped = int.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  const num = frac ? grouped + "." + frac : grouped;
  return kind === "usd" ? "$" + num : num;
}
