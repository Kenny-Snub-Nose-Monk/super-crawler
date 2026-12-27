package search

// Glance 是結果頁頂端的摘要。全部是算出來的，不是 AI 寫的。
type Glance struct {
	Total        int            `json:"total"`
	English      int            `json:"english"`
	Free         int            `json:"free"`
	UnknownPrice int            `json:"unknown_price"`
	Online       int            `json:"online"`
	TopDistrict  *DistrictCount `json:"top_district"`
	Soonest      *Row           `json:"-"`
}

type DistrictCount struct {
	Name string `json:"name"`
	N    int    `json:"n"`
}

// Summarize 沒有結果時回傳 nil。
func Summarize(rows []Row) *Glance {
	if len(rows) == 0 {
		return nil
	}
	g := &Glance{Total: len(rows)}
	var districts []DistrictCount // 保留出現順序：同票時取先出現的
	at := map[string]int{}
	for i, r := range rows {
		if r.hasTag("lang:en") {
			g.English++
		}
		if r.hasTag("online") {
			g.Online++
		}
		if r.IsFree == nil {
			if r.PriceText == "" {
				g.UnknownPrice++
			}
		} else if *r.IsFree {
			g.Free++
		}
		if r.District != "" {
			j, ok := at[r.District]
			if !ok {
				j = len(districts)
				at[r.District] = j
				districts = append(districts, DistrictCount{Name: r.District})
			}
			districts[j].N++
		}
		// 結果可能依相關度排，「最快開始的」要另外找
		if r.Status == "upcoming" && r.StartsAt != "" && (g.Soonest == nil || r.StartsAt < g.Soonest.StartsAt) {
			g.Soonest = &rows[i]
		}
	}
	for i := range districts {
		if g.TopDistrict == nil || districts[i].N > g.TopDistrict.N {
			g.TopDistrict = &districts[i]
		}
	}
	return g
}
