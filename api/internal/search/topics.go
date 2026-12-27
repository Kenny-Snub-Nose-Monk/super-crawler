package search

import (
	"slices"
	"strings"
)

// 主題 = 幾個活動類型 + 幾個子分類。畫面用的文案與圖示留在網站（site/lib/topics.js）。

type topic struct {
	id, name string
	types    []string
	subs     []sub
}

type sub struct {
	id, name string
	test     func(*Event) bool
}

func anyWord(words ...string) func(*Event) bool {
	return func(e *Event) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(e.blob, w) })
	}
}
func ofType(t string) func(*Event) bool   { return func(e *Event) bool { return e.Type == t } }
func hasTag(tag string) func(*Event) bool { return func(e *Event) bool { return e.hasTag(tag) } }
func either(a, b func(*Event) bool) func(*Event) bool {
	return func(e *Event) bool { return a(e) || b(e) }
}

var topics = []topic{
	{"outdoors", "Outdoors & active", []string{"outdoor_challenge", "sports"}, []sub{
		{"climbing", "Climbing", anyWord("攀岩", "抱石", "climb", "boulder")},
		{"hiking", "Hiking", anyWord("登山", "健行", "古道", "百岳", "縱走", "hiking", "hike", "trail")},
		{"water", "Water", anyWord("潛水", "獨木舟", "溯溪", "溪降", "衝浪", "sup", "kayak", "dive", "canyon")},
		{"fitness", "Running & fitness", either(ofType("sports"), anyWord("路跑", "瑜伽", "run", "yoga"))},
	}},
	{"social", "Language & social", []string{"language_exchange", "social"}, []sub{
		{"exchange", "Language exchange", ofType("language_exchange")},
		{"english", "English-friendly", hasTag("lang:en")},
		{"japanese", "Japanese", hasTag("lang:ja")},
		{"meetups", "Social & networking", ofType("social")},
	}},
	{"music", "Music & nightlife", []string{"music"}, []sub{
		{"live", "Live & indie", anyWord("live", "樂團", "獨立", "band", "gig")},
		{"jazz", "Jazz", anyWord("jazz", "爵士")},
		{"classical", "Classical", anyWord("音樂會", "演奏", "交響", "室內樂", "鋼琴", "recital", "orchestra", "symphony")},
	}},
	{"arts", "Arts & culture", []string{"exhibition", "festival"}, []sub{
		{"exhibitions", "Exhibitions", ofType("exhibition")},
		{"festivals", "Festivals", ofType("festival")},
	}},
	{"markets", "Markets & food", []string{"market", "food"}, []sub{
		{"markets", "Markets", ofType("market")},
		{"food", "Food & drink", ofType("food")},
		{"coffee", "Coffee & tea", anyWord("咖啡", "手沖", "茶", "coffee", "tea", "chai")},
	}},
	{"talks", "Talks & workshops", []string{"talk"}, []sub{
		{"english", "In English", hasTag("lang:en")},
		{"workshops", "Workshops", anyWord("工作坊", "workshop", "手作", "diy", "體驗")},
		{"talks", "Talks & salons", anyWord("講座", "講堂", "沙龍", "論壇", "talk", "seminar", "salon")},
	}},
}

type topicWord struct {
	words      []matcher
	topic, sub string
}

// 搜尋框裡的主題詞 → 主題與子分類。依序比對，第一個命中的算數。
var topicWords = []topicWord{
	{matchers("hiking", "hike", "trail", "登山", "健行", "爬山"), "outdoors", "hiking"},
	{matchers("climbing", "bouldering", "攀岩", "抱石"), "outdoors", "climbing"},
	{matchers("diving", "kayak", "潛水", "溯溪", "獨木舟"), "outdoors", "water"},
	{matchers("outdoor", "outdoors", "戶外"), "outdoors", ""},
	{matchers("running", "yoga", "fitness", "sport", "sports", "運動", "路跑", "瑜伽"), "outdoors", "fitness"},
	{matchers("language exchange", "language", "exchange", "語言交換", "語言交流"), "social", "exchange"},
	{matchers("networking", "social", "meetup", "meet people", "friends", "交朋友", "社交"), "social", ""},
	{matchers("jazz", "爵士"), "music", "jazz"},
	{matchers("concert", "classical", "音樂會"), "music", "classical"},
	{matchers("music", "live", "gig", "band", "音樂", "演唱"), "music", ""},
	{matchers("exhibition", "exhibitions", "museum", "gallery", "art", "展覽", "美術館"), "arts", "exhibitions"},
	{matchers("festival", "festivals", "節慶"), "arts", "festivals"},
	{matchers("market", "markets", "flea", "市集"), "markets", "markets"},
	{matchers("coffee", "tea", "咖啡", "手沖"), "markets", "coffee"},
	{matchers("food", "dinner", "wine", "tasting", "brunch", "美食", "品酒"), "markets", "food"},
	{matchers("workshop", "workshops", "工作坊"), "talks", "workshops"},
	{matchers("talk", "talks", "lecture", "seminar", "講座"), "talks", "talks"},
}

func findTopicWord(q string) (*topicWord, string) {
	for i := range topicWords {
		for _, m := range topicWords[i].words {
			if m.in(q) {
				return &topicWords[i], m.word
			}
		}
	}
	return nil, ""
}

func topicByID(id string) *topic {
	for i := range topics {
		if topics[i].id == id {
			return &topics[i]
		}
	}
	return nil
}

func findSub(topicID, subID string) (*topic, *sub) {
	t := topicByID(topicID)
	if t == nil {
		return nil, nil
	}
	for i := range t.subs {
		if t.subs[i].id == subID {
			return t, &t.subs[i]
		}
	}
	return t, nil
}

func subTest(topicID, subID string) func(*Event) bool {
	if _, s := findSub(topicID, subID); s != nil {
		return s.test
	}
	return nil
}

func topicLabel(topicID, subID string) string {
	t, s := findSub(topicID, subID)
	if s != nil {
		return s.name
	}
	return t.name
}
