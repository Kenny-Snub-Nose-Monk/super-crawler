package search

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// Content 是匯出的 content.json 裡，搜尋用得到的部分。
type Content struct {
	Guides []Guide `json:"guides"`
	Tax    struct {
		Facts map[string]Fact `json:"facts"`
	} `json:"tax"`
}

type Fact struct {
	Display string `json:"display"`
}

type Guide struct {
	Slug     string    `json:"slug"`
	Kind     string    `json:"kind"`
	Title    string    `json:"title"`
	Keywords texts     `json:"keywords"`
	Sections []section `json:"sections"`
}

type section struct {
	ID       string  `json:"id"`
	Heading  string  `json:"heading"`
	Keywords texts   `json:"keywords"`
	Blocks   []block `json:"blocks"`
}

type block struct {
	P     string `json:"p"`
	List  texts  `json:"list"`
	Steps []struct {
		Title string `json:"title"`
		Text  string `json:"text"`
	} `json:"steps"`
	Callout *struct {
		Title string `json:"title"`
		Text  string `json:"text"`
	} `json:"callout"`
	Table *struct {
		Head texts   `json:"head"`
		Rows []texts `json:"rows"`
	} `json:"table"`
	Stats []struct {
		Label string `json:"label"`
		Value text   `json:"value"`
	} `json:"stats"`
	FAQ []struct {
		Q string `json:"q"`
		A string `json:"a"`
	} `json:"faq"`
}

// text 是內容檔裡的一段文字。YAML 沒加引號的數字（keywords: [183]）匯出後是 JSON 數字，
// 照樣當文字讀。
type text string

func (t *text) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, (*string)(t))
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*t = text(n)
	return nil
}

type texts []string

func (ts *texts) UnmarshalJSON(b []byte) error {
	var items []text
	if err := json.Unmarshal(b, &items); err != nil {
		return err
	}
	for _, s := range items {
		*ts = append(*ts, string(s))
	}
	return nil
}

// GuideEntry 是指南的一節，或一題 FAQ。
type GuideEntry struct {
	Slug, SectionID, GuideTitle, Kind, Heading, Text string
	FAQ                                              bool

	headLower, titleLower, textLower, keywords string
}

// GuideHit 是一筆指南搜尋結果。
type GuideHit struct {
	Slug       string  `json:"slug"`
	SectionID  string  `json:"section_id"`
	GuideTitle string  `json:"guide_title"`
	Kind       string  `json:"kind"`
	Heading    string  `json:"heading"`
	Snippet    string  `json:"snippet"`
	FAQ        bool    `json:"faq"`
	Score      float64 `json:"-"`
}

// ParseGuides 讀 content.json，展開成可搜尋的條目。
func ParseGuides(b []byte) ([]GuideEntry, error) {
	var c Content
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	plain := func(s string) string { return plainText(s, c.Tax.Facts) }
	var out []GuideEntry
	add := func(g Guide, sec section, heading, text string, keywords []string, faq bool) {
		out = append(out, GuideEntry{
			Slug: g.Slug, SectionID: sec.ID, GuideTitle: g.Title, Kind: g.Kind, Heading: heading, Text: text, FAQ: faq,
			headLower: strings.ToLower(heading), titleLower: strings.ToLower(g.Title),
			textLower: strings.ToLower(text), keywords: strings.ToLower(strings.Join(keywords, " ")),
		})
	}
	for _, g := range c.Guides {
		for _, sec := range g.Sections {
			var body []string
			for _, b := range sec.Blocks {
				if b.FAQ != nil {
					for _, item := range b.FAQ {
						add(g, sec, item.Q, plain(item.A), g.Keywords, true)
					}
					continue
				}
				body = append(body, blockText(b, plain))
			}
			add(g, sec, sec.Heading, strings.Join(body, " "), slices.Concat(g.Keywords, sec.Keywords), false)
		}
	}
	return out, nil
}

func blockText(b block, plain func(string) string) string {
	var parts []string
	switch {
	case b.P != "":
		return plain(b.P)
	case b.List != nil:
		for _, s := range b.List {
			parts = append(parts, plain(s))
		}
	case b.Steps != nil:
		for _, s := range b.Steps {
			parts = append(parts, s.Title+". "+plain(s.Text))
		}
	case b.Callout != nil:
		return b.Callout.Title + " " + plain(b.Callout.Text)
	case b.Table != nil:
		for _, s := range append(b.Table.Head[:len(b.Table.Head):len(b.Table.Head)], slices.Concat(b.Table.Rows...)...) {
			parts = append(parts, plain(s))
		}
	case b.Stats != nil:
		for _, s := range b.Stats {
			parts = append(parts, s.Label+" "+plain(string(s.Value)))
		}
	}
	return strings.Join(parts, " ")
}

var (
	inlineRx = regexp.MustCompile("\\*\\*[^*]+\\*\\*|\\[\\[guide:[a-z0-9-]+(?:\\|[^\\]]*)?\\]\\]|\\[[^\\]]+\\]\\([^)\\s]+\\)|\\{\\{fact:[a-z0-9_]+\\}\\}|`[^`]+`")
	linkRx   = regexp.MustCompile(`^\[([^\]]+)\]\(([^)]+)\)$`)
)

// plainText 把指南的行內語法（粗體、連結、{{fact:id}}…）轉成純文字。
func plainText(text string, facts map[string]Fact) string {
	out := inlineRx.ReplaceAllStringFunc(text, func(tok string) string {
		switch {
		case strings.HasPrefix(tok, "**"):
			return plainText(tok[2:len(tok)-2], facts) // 粗體裡可能包著 {{fact:…}}
		case strings.HasPrefix(tok, "`"):
			return tok[1 : len(tok)-1]
		case strings.HasPrefix(tok, "{{fact:"):
			if f, ok := facts[tok[7:len(tok)-2]]; ok {
				return f.Display
			}
			return "—"
		case strings.HasPrefix(tok, "[[guide:"):
			slug, label, _ := strings.Cut(tok[8:len(tok)-2], "|")
			if label != "" {
				return label
			}
			return slug
		}
		if m := linkRx.FindStringSubmatch(tok); m != nil {
			return plainText(m[1], facts)
		}
		return tok
	})
	return strings.Join(fields(out), " ")
}

var synonyms = []struct {
	key   string
	words []string
}{
	{"183", []string{"183", "resident", "residency", "days"}},
	{"resident", []string{"resident", "residency", "183"}},
	{"residency", []string{"residency", "resident", "183", "days"}},
	{"days", []string{"days", "183", "arrival", "departure"}},
	{"refund", []string{"refund", "refunds", "退稅"}},
	{"gold card", []string{"gold card", "special professional", "就業金卡", "incentive"}},
	{"gold", []string{"gold card"}},
	{"rsu", []string{"rsu", "stock", "shares", "equity", "esop"}},
	{"esop", []string{"esop", "stock", "shares", "rsu"}},
	{"stock", []string{"stock", "shares", "rsu"}},
	{"withholding", []string{"withholding", "withheld", "18%", "6%", "扣繳"}},
	{"withheld", []string{"withheld", "withholding"}},
	{"deadline", []string{"deadline", "filing period", "may", "june"}},
	{"file", []string{"file", "filing", "return"}},
	{"filing", []string{"filing", "file", "return"}},
	{"leave", []string{"leave", "leaving", "departure", "離境"}},
	{"leaving", []string{"leaving", "departure", "leave"}},
	{"overseas", []string{"overseas", "foreign income", "basic income", "amt"}},
	{"amt", []string{"basic income tax", "amt", "minimum tax"}},
	{"rent", []string{"rent", "rental"}},
	{"children", []string{"children", "child", "dependent", "dependents"}},
	{"kids", []string{"children", "child", "dependent"}},
	{"dependents", []string{"dependent", "dependents", "exemption"}},
	{"penalty", []string{"penalty", "penalties", "late", "fine"}},
	{"rate", []string{"rate", "rates", "bracket", "progressive"}},
	{"rates", []string{"rate", "rates", "bracket"}},
	{"bracket", []string{"bracket", "brackets", "rate", "progressive"}},
	{"freelance", []string{"professional fees", "freelance", "contractor"}},
	{"spouse", []string{"spouse", "married", "joint"}},
	{"married", []string{"married", "spouse", "joint"}},
	{"salary", []string{"salary", "wage"}},
	{"報稅", []string{"file", "filing", "報稅", "申報"}},
	{"退稅", []string{"refund", "退稅"}},
	{"金卡", []string{"gold card", "就業金卡"}},
	{"扣繳", []string{"withholding", "扣繳"}},
}

func expandTokens(tokens []string) []string {
	var out []string
	add := func(words ...string) {
		for _, w := range words {
			if !slices.Contains(out, w) {
				out = append(out, w)
			}
		}
	}
	joined := strings.Join(tokens, " ")
	for _, s := range synonyms {
		if strings.Contains(s.key, " ") && strings.Contains(joined, s.key) || slices.Contains(tokens, s.key) {
			add(s.words...)
		}
	}
	add(tokens...)
	return out
}

// Guides 找指南段落，依分數排序，最多回傳 limit 筆。
func Guides(index []GuideEntry, p Parsed, limit int) []GuideHit {
	base := p.GuideTokens
	if len(base) == 0 {
		base = p.Tokens
	}
	tokens := expandTokens(base)
	hits := []GuideHit{}
	if len(tokens) == 0 {
		return hits
	}
	for _, e := range index {
		score, matched := 0.0, 0
		for _, t := range tokens {
			s := float64(count(e.headLower, t)*4+count(e.keywords, t)*2+count(e.textLower, t)) + float64(count(e.titleLower, t))*1.5
			if s > 0 {
				matched++
			}
			score += s
		}
		if score == 0 {
			continue
		}
		// 命中的字越多樣越好：「183 departure」兩個都命中，勝過只命中 183 三次
		score *= 1 + float64(matched)/float64(len(tokens))
		if e.FAQ {
			score *= 1.1
		}
		hits = append(hits, GuideHit{Slug: e.Slug, SectionID: e.SectionID, GuideTitle: e.GuideTitle, Kind: e.Kind,
			Heading: e.Heading, FAQ: e.FAQ, Score: score, Snippet: snippet(e.Text, tokens)})
	}
	slices.SortStableFunc(hits, func(a, b GuideHit) int {
		switch {
		case a.Score > b.Score:
			return -1
		case a.Score < b.Score:
			return 1
		}
		return 0
	})
	// 同一節只留最好的一筆；FAQ 每題各算一筆
	seen := map[string]bool{}
	hits = slices.DeleteFunc(hits, func(h GuideHit) bool {
		k := h.Slug + "#" + h.SectionID + "#"
		if h.FAQ {
			k += h.Heading
		}
		dup := seen[k]
		seen[k] = true
		return dup
	})
	return hits[:min(limit, len(hits))]
}

// count 數出現幾次，最多算三次。
func count(hay, needle string) int {
	if needle == "" {
		return 0
	}
	return min(strings.Count(hay, needle), 3)
}

func snippet(text string, tokens []string) string {
	const radius = 110
	runes := []rune(text)
	lower := strings.ToLower(text)
	at := -1
	for _, t := range tokens {
		if i := strings.Index(lower, t); i != -1 && (at == -1 || i < at) {
			at = i
		}
	}
	if at == -1 {
		if len(runes) <= radius*2 {
			return text
		}
		return string(runes[:radius*2]) + "…"
	}
	at = len([]rune(lower[:at]))
	start, end := max(0, at-radius), min(len(runes), at+radius)
	out := trim(string(runes[start:end]))
	if start > 0 {
		out = "…" + out
	}
	if end < len(runes) {
		out += "…"
	}
	return out
}
