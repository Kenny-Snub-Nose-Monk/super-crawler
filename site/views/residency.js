// 「今年在台灣待了幾天」：大號的數字欄、一年一格一天的格子、身分與下一個期限。
// 原本在首頁，首頁改成介紹頁之後搬到稅務頁最上面；介紹頁的第一題也用同一個 statusFor。

import { h, icon } from "../lib/dom.js";
import { taipeiParts, addDays } from "../lib/time.js";
import { shortDate } from "../lib/format.js";
import { residency, resolveParams } from "../lib/tax.js";
import { yearGrid, dayOfYear, daysInYear, factMark, figure } from "./report.js";
import { nextCalendarItem } from "./tax.js";

/** 天數 → 身分說明。今年還沒過完，所以要說「還差幾天、待到哪天就夠」。 */
export function statusFor(days, { year, todayYmd, P, total }) {
  const res = residency(days, P);
  const line = P.residency_days.value;
  const left = Math.max(0, total - dayOfYear(todayYmd));
  if (res.resident) {
    return { word: "Resident", tone: "red", text: `Past ${line} days, so you're taxed like a local: progressive rates on net income, and you file each May.` };
  }
  const need = line - res.days;
  if (need <= left) {
    const by = addDays(todayYmd, need);
    return { word: "Not yet", tone: null, text: `${need} more days in Taiwan makes you a resident for ${year}. Staying without a break, that's ${shortDate(`${by}T12:00:00+08:00`)}.` };
  }
  return { word: "Non-resident", tone: null, text: `Fewer than ${line} days are possible in ${year} now. Your Taiwan salary is taxed by flat withholding.` };
}

/** 網址帶來的天數：可以被手改，所以只留 0 到那一年天數之間的整數；看不懂就當沒給 */
export function daysFromParam(value, total) {
  const n = Math.floor(Number(value));
  return value == null || value === "" || !Number.isFinite(n) ? null : Math.min(total, Math.max(0, n));
}

/** 打進欄位的字 → { days } 或 { error }；空白是「還沒填」，兩個都沒有 */
export function readDays(text, year, total) {
  const t = String(text).normalize("NFKC").trim();   // 中文輸入法的全形數字也收
  if (t === "") return {};
  if (!/^\d+$/.test(t)) return { error: `Use a whole number from 0 to ${total}.` };
  return Number(t) > total ? { error: `${year} has ${total} days. Enter ${total} or fewer.` } : { days: Number(t) };
}

/**
 * 大號的天數欄。跟旁邊的統計數字長得太像會看不出能改，所以有外框、有「Edit」。
 * 小數點、負號打不進去；超過一年的天數只顯示錯誤，結果停在上一個合理的值。
 */
export function daysField({ id, prefix, value, year, total, unit, onDays }) {
  let last = value;
  const input = h("input", {
    id, class: `${prefix}-input`, type: "text", inputmode: "numeric", maxlength: "3", autocomplete: "off",
    value: String(value), "aria-describedby": `${id}-error`,
  });
  const sizer = h("span", { class: `${prefix}-input days-sizer`, "aria-hidden": "true" });
  const unitEl = h("span", { class: `${prefix}-unit` });
  const error = h("p", { class: "field-error days-error", id: `${id}-error`, role: "alert", hidden: true });
  const edit = h("button", { type: "button", class: "days-edit", "aria-label": "Edit the number of days" }, icon("pencil"), "Edit");
  edit.addEventListener("click", () => { input.focus(); input.select(); });

  const say = (msg) => {
    error.textContent = msg || "";
    error.hidden = !msg;
    if (msg) input.setAttribute("aria-invalid", "true"); else input.removeAttribute("aria-invalid");
  };
  // 欄寬跟著數字的實際寬度走（同字型的影子量），單位才會緊貼在數字後面
  const fit = () => {
    sizer.textContent = input.value || "0";
    if (sizer.offsetWidth) input.style.width = `${sizer.offsetWidth + 6}px`;
    unitEl.textContent = unit(last);
  };
  input.addEventListener("beforeinput", (e) => {
    if (e.isComposing || !e.data || !/\D/.test(e.data.normalize("NFKC").trim())) return;
    e.preventDefault();
    say(readDays("x", year, total).error);
  });
  const read = () => {
    const r = readDays(input.value, year, total);
    say(r.error);
    if (r.days !== undefined) { last = r.days; onDays(last); }
    fit();
  };
  input.addEventListener("input", (e) => { if (!e.isComposing) read(); });
  input.addEventListener("compositionend", read);
  // 清空就離開、或留著不合理的數字：回到畫面上正在用的那個天數
  input.addEventListener("blur", () => { input.value = String(last); say(null); fit(); });
  return { node: h("div", null, h("div", { class: prefix === "q-days" ? "q-days" : "days-field" }, input, unitEl, sizer, edit), error), fit };
}

/** 今年的課稅年度、今天、參數與預設天數（從 1 月 1 日起每天都在；入境當天不算，所以是第幾天減一） */
export function residencyContext(state) {
  const t = taipeiParts();
  const year = Number(t.ymd.slice(0, 4));
  const P = resolveParams(state.content.tax, year);
  return { year, todayYmd: t.ymd, P, total: daysInYear(year), elapsed: Math.max(0, dayOfYear(t.ymd) - 1) };
}

/**
 * 整塊的天數工具。route 是天數要同步到的網址（#/tax?days=212），
 * headingLevel 決定那句問題是頁面的 h1 還是章節的 h2。
 */
export function residencyAsk({ state, params, route, headingLevel = "h2" }) {
  const rc = residencyContext(state);
  const { year, todayYmd, P, elapsed } = rc;
  const tax = state.content.tax;
  const grid = yearGrid({ year, todayYmd, line: P.residency_days.value });

  const fromUrl = daysFromParam(params.get("days"), grid.total);
  const start = fromUrl ?? elapsed;
  const hint = h("p", { class: "days-hint", id: "days-hint" });

  const statusSlot = h("div", { class: "fig" });

  const paint = (d, { sync = true } = {}) => {
    grid.update(d);
    hint.textContent = d === elapsed && fromUrl === null
      ? "Filled in as if you've been here since 1 January. Change it to your own count."
      : "Arrival days don't count; departure days do.";
    const s = statusFor(d, rc);
    statusSlot.replaceChildren(
      h("p", { class: "fig-l" }, `Your status for ${year}`),
      h("p", { class: `fig-v${s.tone ? ` ${s.tone}` : ""}` }, s.word, factMark("residency_days", state)),
      h("p", { class: "fig-t" }, s.text));
    if (sync) window.site.navigate(route, { days: d }, { replace: true, render: false });
  };
  const field = daysField({ id: "days", prefix: "days", value: start, year, total: grid.total,
    unit: (d) => (d === 1 ? "day" : "days"), onDays: paint });

  const next = nextCalendarItem(tax.calendar, todayYmd);
  const deadline = next
    ? h("div", { class: "fig" },
      h("p", { class: "fig-l" }, "Next on the tax calendar"),
      h("p", { class: "fig-v" }, next.whenLabel, next.item.fact ? factMark(next.item.fact, state) : null),
      h("p", { class: "fig-t" }, next.item.title))
    : figure({ label: "Next on the tax calendar", value: "Nothing due", text: "The calendar for next year appears once it's announced." });

  const node = h("section", { class: "wrap ask" },
    h("div", { class: "ask-q" },
      h("label", { for: "days" }, h(headingLevel, { class: "ask-title" }, `How many days have you been in Taiwan in ${year}?`)),
      field.node,
      hint,
      h("p", { class: "days-alt" }, "Not sure? ", h("a", { href: "#/guide/183-day-rule" }, "See how days are counted"), ", with worked examples for trips in and out.")),
    h("div", { class: "ask-grid" }, grid.el),
    h("div", { class: "figs two" }, statusSlot, deadline));

  paint(start, { sync: false });
  return { node, after: field.fit };
}
