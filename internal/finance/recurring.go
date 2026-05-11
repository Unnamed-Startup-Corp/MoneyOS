package finance

import (
	"sort"
	"time"

	"moneyos/internal/domain"
)

func DetectRecurringPayments(transactions []domain.Transaction) []domain.RecurringPayment {
	groups := map[string][]domain.Transaction{}
	for _, tx := range transactions {
		if tx.Direction != domain.DirectionExpense && tx.Direction != domain.DirectionInvestment && tx.Direction != domain.DirectionLiabilityPayment {
			continue
		}
		if tx.AmountMinor >= 0 {
			continue
		}
		key := MerchantKey(tx.Merchant) + "|" + tx.Category
		groups[key] = append(groups[key], tx)
	}

	out := []domain.RecurringPayment{}
	for _, items := range groups {
		if len(items) < 2 {
			continue
		}
		sort.Slice(items, func(i, j int) bool { return items[i].Date < items[j].Date })
		if !looksRecurring(items) {
			continue
		}
		total := int64(0)
		for _, tx := range items {
			total += AbsMinor(tx.AmountMinor)
		}
		avg := total / int64(len(items))
		last := items[len(items)-1]
		ids := make([]string, len(items))
		for i, tx := range items {
			ids[i] = tx.ID
		}
		out = append(out, domain.RecurringPayment{
			Merchant:           last.Merchant,
			Category:           last.Category,
			AverageAmountMinor: avg,
			LastAmountMinor:    AbsMinor(last.AmountMinor),
			Currency:           domain.CurrencyINR,
			Frequency:          "monthly",
			Occurrences:        len(items),
			LastSeenDate:       last.Date,
			NextExpectedDate:   nextMonthDate(last.Date),
			TransactionIDs:     ids,
			Confidence:         recurringConfidence(items),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AverageAmountMinor == out[j].AverageAmountMinor {
			return out[i].Merchant < out[j].Merchant
		}
		return out[i].AverageAmountMinor > out[j].AverageAmountMinor
	})
	return out
}

func looksRecurring(items []domain.Transaction) bool {
	if len(items) >= 3 {
		return true
	}
	first, err1 := time.Parse("2006-01-02", items[0].Date)
	second, err2 := time.Parse("2006-01-02", items[1].Date)
	if err1 != nil || err2 != nil {
		return false
	}
	days := int(second.Sub(first).Hours() / 24)
	if days < 25 || days > 35 {
		return false
	}
	a := AbsMinor(items[0].AmountMinor)
	b := AbsMinor(items[1].AmountMinor)
	diff := AbsMinor(a - b)
	return diff <= maxInt64(10000, a/10)
}

func recurringConfidence(items []domain.Transaction) float64 {
	if len(items) >= 4 {
		return 0.92
	}
	if len(items) == 3 {
		return 0.82
	}
	return 0.68
}

func nextMonthDate(date string) string {
	parsed, err := time.Parse("2006-01-02", date)
	if err != nil {
		return ""
	}
	return parsed.AddDate(0, 1, 0).Format("2006-01-02")
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
