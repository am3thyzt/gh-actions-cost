// Shared helpers for the dashboard: interface text, dates and DOM building.
// Every value from the API is inserted as text, never as markup.

const SVG_NS = "http://www.w3.org/2000/svg";

const EN_MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

let messages = {};
let language = "en";

/** Sets the catalog used by t. */
export function setCatalog(lang, msgs) {
  language = lang;
  messages = msgs;
}

export function lang() {
  return language;
}

/**
 * Returns the message for key with each {name} placeholder replaced. A
 * missing key returns the key itself, like the terminal UI. Values are
 * inserted once, so a value that looks like a placeholder stays as is.
 */
export function t(key, args) {
  const msg = Object.prototype.hasOwnProperty.call(messages, key) ? messages[key] : key;
  if (!args) {
    return msg;
  }
  return msg.replace(/\{([a-z_]+)\}/g, (m, name) => (Object.prototype.hasOwnProperty.call(args, name) ? String(args[name]) : m));
}

/** Formats a YYYY-MM-DD UTC day like the terminal UI: "Jun 7" or "6月7日". */
export function shortDate(iso) {
  const [, m, d] = iso.split("-").map(Number);
  if (language === "ja") {
    return m + "月" + d + "日";
  }
  return EN_MONTHS[m - 1] + " " + d;
}

/** Returns the day of the month of a YYYY-MM-DD date. */
export function dayOfMonth(iso) {
  return Number(iso.slice(8, 10));
}

/** Formats an RFC 3339 UTC time as "09:05 UTC". */
export function clock(rfc3339) {
  return rfc3339.slice(11, 16) + " UTC";
}

/** Returns the month before or after a YYYY-MM month. */
export function addMonths(month, n) {
  let [y, m] = month.split("-").map(Number);
  m += n;
  while (m < 1) {
    m += 12;
    y--;
  }
  while (m > 12) {
    m -= 12;
    y++;
  }
  return String(y).padStart(4, "0") + "-" + String(m).padStart(2, "0");
}

/** Shows a formatted value, or "unknown" when it is null. */
export function shown(v) {
  return v == null ? t("value.unknown") : v;
}

/**
 * Creates an element. props sets properties, except "class", "text", "attrs"
 * and "on". Children may be nodes, strings (as text) or null.
 */
export function h(tag, props, ...children) {
  return build(document.createElement(tag), props, children);
}

/** Creates an SVG element. */
export function s(tag, attrs, ...children) {
  return build(document.createElementNS(SVG_NS, tag), { attrs }, children);
}

function build(el, props, children) {
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null) {
      continue;
    }
    if (k === "class") {
      el.setAttribute("class", v);
    } else if (k === "text") {
      el.textContent = v;
    } else if (k === "attrs") {
      for (const [a, av] of Object.entries(v)) {
        if (av != null && av !== false) {
          el.setAttribute(a, av === true ? "" : String(av));
        }
      }
    } else if (k === "on") {
      for (const [ev, fn] of Object.entries(v)) {
        el.addEventListener(ev, fn);
      }
    } else {
      el[k] = v;
    }
  }
  for (const c of children.flat()) {
    if (c == null || c === false) {
      continue;
    }
    el.append(typeof c === "string" ? document.createTextNode(c) : c);
  }
  return el;
}

/** Replaces the children of el. */
export function fill(el, ...children) {
  el.replaceChildren();
  build(el, null, children);
  return el;
}

let uid = 0;

/** Returns a new element id. */
export function nextId(prefix) {
  uid++;
  return prefix + "-" + uid;
}
