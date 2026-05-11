package analytics

import (
	"context"
	"testing"

	"moneyos/internal/domain"
	"moneyos/internal/finance"
	"moneyos/internal/store"
)

func TestDashboardCashflowAndTopCategories(t *testing.T) {
	mem := store.NewMemoryStore()
	now := domain.NowString()
	items := []domain.ParsedItem{
		txItem("2026-05-01", "Salary", "Employer", "Income", domain.DirectionIncome, 21000000),
		txItem("2026-05-02", "Swiggy dinner", "Swiggy", "Food", domain.DirectionExpense, -250000),
		txItem("2026-05-03", "SIP Groww", "Groww", "Investments", domain.DirectionInvestment, -4500000),
	}
	for i := range items {
		items[i].CreatedAt = now
		items[i].UpdatedAt = now
		items[i].DedupeKey = finance.DedupeKey(items[i])
	}
	batch := domain.ImportBatch{ID: "imp_test", DocumentID: "doc_test", Status: domain.ImportStatusNeedsReview, Items: items, CreatedAt: now}
	doc := domain.UploadedDocument{ID: "doc_test", OriginalName: "sample.csv", Status: domain.DocumentStatusUploaded, CreatedAt: now}
	if err := mem.SaveDocumentWithImport(context.Background(), doc, batch); err != nil {
		t.Fatal(err)
	}
	if _, err := mem.ApproveImport(context.Background(), "imp_test"); err != nil {
		t.Fatal(err)
	}
	dash, err := (Service{Store: mem}).Dashboard(context.Background(), "2026-05")
	if err != nil {
		t.Fatal(err)
	}
	if dash.MonthlyCashflow.IncomeMinor != 21000000 {
		t.Fatalf("income = %d", dash.MonthlyCashflow.IncomeMinor)
	}
	if dash.MonthlyCashflow.ExpensesMinor != 250000 {
		t.Fatalf("expenses = %d", dash.MonthlyCashflow.ExpensesMinor)
	}
	if dash.MonthlyCashflow.InvestmentsMinor != 4500000 {
		t.Fatalf("investments = %d", dash.MonthlyCashflow.InvestmentsMinor)
	}
	if dash.MonthlyCashflow.NetSavingsMinor != 16250000 {
		t.Fatalf("net savings = %d", dash.MonthlyCashflow.NetSavingsMinor)
	}
	if len(dash.TopCategories) == 0 || dash.TopCategories[0].Category != "Investments" {
		t.Fatalf("top categories = %+v", dash.TopCategories)
	}
}

func txItem(date, desc, merchant, category, direction string, amount int64) domain.ParsedItem {
	return domain.ParsedItem{
		ID:            finance.NewID("pit"),
		ImportBatchID: "imp_test",
		DocumentID:    "doc_test",
		Kind:          domain.ItemKindTransaction,
		Status:        domain.ParsedItemStatusParsed,
		AccountName:   "HDFC",
		AccountKind:   "bank",
		Date:          date,
		Description:   desc,
		Merchant:      merchant,
		Category:      category,
		Direction:     direction,
		AmountMinor:   amount,
		Currency:      domain.CurrencyINR,
		Confidence:    0.9,
		SourceType:    "test",
	}
}
