package finance

import (
	"strings"
	"time"
)

var dateLayouts = []string{
	"2006-01-02",
	"02-01-2006",
	"2-1-2006",
	"02/01/2006",
	"2/1/2006",
	"02 Jan 2006",
	"2 Jan 2006",
	"02-Jan-2006",
	"2-Jan-2006",
	"Jan 02, 2006",
	"02/01/06",
	"2/1/06",
}

func NormalizeDate(raw string) (string, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", false
	}
	value = strings.ReplaceAll(value, ".", "-")
	for _, layout := range dateLayouts {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed.Format("2006-01-02"), true
		}
	}
	return "", false
}

func MonthOf(date string) string {
	if len(date) >= 7 {
		if _, ok := NormalizeDate(date); ok && strings.Count(date[:7], "-") == 1 {
			return date[:7]
		}
	}
	if normalized, ok := NormalizeDate(date); ok {
		return normalized[:7]
	}
	return ""
}

func CurrentMonth() string {
	return time.Now().Format("2006-01")
}

func AddMonths(month string, delta int) string {
	parsed, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return parsed.AddDate(0, delta, 0).Format("2006-01")
}

func MonthRange(endMonth string, months int) []string {
	if months <= 0 {
		return nil
	}
	out := make([]string, 0, months)
	start := AddMonths(endMonth, -(months - 1))
	for i := 0; i < months; i++ {
		out = append(out, AddMonths(start, i))
	}
	return out
}
