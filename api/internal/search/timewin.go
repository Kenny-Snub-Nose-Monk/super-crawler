package search

import (
	"time"
)

// 「今天」「這個週末」一律用台北的日期算，跟伺服器在哪個時區無關。
// 台灣沒有日光節約時間，固定 +08:00，不需要時區資料庫。
var taipei = time.FixedZone("Asia/Taipei", 8*3600)

// Window 是一段開始時間的範圍，Start / End 是帶時區的 ISO 8601。
type Window struct {
	Key   string `json:"key"`
	Start string `json:"start"`
	End   string `json:"end"`
	Label string `json:"label"`
}

func dayStart(d time.Time) string { return d.Format("2006-01-02") + "T00:00:00+08:00" }
func dayEnd(d time.Time) string   { return d.Format("2006-01-02") + "T23:59:59+08:00" }

func taipeiDay(now time.Time) time.Time {
	y, m, d := now.In(taipei).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, taipei)
}

func windowFor(key string, now time.Time) Window {
	today := taipeiDay(now)
	wd := int(today.Weekday()) // 0 = 週日
	add := func(d time.Time, n int) time.Time { return d.AddDate(0, 0, n) }

	// 這個週末：週一到週五 → 接下來的週六日；週六 → 今明兩天；週日 → 今天
	sat := add(today, 6-wd)
	thisSunday := add(today, 7-wd)
	weekendStart := sat
	if wd == 0 {
		sat, thisSunday, weekendStart = add(today, -1), today, today
	}
	nextMonday := add(thisSunday, 1)
	span := func(from, to time.Time, label string) Window {
		return Window{Key: key, Start: dayStart(from), End: dayEnd(to), Label: label}
	}
	switch key {
	case "today":
		return span(today, today, "Today")
	case "tonight":
		w := span(today, today, "Tonight")
		w.Start = today.Format("2006-01-02") + "T17:00:00+08:00"
		return w
	case "tomorrow":
		return span(add(today, 1), add(today, 1), "Tomorrow")
	case "weekend":
		return span(weekendStart, add(sat, 1), "This weekend")
	case "nextWeekend":
		return span(add(sat, 7), add(sat, 8), "Next weekend")
	case "week":
		return span(today, thisSunday, "This week")
	case "nextWeek":
		return span(nextMonday, add(nextMonday, 6), "Next week")
	case "month":
		return span(today, time.Date(today.Year(), today.Month()+1, 0, 0, 0, 0, 0, taipei), "This month")
	}
	panic("search: unknown window " + key)
}

// monthWindow：月份 → 那個月（今年或明年，取還沒過完的那一個）的時間窗。
func monthWindow(month time.Month, key string, now time.Time) Window {
	today := taipeiDay(now)
	y := today.Year()
	if month < today.Month() {
		y++
	}
	start := time.Date(y, month, 1, 0, 0, 0, 0, taipei)
	if month == today.Month() {
		start = today
	}
	return Window{Key: key, Start: dayStart(start), End: dayEnd(time.Date(y, month+1, 0, 0, 0, 0, 0, taipei)), Label: month.String()}
}
