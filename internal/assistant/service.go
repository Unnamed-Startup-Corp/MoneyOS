package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"moneyos/internal/analytics"
	"moneyos/internal/domain"
	"moneyos/internal/finance"
	"moneyos/internal/llm"
	"moneyos/internal/store"
)

type Service struct {
	Store     store.Store
	Analytics analytics.Service
	LLM       llm.Client
}

func (s Service) Answer(ctx context.Context, req domain.AssistantQueryRequest) (domain.AssistantQueryResponse, error) {
	month := req.Month
	if month == "" {
		month = finance.CurrentMonth()
	}
	dashboard, err := s.Analytics.Dashboard(ctx, month)
	if err != nil {
		return domain.AssistantQueryResponse{}, err
	}
	transactions, err := s.Store.ListTransactions(ctx)
	if err != nil {
		return domain.AssistantQueryResponse{}, err
	}
	metrics := buildMetrics(req.Question, month, dashboard, transactions)
	resp := domain.AssistantQueryResponse{
		Question:    req.Question,
		Month:       month,
		Metrics:     metrics,
		GeneratedAt: domain.NowString(),
		Sources: []domain.AssistantSource{
			{Kind: "dashboard", Description: "Dashboard metrics for " + month},
			{Kind: "transactions", Description: "Approved ledger transactions"},
		},
	}

	if s.LLM != nil {
		insight, err := s.LLM.GenerateInsight(ctx, llm.InsightRequest{
			Question:    req.Question,
			Month:       month,
			Analytics:   metrics,
			Instruction: "Insights only. Avoid investment advice and unsupported claims.",
		})
		if err == nil && strings.TrimSpace(insight.Answer) != "" {
			resp.Answer = insight.Answer
			resp.Model = insight.Model
			return resp, nil
		}
		resp.Warnings = append(resp.Warnings, "llm insight unavailable; returned deterministic answer")
	}

	resp.Answer = fallbackAnswer(req.Question, month, dashboard, transactions, metrics)
	return resp, nil
}

func buildMetrics(question, month string, dashboard domain.Dashboard, transactions []domain.Transaction) map[string]any {
	months := finance.MonthRange(month, 6)
	cashflows := analytics.MonthlyCashflows(transactions, months)
	return map[string]any{
		"dashboard":       dashboard,
		"last_6_months":   cashflows,
		"year_invested":   investedInYear(transactions, month[:4]),
		"category_totals": dashboard.TopCategories,
		"merchant_totals": dashboard.TopMerchants,
		"question_intent": inferIntent(question),
	}
}

func fallbackAnswer(question, month string, dashboard domain.Dashboard, transactions []domain.Transaction, metrics map[string]any) string {
	q := strings.ToLower(question)
	switch {
	case strings.Contains(q, "food"):
		amount := categoryAmount(dashboard.TopCategories, "Food")
		return fmt.Sprintf("You spent %s on food in %s.", finance.FormatINRMinor(amount), month)
	case strings.Contains(q, "recurring"):
		if len(dashboard.RecurringPayments) == 0 {
			return "I did not detect recurring payments yet. This gets better after at least two months of approved transactions."
		}
		parts := []string{}
		for _, payment := range dashboard.RecurringPayments {
			parts = append(parts, fmt.Sprintf("%s around %s", payment.Merchant, finance.FormatINRMinor(payment.AverageAmountMinor)))
		}
		return "Your detected recurring payments are: " + strings.Join(parts, "; ") + "."
	case strings.Contains(q, "save") || strings.Contains(q, "saved"):
		total := int64(0)
		months := finance.MonthRange(month, 6)
		for _, m := range months {
			total += analytics.CashflowForMonth(transactions, m).NetSavingsMinor
		}
		return fmt.Sprintf("Your net savings across the last 6 months were %s.", finance.FormatINRMinor(total))
	case strings.Contains(q, "invest"):
		return fmt.Sprintf("You invested %s in %s so far, based on approved transactions.", finance.FormatINRMinor(investedInYear(transactions, month[:4])), month[:4])
	case strings.Contains(q, "unusual"):
		if len(dashboard.UnusualExpenses) == 0 {
			return "I did not find unusual expenses for this month using the current baseline."
		}
		item := dashboard.UnusualExpenses[0]
		return fmt.Sprintf("%s on %s looks unusual at %s, compared with a category baseline near %s.", item.Merchant, item.Date, finance.FormatINRMinor(item.AmountMinor), finance.FormatINRMinor(item.BaselineAmountMinor))
	case strings.Contains(q, "afford"):
		amount := amountMentioned(question)
		return affordabilityAnswer(amount, dashboard)
	case strings.Contains(q, "why") && strings.Contains(q, "expensive"):
		if len(dashboard.TopCategories) == 0 {
			return "I need approved transactions for this month before I can explain what drove spending."
		}
		top := dashboard.TopCategories[0]
		return fmt.Sprintf("%s was the biggest spending driver in %s at %s.", top.Category, month, finance.FormatINRMinor(top.AmountMinor))
	default:
		blob, _ := json.Marshal(metrics["dashboard"])
		if len(blob) > 0 {
			return "I calculated the dashboard metrics for this question, but I need the LLM insight model configured for a richer explanation."
		}
		return "I need more approved financial data before I can answer that."
	}
}

func affordabilityAnswer(amount int64, dashboard domain.Dashboard) string {
	if amount <= 0 {
		return "I could not find a trip amount in the question. Ask with an amount, for example: Can I afford INR 60,000 next month?"
	}
	monthlySurplus := dashboard.MonthlyCashflow.NetSavingsMinor
	cash := dashboard.NetWorth.CashMinor
	fixed := int64(0)
	for _, payment := range dashboard.RecurringPayments {
		fixed += payment.AverageAmountMinor
	}
	if cash >= amount*2 && monthlySurplus >= amount/2 {
		return fmt.Sprintf("It looks affordable from cashflow: cash is %s, recent net savings are %s, and detected fixed recurring payments are about %s. Keep an emergency buffer before booking.", finance.FormatINRMinor(cash), finance.FormatINRMinor(monthlySurplus), finance.FormatINRMinor(fixed))
	}
	return fmt.Sprintf("Be cautious: the amount is %s, while recent net savings are %s and cash balance is %s. I would treat it as affordable only if you already have an emergency buffer outside this spend.", finance.FormatINRMinor(amount), finance.FormatINRMinor(monthlySurplus), finance.FormatINRMinor(cash))
}

func categoryAmount(categories []domain.CategoryTotal, name string) int64 {
	for _, category := range categories {
		if strings.EqualFold(category.Category, name) {
			return category.AmountMinor
		}
	}
	return 0
}

func investedInYear(transactions []domain.Transaction, year string) int64 {
	total := int64(0)
	for _, tx := range transactions {
		if strings.HasPrefix(tx.Date, year) && tx.Direction == domain.DirectionInvestment {
			total += finance.AbsMinor(tx.AmountMinor)
		}
	}
	return total
}

func amountMentioned(question string) int64 {
	re := regexp.MustCompile(`(?i)(?:inr|rs\.?|₹)?\s*([0-9][0-9,]*(?:\.[0-9]{1,2})?)`)
	match := re.FindStringSubmatch(question)
	if len(match) < 2 {
		return 0
	}
	amount, err := finance.ParseINRMinor(match[1])
	if err != nil {
		return 0
	}
	return finance.AbsMinor(amount)
}

func inferIntent(question string) string {
	q := strings.ToLower(question)
	switch {
	case strings.Contains(q, "food"), strings.Contains(q, "spend"):
		return "spending"
	case strings.Contains(q, "recurring"):
		return "recurring_payments"
	case strings.Contains(q, "save"):
		return "savings"
	case strings.Contains(q, "invest"):
		return "investments"
	case strings.Contains(q, "unusual"):
		return "anomalies"
	case strings.Contains(q, "afford"):
		return "affordability"
	default:
		return "general"
	}
}
