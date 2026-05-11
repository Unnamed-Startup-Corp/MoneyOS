package analytics

import (
	"context"
	"sort"

	"moneyos/internal/domain"
	"moneyos/internal/finance"
	"moneyos/internal/store"
)

type Service struct {
	Store store.Store
}

func (s Service) Dashboard(ctx context.Context, month string) (domain.Dashboard, error) {
	if month == "" {
		month = finance.CurrentMonth()
	}
	transactions, err := s.Store.ListTransactions(ctx)
	if err != nil {
		return domain.Dashboard{}, err
	}
	holdings, err := s.Store.ListHoldings(ctx)
	if err != nil {
		return domain.Dashboard{}, err
	}
	liabilities, err := s.Store.ListLiabilities(ctx)
	if err != nil {
		return domain.Dashboard{}, err
	}
	accounts, err := s.Store.ListAccounts(ctx)
	if err != nil {
		return domain.Dashboard{}, err
	}

	dashboard := domain.Dashboard{
		Month:               month,
		GeneratedAt:         domain.NowString(),
		MonthlyCashflow:     CashflowForMonth(transactions, month),
		TopCategories:       TopCategories(transactions, month, 5),
		TopMerchants:        TopMerchants(transactions, month, 5),
		RecurringPayments:   finance.DetectRecurringPayments(transactions),
		CreditCardDue:       CreditCardDue(liabilities),
		InvestmentSummary:   InvestmentSummary(holdings),
		UnusualExpenses:     finance.DetectUnusualExpenses(transactions, month),
		DataQualityWarnings: dataQualityWarnings(transactions),
	}
	dashboard.NetWorth = NetWorth(accounts, dashboard.InvestmentSummary, liabilities)
	return dashboard, nil
}

func CashflowForMonth(transactions []domain.Transaction, month string) domain.CashflowSummary {
	var income, expenses, investments int64
	for _, tx := range transactions {
		if tx.Month != month {
			continue
		}
		amount := finance.AbsMinor(tx.AmountMinor)
		switch tx.Direction {
		case domain.DirectionIncome:
			income += amount
		case domain.DirectionInvestment:
			investments += amount
		case domain.DirectionExpense, domain.DirectionLiabilityPayment:
			expenses += amount
		}
	}
	netSavings := income - expenses - investments
	rate := 0.0
	if income > 0 {
		rate = float64(netSavings) / float64(income)
	}
	return domain.CashflowSummary{
		IncomeMinor:      income,
		ExpensesMinor:    expenses,
		InvestmentsMinor: investments,
		NetSavingsMinor:  netSavings,
		SavingsRate:      rate,
		Currency:         domain.CurrencyINR,
	}
}

func TopCategories(transactions []domain.Transaction, month string, limit int) []domain.CategoryTotal {
	totals := map[string]int64{}
	for _, tx := range transactions {
		if tx.Month != month || tx.Direction == domain.DirectionIncome || tx.Direction == domain.DirectionTransfer {
			continue
		}
		totals[tx.Category] += finance.AbsMinor(tx.AmountMinor)
	}
	out := make([]domain.CategoryTotal, 0, len(totals))
	for category, amount := range totals {
		out = append(out, domain.CategoryTotal{Category: category, AmountMinor: amount, Currency: domain.CurrencyINR})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AmountMinor == out[j].AmountMinor {
			return out[i].Category < out[j].Category
		}
		return out[i].AmountMinor > out[j].AmountMinor
	})
	return trimCategories(out, limit)
}

func TopMerchants(transactions []domain.Transaction, month string, limit int) []domain.MerchantTotal {
	totals := map[string]int64{}
	for _, tx := range transactions {
		if tx.Month != month || tx.Direction == domain.DirectionIncome || tx.Direction == domain.DirectionTransfer {
			continue
		}
		totals[tx.Merchant] += finance.AbsMinor(tx.AmountMinor)
	}
	out := make([]domain.MerchantTotal, 0, len(totals))
	for merchant, amount := range totals {
		out = append(out, domain.MerchantTotal{Merchant: merchant, AmountMinor: amount, Currency: domain.CurrencyINR})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AmountMinor == out[j].AmountMinor {
			return out[i].Merchant < out[j].Merchant
		}
		return out[i].AmountMinor > out[j].AmountMinor
	})
	if limit > 0 && len(out) > limit {
		return out[:limit]
	}
	return out
}

func InvestmentSummary(holdings []domain.HoldingSnapshot) domain.InvestmentSummary {
	latest := latestHoldingByInstrument(holdings)
	allocation := map[string]int64{}
	out := make([]domain.HoldingSnapshot, 0, len(latest))
	var current, invested int64
	for _, holding := range latest {
		out = append(out, holding)
		current += holding.CurrentValueMinor
		invested += holding.InvestedAmountMinor
		allocation[holding.AllocationClass] += holding.CurrentValueMinor
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CurrentValueMinor > out[j].CurrentValueMinor })
	allocTotals := make([]domain.CategoryTotal, 0, len(allocation))
	for class, amount := range allocation {
		allocTotals = append(allocTotals, domain.CategoryTotal{Category: class, AmountMinor: amount, Currency: domain.CurrencyINR})
	}
	sort.Slice(allocTotals, func(i, j int) bool { return allocTotals[i].AmountMinor > allocTotals[j].AmountMinor })
	return domain.InvestmentSummary{
		CurrentValueMinor:   current,
		InvestedAmountMinor: invested,
		Allocation:          allocTotals,
		Holdings:            out,
		Currency:            domain.CurrencyINR,
	}
}

func CreditCardDue(liabilities []domain.Liability) domain.CreditCardDueSummary {
	var total int64
	items := []domain.Liability{}
	for _, liability := range liabilities {
		if liability.Kind != domain.ItemKindCreditCardDue {
			continue
		}
		total += liability.AmountMinor
		items = append(items, liability)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].DueDate < items[j].DueDate })
	return domain.CreditCardDueSummary{TotalDueMinor: total, Currency: domain.CurrencyINR, Items: items}
}

func NetWorth(accounts []domain.Account, investments domain.InvestmentSummary, liabilities []domain.Liability) domain.NetWorthSummary {
	var cash, debt int64
	for _, account := range accounts {
		if account.Kind == "bank" || account.Kind == "cash" {
			cash += account.CashBalanceMinor
		}
	}
	for _, liability := range liabilities {
		debt += liability.AmountMinor
	}
	return domain.NetWorthSummary{
		CashMinor:        cash,
		InvestmentsMinor: investments.CurrentValueMinor,
		LiabilitiesMinor: debt,
		NetWorthMinor:    cash + investments.CurrentValueMinor - debt,
		Currency:         domain.CurrencyINR,
	}
}

func TransactionsForMonths(transactions []domain.Transaction, months []string) []domain.Transaction {
	monthSet := map[string]bool{}
	for _, month := range months {
		monthSet[month] = true
	}
	out := []domain.Transaction{}
	for _, tx := range transactions {
		if monthSet[tx.Month] {
			out = append(out, tx)
		}
	}
	return out
}

func MonthlyCashflows(transactions []domain.Transaction, months []string) map[string]domain.CashflowSummary {
	out := map[string]domain.CashflowSummary{}
	for _, month := range months {
		out[month] = CashflowForMonth(transactions, month)
	}
	return out
}

func latestHoldingByInstrument(holdings []domain.HoldingSnapshot) map[string]domain.HoldingSnapshot {
	out := map[string]domain.HoldingSnapshot{}
	for _, holding := range holdings {
		key := holding.AccountName + "|" + holding.InstrumentName + "|" + holding.InstrumentSymbol
		existing, ok := out[key]
		if !ok || holding.AsOfDate >= existing.AsOfDate {
			out[key] = holding
		}
	}
	return out
}

func trimCategories(values []domain.CategoryTotal, limit int) []domain.CategoryTotal {
	if limit > 0 && len(values) > limit {
		return values[:limit]
	}
	return values
}

func dataQualityWarnings(transactions []domain.Transaction) []string {
	warnings := []string{}
	for _, tx := range transactions {
		for _, warning := range tx.Warnings {
			if len(warnings) >= 10 {
				return warnings
			}
			warnings = appendUnique(warnings, warning)
		}
	}
	return warnings
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}
