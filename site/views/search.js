// 搜尋結果：一個搜尋框，同時找活動與指南。
// 頂端顯示「我們怎麼理解這句話」（可移除的標籤）與一段計算出來的摘要 —— 不是 AI 寫的，
// 所以標題寫「At a glance」，不寫「AI summary」。

import { h, icon } from "../lib/dom.js";
import { parseQuery, searchEvents, searchGuides, glance, withoutChip } from "../lib/search.js";
import { plural, formatWhen, DISTRICT_EN } from "../lib/format.js";
import { agenda, emptyState } from "./components.js";

/** 切成 [文字, 有沒有命中]。相鄰的關鍵字連成一段：搜「183 days」要標出整個「183 days」，
 *  分成兩塊看起來像只比對到一部分 */
export function markParts(text, tokens) {
  const words = (tokens || []).filter(Boolean).map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  if (!words.length) return [[text, false]];
  const one = `(?:${words.sort((a, b) => b.length - a.length).join("|")})`;
  return text.split(new RegExp(`(${one}(?:[\\s-]+${one})*)`, "ig"))
    .map((part, i) => [part, i % 2 === 1]).filter(([part]) => part);
}

function highlight(text, tokens) {
  const frag = document.createDocumentFragment();
  for (const [part, hit] of markParts(text, tokens)) frag.append(hit ? h("mark", null, part) : part);
  return frag;
}

/** 同一篇指南命中好幾段時收成一筆，段落列在文章標題下面；順序照最相關的那一段 */
export function groupByGuide(answers) {
  const bySlug = new Map();
  for (const a of answers) {
    if (!bySlug.has(a.slug)) bySlug.set(a.slug, { slug: a.slug, title: a.guideTitle, sections: [] });
    bySlug.get(a.slug).sections.push(a);
  }
  return [...bySlug.values()];
}

/** 結果照日期排，由近到遠；進行中的放最後，跟活動頁一樣 */
export function byDate(events) {
  const key = (e) => `${e.status === "ongoing" ? 1 : 0}${e.starts_at || "9999"}`;
  return [...events].sort((a, b) => (key(a) < key(b) ? -1 : key(a) > key(b) ? 1 : 0));
}

export function render({ params, state, fromAgent }) {
  const q = params.get("q") || "";
  const scope = params.get("scope") || "all";
  const parsed = parseQuery(q);
  const found = q ? searchEvents(state.events, parsed) : [];
  // 摘要的「Most are in Zhongzheng」點下去就只看那一區
  const district = params.get("district") || "";
  const events = district ? found.filter((e) => e.district === district) : found;
  // 稅務問題：指南是答案，排在前面、多給幾筆；找活動時指南只當補充
  const answers = q ? searchGuides(state.guideIndex, parsed, parsed.tax ? 6 : 2) : [];
  const guides = groupByGuide(answers);
  // 只問活動（有主題、日期、免費……這些條件，又不是稅務問題）而且找得到活動時，
  // 「All」不夾帶指南；要看的話 Guides 分頁還在
  const eventsOnly = !parsed.tax && parsed.chips.length > 0 && events.length > 0;
  const shownGuides = eventsOnly ? [] : guides;

  const input = h("input", { type: "search", value: q, placeholder: "Try “free english this weekend” or “183 days”", "aria-label": "Search", enterkeyhint: "search" });
  const form = h("form", { class: "searchbar", role: "search" }, icon("search"), input, h("button", { type: "submit" }, "Search"));
  form.addEventListener("submit", (e) => {
    e.preventDefault();
    window.site.navigate("/search", { q: input.value.trim() });
  });

  // 「我們怎麼理解這句話」每次都顯示，不管有沒有解析出條件 —— 不然「hiking」有一列、
  // 「tax」沒有，看起來像兩種不同的頁面。稅務問題本身也是一種理解（會把指南排前面），
  // 所以給一個不能移除的標籤；剩下拿去比對的字用引號列在後面。
  const interpreted = q ? h("div", { class: "interpreted" }, "Searching for",
    parsed.tax ? h("span", { class: "chip on", title: "Tax questions show guide answers first" }, "Tax question") : null,
    parsed.chips.map((c) => h("a", { class: "chip on", href: `#/search?q=${encodeURIComponent(withoutChip(parsed, c.key))}`, title: "Remove" }, c.label, h("span", { class: "x", "aria-hidden": "true" }, " ×"))),
    district ? h("a", { class: "chip on", href: `#/search?q=${encodeURIComponent(q)}`, title: "Remove" }, DISTRICT_EN[district] || district, h("span", { class: "x", "aria-hidden": "true" }, " ×")) : null,
    parsed.text ? h("span", null, `${parsed.tax || parsed.chips.length ? "+ " : ""}“${parsed.text}”`) : null) : null;

  const head = h("header", { class: "wrap search-head" },
    h("h1", null, q ? h("span", null, "Results for ", h("span", { class: "q-term" }, `“${q}”`)) : "Search events and guides"),
    form,
    interpreted);

  if (!q) {
    return {
      title: "Search",
      node: h("div", null, head, h("div", { class: "wrap section" },
        h("p", { class: "body-text" }, "Search understands dates (tonight, this weekend, November), “free”, “English”, neighbourhoods and topics, and tax questions too."),
        h("h2", { class: "sub-h" }, "Try"),
        h("div", { class: "hints" }, ["this weekend english", "free markets", "climbing", "jazz tonight", "183 days", "rsu stock options", "leaving taiwan tax", "refund"].map((s) =>
          h("a", { class: "hint", href: `#/search?q=${encodeURIComponent(s)}` }, s))))),
      after: () => input.focus(),
    };
  }

  // 一眼看完：有結果就一定有一行標題，依下面區塊的順序數出找到什麼
  // （之前只有找到活動才有標題，稅務問題只剩一個孤零零的項目符號）
  const g = glance(events);
  const eventBits = [];
  if (g) {
    eventBits.push(`${plural(g.total, "event")}${parsed.when ? ` ${parsed.when.label.toLowerCase()}` : ""}`);
    if (g.english) eventBits.push(`${g.english} English-friendly`);
    if (g.free) eventBits.push(`${g.free} free`);
    if (g.online) eventBits.push(`${g.online} online`);
  } else {
    eventBits.push("no events");
  }
  const guideBit = shownGuides.length ? plural(shownGuides.length, "guide") : null;
  const summaryBits = (parsed.tax ? [guideBit || "no guides", ...eventBits] : [...eventBits, guideBit]).filter(Boolean);
  const summaryLine = summaryBits.join(" · ").replace(/^n/, "N") + ".";
  const top = shownGuides.length ? answers[0] : null;
  const glanceItems = [
    g && g.first ? h("li", null, "Soonest: ", h("a", { href: `#/event/${encodeURIComponent(g.first.uid)}` }, g.first.title_en || g.first.title), ` — ${formatWhen(g.first).line}`) : null,
    g && g.topDistrict && g.topDistrict.n >= 2 && !district ? h("li", null, "Most are in ",
      h("a", { href: `#/search?q=${encodeURIComponent(q)}&district=${encodeURIComponent(g.topDistrict.name)}` }, `${DISTRICT_EN[g.topDistrict.name] || g.topDistrict.name} (${g.topDistrict.n})`)) : null,
    top ? h("li", null, "Best guide match: ", h("a", { href: `#/guide/${top.slug}?s=${top.sectionId}` }, `${top.guideTitle} — ${top.heading}`)) : null,
  ].filter(Boolean);
  // 稅務問題指南排前面，「最佳指南」也放第一個
  if (parsed.tax && top) glanceItems.unshift(glanceItems.pop());
  const glanceBox = (g || shownGuides.length) ? h("section", { class: "summary" },
    h("div", null,
      h("h2", { class: "summary-line" }, summaryLine),
      glanceItems.length ? h("ul", null, glanceItems) : null)) : null;

  const tabs = h("nav", { class: "tabs", "aria-label": "Result type" },
    [["all", "All", events.length + shownGuides.length], ["events", "Events", events.length], ["guides", "Guides", guides.length]].map(([id, label, n]) =>
      h("a", { class: "tab", href: `#/search?q=${encodeURIComponent(q)}${id === "all" ? "" : `&scope=${id}`}`, "aria-current": String(scope === id) }, label, h("span", { class: "n" }, String(n)))));

  const words = parsed.tokens.length ? parsed.tokens : parsed.guideTokens;
  const listed = scope === "guides" ? guides : shownGuides;
  const guideList = listed.length ? h("section", { class: "result-block" },
    h("h2", { class: "sub-h" }, "From the guides"),
    h("div", { class: "answers" }, listed.map((g) => h("article", { class: "answer" },
      h("h3", null, h("a", { href: `#/guide/${g.slug}` }, g.title)),
      h("ul", null, g.sections.map((a) => h("li", null,
        h("a", { href: `#/guide/${a.slug}?s=${a.sectionId}` }, a.heading),
        h("p", null, highlight(a.snippet, words))))))))) : null;

  const eventList = events.length ? h("section", { class: "result-block" },
    h("h2", { class: "sub-h" }, plural(events.length, "event")),
    // 不管有沒有關鍵字都照日期分組，每個月都有月份標題
    agenda(byDate(events), { pageSize: 25 }))
    : scope === "events" || (!parsed.tax && scope !== "guides") ? emptyState("No events match. Try removing a filter above.") : null;

  const sections = parsed.tax ? [guideList, eventList] : [eventList, guideList];
  const body = h("div", { class: "wrap" },
    fromAgent ? h("p", { class: "agent-banner" }, "Searched by your AI assistant") : null,
    glanceBox, tabs,
    sections.filter((sec) => sec && (scope === "all" || (scope === "events" ? sec === eventList : sec === guideList))),
    scope === "guides" && !guides.length ? emptyState("No guide covers this yet.") : null);

  return { title: `“${q}”`, node: h("div", null, head, body) };
}
