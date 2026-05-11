package reports

import (
	"context"
	"fmt"

	"moneyos/internal/analytics"
	"moneyos/internal/domain"
	"moneyos/internal/finance"
	"moneyos/internal/llm"
)

type Service struct {
	Analytics analytics.Service
	LLM       llm.Client
}

func (s Service) Monthly(ctx context.Context, req domain.MonthlyReportRequest) (domain.MonthlyReport, error) {
	dashboard, err := s.Analytics.Dashboard(ctx, req.Month)
	if err != nil {
		return domain.MonthlyReport{}, err
	}
	report := deterministicReport(dashboard)
	if s.LLM != nil {
		insight, err := s.LLM.GenerateInsight(ctx, llm.InsightRequest{
			Question:    "Generate a concise monthly money report.",
			Month:       req.Month,
			Analytics:   dashboard,
			Instruction: "Write a factual India/INR monthly report using only the supplied dashboard metrics.",
		})
		if err == nil && insight.Answer != "" {
			report.SummaryText = insight.Answer
			report.Model = insight.Model
		} else if err != nil {
			report.Warnings = append(report.Warnings, "llm report unavailable; returned deterministic report")
		}
	}
	return report, nil
}

func deterministicReport(dashboard domain.Dashboard) domain.MonthlyReport {
	cashflow := dashboard.MonthlyCashflow
	title := dashboard.Month + " Summary"
	highlights := []string{
		fmt.Sprintf("Income: %s", finance.FormatINRMinor(cashflow.IncomeMinor)),
		fmt.Sprintf("Expenses: %s", finance.FormatINRMinor(cashflow.ExpensesMinor)),
		fmt.Sprintf("Investments: %s", finance.FormatINRMinor(cashflow.InvestmentsMinor)),
		fmt.Sprintf("Net savings: %s", finance.FormatINRMinor(cashflow.NetSavingsMinor)),
		fmt.Sprintf("Savings rate: %.1f%%", cashflow.SavingsRate*100),
	}
	if len(dashboard.TopCategories) > 0 {
		top := dashboard.TopCategories[0]
		highlights = append(highlights, fmt.Sprintf("Top spending category: %s at %s", top.Category, finance.FormatINRMinor(top.AmountMinor)))
	}
	if len(dashboard.RecurringPayments) > 0 {
		total := int64(0)
		for _, payment := range dashboard.RecurringPayments {
			total += payment.AverageAmountMinor
		}
		highlights = append(highlights, fmt.Sprintf("Detected recurring payments: %d worth about %s", len(dashboard.RecurringPayments), finance.FormatINRMinor(total)))
	}
	summary := fmt.Sprintf("%s\n\nIncome: %s\nExpenses: %s\nInvestments: %s\nNet savings: %s\nSavings rate: %.1f%%",
		title,
		finance.FormatINRMinor(cashflow.IncomeMinor),
		finance.FormatINRMinor(cashflow.ExpensesMinor),
		finance.FormatINRMinor(cashflow.InvestmentsMinor),
		finance.FormatINRMinor(cashflow.NetSavingsMinor),
		cashflow.SavingsRate*100,
	)
	return domain.MonthlyReport{
		Month:       dashboard.Month,
		Title:       title,
		SummaryText: summary,
		Cashflow:    cashflow,
		Highlights:  highlights,
		Warnings:    dashboard.DataQualityWarnings,
		GeneratedAt: domain.NowString(),
	}
}
