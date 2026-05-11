package finance

import (
	"sort"

	"moneyos/internal/domain"
)

func DetectUnusualExpenses(transactions []domain.Transaction, month string) []domain.UnusualExpense {
	baselines := map[string][]int64{}
	for _, tx := range transactions {
		if tx.Month == month || tx.Direction != domain.DirectionExpense || tx.AmountMinor >= 0 {
			continue
		}
		baselines[tx.Category] = append(baselines[tx.Category], AbsMinor(tx.AmountMinor))
	}

	out := []domain.UnusualExpense{}
	for _, tx := range transactions {
		if tx.Month != month || tx.Direction != domain.DirectionExpense || tx.AmountMinor >= 0 {
			continue
		}
		history := baselines[tx.Category]
		if len(history) == 0 {
			continue
		}
		baseline := median(history)
		amount := AbsMinor(tx.AmountMinor)
		if baseline == 0 || amount < baseline*2 || amount < 500000 {
			continue
		}
		out = append(out, domain.UnusualExpense{
			TransactionID:       tx.ID,
			Date:                tx.Date,
			Merchant:            tx.Merchant,
			Category:            tx.Category,
			AmountMinor:         amount,
			BaselineAmountMinor: baseline,
			Reason:              "more than 2x your historical category baseline",
			Confidence:          0.74,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AmountMinor > out[j].AmountMinor })
	if len(out) > 10 {
		return out[:10]
	}
	return out
}

func median(values []int64) int64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int64{}, values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}
