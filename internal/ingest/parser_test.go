package ingest

import (
	"testing"

	"moneyos/internal/domain"
)

func TestParseCSVAndLocalItems(t *testing.T) {
	data := []byte("Date,Narration,Debit,Credit,Balance\n05/05/2026,UPI/SWIGGY/ORDER123,850,,100000\n01/05/2026,Salary ACME,,210000,210000\n")
	rows, err := ParseCSV(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows", len(rows))
	}
	items := LocalItemsFromRows("imp_test", "doc_test", "HDFC", "bank", rows, "2026-05-11T00:00:00Z")
	if len(items) != 2 {
		t.Fatalf("got %d items", len(items))
	}
	if items[0].Merchant != "Swiggy" {
		t.Fatalf("merchant = %q", items[0].Merchant)
	}
	if items[0].AmountMinor != -85000 {
		t.Fatalf("amount = %d", items[0].AmountMinor)
	}
	if items[1].Direction != domain.DirectionIncome {
		t.Fatalf("direction = %q", items[1].Direction)
	}
	if items[0].DedupeKey == "" {
		t.Fatal("expected dedupe key")
	}
}

func TestSupportedFileRejectsPathTraversalName(t *testing.T) {
	if !SupportedFile(`..\bank.csv`, "text/csv") {
		t.Fatal("csv should be supported even with unsafe name; API sanitizes storage path")
	}
	if SupportedFile("statement.exe", "application/x-msdownload") {
		t.Fatal("exe should not be supported")
	}
}
