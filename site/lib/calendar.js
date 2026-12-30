// 把活動加進行事曆：.ics 檔，以及 Google／Outlook 網頁版的「新增活動」連結。
//
// 時間規則三種格式共用（span）：
//   - 來源只給日期 → 全天活動，不要變成半夜 12 點的活動
//   - 沒給結束時間 → 當作兩小時
// 全天活動的結束日在 .ics 與 Google 都是「不含當天」，所以要加一天；Outlook 也照這個算。

import { taipeiParts, addDays } from "./time.js";
import { formatWhere, isDateOnly, safeUrl } from "./format.js";

const TWO_HOURS = 2 * 3600000;

function span(ev) {
  const start = Date.parse(ev.starts_at);
  const end = Date.parse(ev.ends_at || "");
  if (isDateOnly(ev.starts_at)) {
    const first = taipeiParts(new Date(start)).ymd;
    const last = end > start ? taipeiParts(new Date(end)).ymd : first;
    return { allDay: true, start: first, end: addDays(last, 1) };
  }
  return { allDay: false, start: new Date(start).toISOString(), end: new Date(end > start ? end : start + TWO_HOURS).toISOString() };
}

const compact = (x) => x.replace(/[-:]/g, "").replace(/\.\d{3}/, "");

function details(ev) {
  return [(ev.description || "").slice(0, 400), safeUrl(ev.source_url)].filter(Boolean).join("\n\n");
}

export function icsFor(ev, now = new Date()) {
  const esc = (s) => String(s || "").replace(/[\\,;]/g, (c) => `\\${c}`).replace(/\r?\n/g, "\\n");
  const s = span(ev);
  const type = s.allDay ? ";VALUE=DATE" : "";
  return [
    "BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Ma//Taipei events//EN", "BEGIN:VEVENT",
    `UID:${ev.uid}@ma`, `DTSTAMP:${compact(now.toISOString())}`,
    `DTSTART${type}:${compact(s.start)}`, `DTEND${type}:${compact(s.end)}`,
    `SUMMARY:${esc(ev.title)}`, `LOCATION:${esc(formatWhere(ev))}`,
    ...(safeUrl(ev.source_url) ? [`URL:${safeUrl(ev.source_url)}`] : []),
    `DESCRIPTION:${esc(details(ev))}`,
    "END:VEVENT", "END:VCALENDAR",
  ].join("\r\n");
}

/** [[顯示名稱, 網址], ...]。Outlook 個人帳號與公司（Microsoft 365）帳號是兩個不同的網站 */
export function calendarLinks(ev) {
  const s = span(ev);
  const google = new URLSearchParams({
    action: "TEMPLATE", text: ev.title, dates: `${compact(s.start)}/${compact(s.end)}`,
    details: details(ev), location: formatWhere(ev), ctz: "Asia/Taipei",
  });
  // Outlook 把 + 當成字面的加號，空白要寫成 %20
  const outlook = new URLSearchParams({
    path: "/calendar/action/compose", rru: "addevent", subject: ev.title, startdt: s.start, enddt: s.end,
    allday: String(s.allDay), body: details(ev), location: formatWhere(ev),
  }).toString().replace(/\+/g, "%20");
  return [
    ["Google Calendar", `https://calendar.google.com/calendar/render?${google}`],
    ["Outlook.com", `https://outlook.live.com/calendar/0/deeplink/compose?${outlook}`],
    ["Outlook for work (Microsoft 365)", `https://outlook.office.com/calendar/0/deeplink/compose?${outlook}`],
  ];
}
