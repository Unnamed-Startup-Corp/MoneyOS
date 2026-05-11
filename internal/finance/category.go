package finance

import (
	"strings"

	"moneyos/internal/domain"
)

type CategoryResult struct {
	Category    string
	Subcategory string
	Direction   string
	Confidence  float64
}

func Categorize(description, merchant string, amountMinor int64) CategoryResult {
	text := strings.ToLower(description + " " + merchant)
	result := CategoryResult{
		Category:   "Uncategorized",
		Direction:  domain.DirectionExpense,
		Confidence: 0.45,
	}
	if amountMinor > 0 {
		result.Category = "Income"
		result.Direction = domain.DirectionIncome
		result.Confidence = 0.55
	}

	switch {
	case containsAny(text, "salary", "payroll", "stipend", "reimbursement"):
		return CategoryResult{"Income", "Salary", domain.DirectionIncome, 0.9}
	case containsAny(text, "sip", "mutual fund", "zerodha", "groww", "smallcase", "investment", "mf purchase"):
		return CategoryResult{"Investments", "SIP / Market", domain.DirectionInvestment, 0.88}
	case containsAny(text, "emi", "loan repayment", "credit card payment", "cc payment"):
		return CategoryResult{"Debt Payments", "EMI / Card Payment", domain.DirectionLiabilityPayment, 0.86}
	case containsAny(text, "swiggy", "zomato", "restaurant", "cafe", "food", "dining"):
		return CategoryResult{"Food", "Dining", domain.DirectionExpense, 0.88}
	case containsAny(text, "rent", "maintenance"):
		return CategoryResult{"Housing", "Rent / Maintenance", domain.DirectionExpense, 0.9}
	case containsAny(text, "uber", "ola", "metro", "fuel", "petrol", "irctc", "flight", "airline", "hotel", "makemytrip", "goibibo"):
		return CategoryResult{"Travel", "Transport / Trips", domain.DirectionExpense, 0.82}
	case containsAny(text, "amazon", "flipkart", "myntra", "shopping", "ajio"):
		return CategoryResult{"Shopping", "Online Shopping", domain.DirectionExpense, 0.84}
	case containsAny(text, "netflix", "spotify", "prime", "hotstar", "subscription"):
		return CategoryResult{"Subscriptions", "Entertainment", domain.DirectionExpense, 0.9}
	case containsAny(text, "electricity", "broadband", "airtel", "jio", "vi ", "mobile", "gas bill", "water bill"):
		return CategoryResult{"Utilities", "Bills", domain.DirectionExpense, 0.82}
	case containsAny(text, "apollo", "pharmacy", "hospital", "clinic", "doctor", "medical"):
		return CategoryResult{"Healthcare", "Medical", domain.DirectionExpense, 0.84}
	case containsAny(text, "atm", "cash withdrawal"):
		return CategoryResult{"Cash", "Withdrawal", domain.DirectionTransfer, 0.75}
	case containsAny(text, "upi transfer", "self transfer", "neft", "imps", "rtgs"):
		if amountMinor > 0 {
			return CategoryResult{"Transfers", "Incoming", domain.DirectionTransfer, 0.7}
		}
		return CategoryResult{"Transfers", "Outgoing", domain.DirectionTransfer, 0.7}
	default:
		return result
	}
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}
