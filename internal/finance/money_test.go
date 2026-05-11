package finance

import "testing"

func TestParseINRMinor(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want int64
	}{
		{"plain", "123.45", 12345},
		{"commas", "1,23,456.78", 12345678},
		{"negative", "-500", -50000},
		{"parentheses", "(1,000.50)", -100050},
		{"inr prefix", "INR 2,100", 210000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseINRMinor(tt.raw)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestNormalizeDateIndiaFormats(t *testing.T) {
	got, ok := NormalizeDate("05/04/2026")
	if !ok {
		t.Fatal("expected date to parse")
	}
	if got != "2026-04-05" {
		t.Fatalf("got %s", got)
	}
}

func TestMerchantAndCategory(t *testing.T) {
	merchant := NormalizeMerchant("UPI/SWIGGY/ORDER123456789")
	if merchant != "Swiggy" {
		t.Fatalf("got %q", merchant)
	}
	category := Categorize("UPI SWIGGY dinner", merchant, -85000)
	if category.Category != "Food" || category.Direction != "expense" {
		t.Fatalf("unexpected category: %+v", category)
	}
}
