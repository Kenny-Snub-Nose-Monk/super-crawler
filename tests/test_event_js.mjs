// 活動頁的「同一系列的其他場次」與「類似活動」—— 中文標題的回歸測試。
//
// 跑法： node tests/test_event_js.mjs
// 曾經的 bug：標題正規化用了 JS 的 \W，中文全被刪成空字串，
// 同一個主辦的每一場中文活動都互相變成「其他場次」（WebMCP 的 get_event 也照樣回傳）。

import { otherSessions, similarEvents } from "../site/views/event.js";
import { icsFor, calendarLinks } from "../site/lib/calendar.js";
import { cleanKeyword, orderDates, paramsFromUrl } from "../site/views/events.js";
import { markParts, groupByGuide, byDate } from "../site/views/search.js";

let failures = 0;
function check(label, cond, detail = "") {
  console.log(`  ${cond ? "PASS" : "FAIL"}  ${label}${detail ? `  ${detail}` : ""}`);
  if (!cond) failures++;
}

const ev = (uid, title, starts_at, extra = {}) => ({
  uid, title, starts_at, status: "upcoming", type: "outdoor_challenge", organizer: "Taiwan Pathfinder 台灣引路人", tags: [], ...extra,
});
const climb1 = ev("tp:climb-1018", "熱海攀岩體驗", "2026-10-18T00:00:00+08:00");
const climb2 = ev("tp:climb-1115", "熱海攀岩體驗", "2026-11-15T00:00:00+08:00");
const canyon = ev("tp:canyon-1024", "大尖山瀑布溯溪", "2026-10-24T00:00:00+08:00");
const longdong1 = ev("tp:ld-1121", "龍洞新手攀岩 Longdong", "2026-11-21T00:00:00+08:00");
const longdong2 = ev("tp:ld-1206", "龍洞新手攀岩　Longdong！", "2026-12-06T00:00:00+08:00");
const otherOrg = ev("x:climb", "熱海攀岩體驗", "2026-10-25T00:00:00+08:00", { organizer: "別的社團" });
const expired = ev("tp:climb-0901", "熱海攀岩體驗", "2026-09-01T00:00:00+08:00", { status: "expired" });
const all = [climb1, climb2, canyon, longdong1, longdong2, otherOrg, expired];

console.log("1. 其他場次：同主辦、同標題（中文也要比得出來）、還沒開始");
const s1 = otherSessions(climb1, all).map((e) => e.uid);
check("同標題的另一場算", s1.includes("tp:climb-1115"), JSON.stringify(s1));
check("同主辦但不同活動的不算", !s1.includes("tp:canyon-1024") && !s1.includes("tp:ld-1121"), JSON.stringify(s1));
check("不同主辦的不算", !s1.includes("x:climb"));
check("已結束的不算", !s1.includes("tp:climb-0901"));
const s2 = otherSessions(longdong1, all).map((e) => e.uid);
check("空白、全形空白、標點不影響比對", JSON.stringify(s2) === JSON.stringify(["tp:ld-1206"]), JSON.stringify(s2));
check("只有一場的活動沒有其他場次", otherSessions(canyon, all).length === 0);

console.log("\n2. 類似活動：同類型、但不是同一個活動");
const sim = similarEvents(climb1, all).map((e) => e.uid);
check("不同標題的同類活動會出現", sim.includes("tp:canyon-1024"), JSON.stringify(sim));
check("同標題的其他場次不算「類似」", !sim.includes("tp:climb-1115"), JSON.stringify(sim));

console.log("\n3. 加入行事曆（QA #21）");
const NOW = new Date("2026-12-28T00:00:00Z");
const timed = ev("a:1", "Jazz & wine, live", "2026-12-31T19:30:00+08:00", { ends_at: "2026-12-31T21:00:00+08:00", source_url: "https://example.com/e?a=1&b=2", description: "Line one\nLine two; bring ID" });
const ics = icsFor(timed, NOW);
check(".ics 時間換成 UTC", ics.includes("DTSTART:20261231T113000Z") && ics.includes("DTEND:20261231T130000Z"), ics);
check(".ics 逗號、分號、換行有跳脫", ics.includes("SUMMARY:Jazz & wine\\, live") && ics.includes("Line one\\nLine two\\; bring ID"));
const links = Object.fromEntries(calendarLinks(timed));
const g = new URL(links["Google Calendar"]);
check("Google：網域、標題、時間", g.host === "calendar.google.com" && g.searchParams.get("text") === "Jazz & wine, live" && g.searchParams.get("dates") === "20261231T113000Z/20261231T130000Z", g.href);
check("Google：說明裡的網址完整", g.searchParams.get("details").endsWith("https://example.com/e?a=1&b=2"));
const o = new URL(links["Outlook.com"]);
check("Outlook：時間、不是全天、空白不寫成 +", o.searchParams.get("startdt") === "2026-12-31T11:30:00.000Z" && o.searchParams.get("allday") === "false" && !o.search.includes("+"), o.href);
check("Outlook 個人與公司帳號各一個", new URL(links["Outlook for work (Microsoft 365)"]).host === "outlook.office.com" && o.host === "outlook.live.com");
const day1 = ev("a:2", "市集", "2026-12-31T00:00:00+08:00", { ends_at: "2027-01-02T23:59:59+08:00" });
check("只有日期的活動是全天，結束日不含當天", icsFor(day1, NOW).includes("DTSTART;VALUE=DATE:20261231\r\nDTEND;VALUE=DATE:20270103"), icsFor(day1, NOW));
check("沒有連結時不寫空的 URL", !/URL:/.test(icsFor(day1, NOW)));
const noEnd = ev("a:3", "x", "2026-12-31T19:30:00+08:00");
check("沒給結束時間 → 兩小時", icsFor(noEnd, NOW).includes("DTEND:20261231T133000Z"));

console.log("\n4. 活動頁的關鍵字與日期（QA #13、#14）");
for (const [input, want] of [["%jazz*", "jazz"], ["(live) music", "live music"], ["%*()", ""], ["爵士", "爵士"], ["C++", "C++"], ["R&B", "R&B"], ["Da'an", "Da'an"], ["  a   b ", "a b"], ["---", ""], ["café", "café"]]) {
  check(`「${input}」→「${want}」`, cleanKeyword(input) === want, cleanKeyword(input));
}
const od = orderDates({ start_after: "2027-01-10", start_before: "2027-01-05" });
check("起日晚於迄日 → 對調", od.start_after === "2027-01-05" && od.start_before === "2027-01-10");
check("順序正確、或只有一個日期時不動", orderDates({ start_after: "2027-01-05", start_before: "" }).start_after === "2027-01-05");
const pu = paramsFromUrl(new URLSearchParams("keyword=%25jazz&start_after=2027-01-10&start_before=2027-01-05")).params;
check("網址帶來的也一樣處理", pu.keyword === "jazz" && pu.start_after.startsWith("2027-01-05T00:00") && pu.start_before.startsWith("2027-01-10T23:59"), JSON.stringify(pu));

console.log("\n5. 搜尋結果的呈現（QA #10、#11）");
const marks = (t, w) => markParts(t, w).filter(([, hit]) => hit).map(([x]) => x);
check("「183 days」整段標出來", JSON.stringify(marks("At least 183 days in Taiwan; 90 days is not enough", ["183", "days"])) === '["183 days","days"]', JSON.stringify(marks("At least 183 days in Taiwan; 90 days is not enough", ["183", "days"])));
check("切開再接回去，文字不變", markParts("a 183-days b", ["183", "days"]).map(([x]) => x).join("") === "a 183-days b");
check("關鍵字有正規表示式符號也不會壞", marks("learn C++ now", ["c++"])[0] === "C++");
const grouped = groupByGuide([{ slug: "a", guideTitle: "A", sectionId: "1" }, { slug: "b", guideTitle: "B", sectionId: "1" }, { slug: "a", guideTitle: "A", sectionId: "2" }]);
check("同一篇指南收成一筆，順序照第一次出現", grouped.length === 2 && grouped[0].slug === "a" && grouped[0].sections.length === 2);
check("依日期排、進行中的放最後", byDate([climb2, { ...canyon, status: "ongoing" }, climb1]).map((e) => e.uid).join() === "tp:climb-1018,tp:climb-1115,tp:canyon-1024");

console.log(failures ? `\n${failures} 個失敗` : "\n全部通過");
process.exit(failures ? 1 : 0);
