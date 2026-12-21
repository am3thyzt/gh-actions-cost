// Preview page for the local dashboard. It reads only this server's API and
// renders every value as text. The full dashboard replaces it.
"use strict";

(async () => {
  const $ = (id) => document.getElementById(id);
  const state = $("state");

  async function getJSON(path) {
    const res = await fetch(path, { credentials: "same-origin", cache: "no-store" });
    const body = await res.json();
    if (!res.ok) {
      throw new Error((body && body.error && body.error.message) || res.statusText);
    }
    return body;
  }

  function t(msgs, key, args) {
    let s = msgs[key] || key;
    for (const [k, v] of Object.entries(args || {})) {
      s = s.split("{" + k + "}").join(v);
    }
    return s;
  }

  try {
    const boot = await getJSON("/api/bootstrap");
    const msgs = await getJSON("/api/i18n/" + encodeURIComponent(boot.lang));
    document.documentElement.lang = boot.lang;
    document.title = t(msgs, "web.title") + " · gh actions-cost";
    $("title").textContent = t(msgs, "web.title");
    $("month").textContent = t(msgs, "header.month", { month: boot.month });
    $("note").textContent = t(msgs, "web.placeholder");
    state.textContent = t(msgs, "state.loading", { month: boot.month });

    let report;
    try {
      report = await getJSON("/api/report?month=" + encodeURIComponent(boot.month));
    } catch (err) {
      state.textContent = t(msgs, "state.failed", { month: boot.month }) + ": " + err.message;
      state.className = "warn";
      return;
    }
    const unknown = t(msgs, "value.unknown");
    $("label-minutes").textContent = t(msgs, "summary.minutes");
    $("value-minutes").textContent = report.display.runnerMinutes ?? unknown;
    $("label-net").textContent = t(msgs, "summary.net");
    $("value-net").textContent = report.display.netCost ?? unknown;
    $("summary").hidden = false;

    const read = report.fetchedAt ? report.fetchedAt.slice(11, 16) + " UTC" : "";
    if (report.stale) {
      state.textContent = t(msgs, "warn.stale", { time: read, error: report.staleError ? report.staleError.message : "" });
      state.className = "warn";
    } else if (report.report.meta.status === "partial") {
      state.textContent = t(msgs, "warn.partial");
      state.className = "warn";
    } else {
      state.textContent = read ? t(msgs, "status.read_at", { time: read }) : "";
    }
  } catch (err) {
    state.textContent = err.message;
    state.className = "warn";
  }
})();
