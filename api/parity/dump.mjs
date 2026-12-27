// 用網站現在的 JS 跑一批查詢，把結果印成 JSON，給 parity_test.go 逐筆比對。
// 網站改呼叫 API、JS 那份搜尋刪掉之後，這個資料夾就可以一起刪掉。
//
// 用法： node api/parity/dump.mjs > golden.json    （先跑 scripts/export_site_data.py）
import { readFileSync } from "node:fs";
import { normalizeParams, refreshStatus } from "../../site/query.js";
import { parseQuery, searchEvents, searchGuides, buildGuideIndex, glance, withoutChip } from "../../site/lib/search.js";
import { TOPIC_WORDS } from "../../site/lib/topics.js";
import { plain } from "../../site/lib/guides.js";
import { runQuery } from "../../site/views/events.js";

const read = (f) => JSON.parse(readFileSync(new URL(`../../site/data/${f}`, import.meta.url), "utf-8"));
const data = read("events.json"), content = read("content.json");
const index = buildGuideIndex(content.guides, (t) => plain(t, content.tax.facts));

// 固定幾個時間點，跨週日、週六、月底、年底與台北換日
const base = Date.parse(data.latest_crawl);
const NOWS = [new Date(base + 3600e3).toISOString(), new Date(base + 20 * 86400e3).toISOString(),
  "2026-10-18T10:00:00+08:00", "2026-10-17T10:00:00+08:00", "2026-10-31T23:30:00+08:00", "2026-12-31T16:30:00Z"];

const months = ["january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december"];
const topicWords = TOPIC_WORDS.flatMap((t) => t.words);
const taxWords = ["tax", "taxes", "183", "resident", "residency", "refund", "withholding", "withheld", "gold card", "rsu", "esop",
  "stock", "deduction", "deductions", "exemption", "bracket", "brackets", "filing", "file", "return", "amt", "overseas income", "salary",
  "income", "nhi", "departure", "leaving", "稅", "報稅", "退稅", "扣繳", "居留", "金卡", "所得", "申報", "免稅", "扣除"];
const guideWords = ["days", "gold", "deadline", "leave", "overseas", "rent", "children", "kids", "dependents", "penalty", "rate", "rates",
  "freelance", "spouse", "married", "18%", "tax rate for married freelance with kids", "183 departure"];
const when = ["tonight", "today", "tomorrow", "next weekend", "this weekend", "weekend", "next week", "this week", "this month",
  "今晚", "今天", "明天", "下週末", "下周末", "週末", "周末", "下週", "下周", "這週", "本週", "這周", "本周", "這個月", "本月"];
const QUERIES = [...new Set([...topicWords, ...taxWords, ...guideWords, ...when, ...months, ...months.map((m) => `in ${m}`),
  ...topicWords.map((w) => `free english ${w} this weekend`), ...topicWords.map((w) => `${w} in new taipei`),
  "", "   ", "events", "events in Taipei", "free english events this weekend", "jazz tonight", "climbing in new taipei",
  "markets in november", "週末 免費 市集", "週末　免費　市集", "183 days resident", "may i deduct rent", "jazz may 3", "3 may jazz",
  "what's on", "hiking tax", "in-person", "in person english", "offline", "實體 英文", "台北 爵士", "臺北市", "新北", "新北市 登山",
  "taipei city taipei", "english-friendly", "english speaking coffee", "C++ meetup", "(jazz", "a.b*c", "%", "!!!", "？！", "Board Game",
  "BOARD GAME night", "board games free", "startup", "networking startup", "AI", "ai workshop", "café", "CAFÉ", "Da'an", "大安", "信義區",
  "中正", "taiwan", "hiking hiking", "party", "partying", "smart art", "live band", "deliver", "steak", "team tea", "free free", "Free  Jazz ",
  "leaving taiwan tax", "rsu stock options", "refund", "gold card", "special professional", "how do i file my tax return",
  "183 days in may", "🎷 jazz", "🎉", "é", "\u00a0jazz\u00a0", "\ufeffjazz", "language", "lang:en", "online", "accupass"])];

const FILTERS = [{}, { keyword: "jazz" }, { keyword: " English " }, { keyword: "大安" }, { free_only: true }, { signup_open: true },
  { exclude_online: true }, { english: true }, { fresh: true }, { sort: "newest" }, { fresh: true, sort: "newest", english: true },
  { city: "臺北市" }, { city: "新北市", types: ["market", "food"] }, ...data.types.map((t) => ({ types: [t] })),
  { start_after: "2026-10-20" }, { start_before: "2026-11-05" }, { start_after: "2026-10-20", start_before: "2026-11-20", english: true },
  { start_after: "2026-12-01", start_before: "2027-01-31", free_only: true, exclude_online: true }];

const uids = (rows) => rows.map((e) => e.uid);
const out = { nows: [] };
for (const iso of NOWS) {
  const now = new Date(iso), ms = now.getTime();
  // 與 site/app.js 的 load() 同一套規則
  const stale = !data.latest_crawl || ms - Date.parse(data.latest_crawl) > 14 * 86400000;
  const events = refreshStatus(data.events.map((e) => ({ ...e, is_new: stale ? false : e.is_new })), ms);
  const searches = QUERIES.map((q) => {
    const p = parseQuery(q, now);
    const rows = searchEvents(events, p, ms);
    const g = glance(rows);
    return {
      q,
      parsed: { raw: p.raw, when: p.when ? { key: p.when.key, start: p.when.start, end: p.when.end, label: p.when.label } : null,
        free: p.free, english: p.english, in_person: p.inPerson, city: p.city || "", topic: p.topic || "", sub: p.sub || "", tax: p.tax,
        text: p.text, tokens: p.tokens, guide_tokens: p.guideTokens,
        chips: p.chips.map((c) => ({ key: c.key, label: c.label, raw: c.raw, without: withoutChip(p, c.key) })) },
      events: uids(rows),
      glance: g && { total: g.total, english: g.english, free: g.free, unknown_price: g.unknownPrice, online: g.online,
        top_district: g.topDistrict, soonest: g.first ? g.first.uid : "" },
      guides: searchGuides(index, p, p.tax ? 6 : 2).map((r) => ({ slug: r.slug, section_id: r.sectionId, guide_title: r.guideTitle,
        kind: r.kind, heading: r.heading, snippet: r.snippet, faq: Boolean(r.faq) })),
    };
  });
  const lists = FILTERS.map(({ english = false, fresh = false, sort = "soonest", ...raw }) => ({
    filters: { ...raw, english, new: fresh }, sort,
    events: uids(runQuery(events, { params: normalizeParams(raw), english, fresh, sort }, ms)),
  }));
  out.nows.push({ now: iso, searches, lists });
}
process.stdout.write(JSON.stringify(out));
