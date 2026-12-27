package search

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Chip 是解析出的一個條件，給畫面顯示「我們怎麼理解這句話」。
type Chip struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Raw     string `json:"raw"`     // 在原句裡對應的字
	Without string `json:"without"` // 拿掉這個條件之後的查詢字串
}

// Parsed 是一句話解析後的結果。沒有模型，全部是規則。
type Parsed struct {
	Raw         string   `json:"raw"`
	Chips       []Chip   `json:"chips"`
	When        *Window  `json:"when"`
	Free        bool     `json:"free"`
	English     bool     `json:"english"`
	InPerson    bool     `json:"in_person"`
	City        string   `json:"city"`
	Topic       string   `json:"topic"`
	Sub         string   `json:"sub"`
	Tax         bool     `json:"tax"`
	Text        string   `json:"text"`   // 拿掉條件之後剩下的字
	Tokens      []string `json:"tokens"` // 剩下的字去掉停用字，拿去比對活動
	GuideTokens []string `json:"guide_tokens"`
}

type whenWord struct {
	rx  *regexp.Regexp
	key string
}

var (
	whenWords = []whenWord{
		{regexp.MustCompile(`\b(tonight)\b|今晚`), "tonight"},
		{regexp.MustCompile(`\b(today)\b|今天`), "today"},
		{regexp.MustCompile(`\b(tomorrow)\b|明天`), "tomorrow"},
		{regexp.MustCompile(`\bnext weekend\b|下週末|下周末`), "nextWeekend"},
		{regexp.MustCompile(`\b(this )?weekend\b|週末|周末`), "weekend"},
		{regexp.MustCompile(`\bnext week\b|下週|下周`), "nextWeek"},
		{regexp.MustCompile(`\bthis week\b|這週|本週|這周|本周`), "week"},
		{regexp.MustCompile(`\bthis month\b|這個月|本月`), "month"},
	}
	// 「may」也是助動詞（may I deduct rent?）：只有「in may」或接著日期時才當月份
	monthRx = regexp.MustCompile(`\b(in )?(january|february|march|april|june|july|august|september|october|november|december)\b|\bin may\b|\bmay \d{1,2}\b|\b\d{1,2} may\b`)

	freeRx      = regexp.MustCompile(`\bfree\b|免費`)
	englishRx   = regexp.MustCompile(`\benglish(-| )?(friendly|speaking)?\b|英文|英語`)
	inPersonRx  = regexp.MustCompile(`\bin[- ]person\b|\boffline\b|實體`)
	newTaipeiRx = regexp.MustCompile(`\bnew taipei( city)?\b|新北市?`)
	taipeiRx    = regexp.MustCompile(`\btaipei( city)?\b|臺北市|台北市|台北|臺北`)
	punctRx     = regexp.MustCompile(`[?!.,，。？！]`)

	stopWords = wordSet(`events event in at the a an for and with near things thing to do what whats what's
		where how is are i my me find show any some of on about can should does need 活動 的 有 什麼 哪裡 嗎 please taiwan`)

	taxWords = matchers("tax", "taxes", "183", "resident", "residency", "refund", "withholding", "withheld",
		"gold card", "rsu", "esop", "stock", "deduction", "deductions", "exemption", "bracket", "brackets",
		"filing", "file", "return", "amt", "overseas income", "salary", "income", "nhi", "departure", "leaving",
		"稅", "報稅", "退稅", "扣繳", "居留", "金卡", "所得", "申報", "免稅", "扣除")
)

// matcher 比對一個詞：英文要整個字，中文只要出現。
type matcher struct {
	word string
	rx   *regexp.Regexp
}

func (m matcher) in(q string) bool {
	if m.rx != nil {
		return m.rx.MatchString(q)
	}
	return strings.Contains(q, m.word)
}

var asciiWord = regexp.MustCompile(`^[a-z0-9 ]+$`)

func matchers(words ...string) []matcher {
	out := make([]matcher, len(words))
	for i, w := range words {
		out[i].word = w
		if asciiWord.MatchString(w) {
			out[i].rx = regexp.MustCompile(`\b` + w + `\b`)
		}
	}
	return out
}

func wordSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

// Parse 把搜尋字串解析成條件。
func Parse(raw string, now time.Time) Parsed {
	out := Parsed{Raw: trim(raw), Chips: []Chip{}}
	q := " " + trim(strings.ToLower(raw)) + " "

	// 每個條件都記下它在原句裡的字，移除時從原句拿掉那幾個字
	take := func(rx *regexp.Regexp, key, label string) bool {
		at := rx.FindStringIndex(q)
		if at == nil {
			return false
		}
		out.addChip(key, label, trim(q[at[0]:at[1]]))
		q = q[:at[0]] + " " + q[at[1]:]
		return true
	}

	for _, w := range whenWords {
		win := windowFor(w.key, now)
		if take(w.rx, "when", win.Label) {
			out.When = &win
			break
		}
	}
	if out.When == nil {
		if m := monthRx.FindString(q); m != "" {
			for month := time.January; month <= time.December; month++ {
				name := strings.ToLower(month.String())
				if strings.Contains(m, name) {
					win := monthWindow(month, "month:"+name, now)
					out.When = &win
					take(monthRx, "when", win.Label)
					break
				}
			}
		}
	}
	out.Free = take(freeRx, "free", "Free")
	out.English = take(englishRx, "english", "English-friendly")
	out.InPerson = take(inPersonRx, "inPerson", "In person")
	if take(newTaipeiRx, "city", "New Taipei") {
		out.City = "新北市"
	} else {
		// 「Taipei」多半只是語氣（events in Taipei），不當成「排除新北」，只拿掉這個字
		q = taipeiRx.ReplaceAllString(q, " ")
	}

	out.Tax = slices.ContainsFunc(taxWords, func(m matcher) bool { return m.in(q) })
	if !out.Tax {
		if tw, hit := findTopicWord(q); tw != nil {
			out.Topic, out.Sub = tw.topic, tw.sub
			out.addChip("topic", topicLabel(tw.topic, tw.sub), hit)
			q = strings.Replace(q, hit, " ", 1)
		}
	}

	words := fields(punctRx.ReplaceAllString(q, " "))
	out.Text = strings.Join(words, " ")
	out.Tokens = dropStopWords(words)
	out.GuideTokens = dropStopWords(fields(punctRx.ReplaceAllString(strings.ToLower(raw), " ")))
	return out
}

func (p *Parsed) addChip(key, label, raw string) {
	p.Chips = append(p.Chips, Chip{Key: key, Label: label, Raw: raw, Without: without(p.Raw, raw)})
}

// without 從原句拿掉條件對應的字。用 rune 比對，大小寫轉換後位置才不會跑掉。
func without(raw, chip string) string {
	orig, needle := []rune(raw), []rune(chip)
	if len(needle) == 0 {
		return raw
	}
	lower := make([]rune, len(orig))
	for i, r := range orig {
		lower[i] = unicode.ToLower(r)
	}
	for i := 0; i+len(needle) <= len(lower); i++ {
		if slices.Equal(lower[i:i+len(needle)], needle) {
			rest := string(orig[:i]) + " " + string(orig[i+len(needle):])
			return strings.Join(fields(rest), " ")
		}
	}
	return strings.Join(fields(raw), " ")
}

func dropStopWords(words []string) []string {
	out := []string{}
	for _, w := range words {
		if !stopWords[w] {
			out = append(out, w)
		}
	}
	return out
}

// 空白的定義跟 JS 的 \s 一致：包含全形空白與 BOM，不含 U+0085。
func isSpace(r rune) bool {
	return r == '\ufeff' || (r != '\u0085' && unicode.IsSpace(r))
}
func trim(s string) string     { return strings.TrimFunc(s, isSpace) }
func fields(s string) []string { return strings.FieldsFunc(s, isSpace) }

// Params 把解析結果轉成共用查詢的條件。
func (p Parsed) Params() Params {
	out := Params{FreeOnly: p.Free, ExcludeOnline: p.InPerson, City: p.City}
	if p.When != nil {
		out.StartAfter, out.StartBefore = p.When.Start, p.When.End
	}
	if p.English {
		out.Tags = []string{"lang:en"}
	}
	if t := topicByID(p.Topic); t != nil {
		out.Types = t.types
	}
	return out
}

// Events 依解析結果找活動。剩下的字全部都要出現；標題命中的排前面。
func Events(rows []Row, p Parsed, now time.Time) []Row {
	rows = Query(rows, p.Params(), now)
	if test := subTest(p.Topic, p.Sub); test != nil {
		rows = slices.DeleteFunc(rows, func(r Row) bool { return !test(r.Event) })
	}
	if len(p.Tokens) == 0 {
		return rows
	}
	inTitle, elsewhere := []Row{}, []Row{}
	for _, r := range rows {
		if slices.ContainsFunc(p.Tokens, func(t string) bool { return !strings.Contains(r.blobAddr, t) }) {
			continue
		}
		if slices.ContainsFunc(p.Tokens, func(t string) bool { return strings.Contains(r.titleLower, t) }) {
			inTitle = append(inTitle, r)
		} else {
			elsewhere = append(elsewhere, r)
		}
	}
	return append(inTitle, elsewhere...)
}
