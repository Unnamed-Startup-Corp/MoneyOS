package domain

import "time"

const (
	CurrencyINR = "INR"

	DocumentStatusUploaded  = "uploaded"
	DocumentStatusProcessed = "processed"
	DocumentStatusFailed    = "failed"

	ImportStatusNeedsReview = "needs_review"
	ImportStatusApproved    = "approved"
	ImportStatusFailed      = "failed"

	ParsedItemStatusParsed    = "parsed"
	ParsedItemStatusCorrected = "corrected"
	ParsedItemStatusApproved  = "approved"
	ParsedItemStatusSkipped   = "skipped"

	ItemKindTransaction   = "transaction"
	ItemKindHolding       = "holding"
	ItemKindLiability     = "liability"
	ItemKindCreditCardDue = "credit_card_due"

	DirectionIncome           = "income"
	DirectionExpense          = "expense"
	DirectionInvestment       = "investment"
	DirectionTransfer         = "transfer"
	DirectionLiabilityPayment = "liability_payment"
)

type Account struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Kind             string `json:"kind"`
	Currency         string `json:"currency"`
	CashBalanceMinor int64  `json:"cash_balance_minor"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

type UploadedDocument struct {
	ID              string   `json:"id"`
	OriginalName    string   `json:"original_name"`
	StoredPath      string   `json:"stored_path,omitempty"`
	ContentType     string   `json:"content_type"`
	SizeBytes       int64    `json:"size_bytes"`
	StatementKind   string   `json:"statement_kind"`
	AccountName     string   `json:"account_name"`
	Status          string   `json:"status"`
	Warnings        []string `json:"warnings,omitempty"`
	CreatedAt       string   `json:"created_at"`
	ProcessedAt     string   `json:"processed_at,omitempty"`
	FailureReason   string   `json:"failure_reason,omitempty"`
	ExtractionModel string   `json:"extraction_model,omitempty"`
}

type ImportBatch struct {
	ID              string             `json:"id"`
	DocumentID      string             `json:"document_id"`
	Status          string             `json:"status"`
	Items           []ParsedItem       `json:"items"`
	Warnings        []string           `json:"warnings,omitempty"`
	Summary         ImportBatchSummary `json:"summary"`
	CreatedAt       string             `json:"created_at"`
	ApprovedAt      string             `json:"approved_at,omitempty"`
	ApprovedItemIDs []string           `json:"approved_item_ids,omitempty"`
}

type ImportBatchSummary struct {
	TotalItems     int `json:"total_items"`
	NeedsReview    int `json:"needs_review"`
	LowConfidence  int `json:"low_confidence"`
	PossibleDupes  int `json:"possible_duplicates"`
	Transactions   int `json:"transactions"`
	Holdings       int `json:"holdings"`
	Liabilities    int `json:"liabilities"`
	CreditCardDues int `json:"credit_card_dues"`
}

type ParsedItem struct {
	ID                  string            `json:"id"`
	ImportBatchID       string            `json:"import_batch_id"`
	DocumentID          string            `json:"document_id"`
	Kind                string            `json:"kind"`
	Status              string            `json:"status"`
	AccountName         string            `json:"account_name"`
	AccountKind         string            `json:"account_kind,omitempty"`
	Date                string            `json:"date,omitempty"`
	Description         string            `json:"description,omitempty"`
	Merchant            string            `json:"merchant,omitempty"`
	Category            string            `json:"category,omitempty"`
	Subcategory         string            `json:"subcategory,omitempty"`
	Direction           string            `json:"direction,omitempty"`
	AmountMinor         int64             `json:"amount_minor,omitempty"`
	Currency            string            `json:"currency"`
	BalanceMinor        *int64            `json:"balance_minor,omitempty"`
	InstrumentName      string            `json:"instrument_name,omitempty"`
	InstrumentSymbol    string            `json:"instrument_symbol,omitempty"`
	Quantity            float64           `json:"quantity,omitempty"`
	InvestedAmountMinor int64             `json:"invested_amount_minor,omitempty"`
	CurrentValueMinor   int64             `json:"current_value_minor,omitempty"`
	AllocationClass     string            `json:"allocation_class,omitempty"`
	DueDate             string            `json:"due_date,omitempty"`
	DueAmountMinor      int64             `json:"due_amount_minor,omitempty"`
	PaymentStatus       string            `json:"payment_status,omitempty"`
	Confidence          float64           `json:"confidence"`
	SourceType          string            `json:"source_type"`
	Evidence            string            `json:"evidence,omitempty"`
	DuplicateOf         string            `json:"duplicate_of,omitempty"`
	DedupeKey           string            `json:"dedupe_key,omitempty"`
	Warnings            []string          `json:"warnings,omitempty"`
	Raw                 map[string]string `json:"raw,omitempty"`
	CorrectedFields     []string          `json:"corrected_fields,omitempty"`
	CreatedAt           string            `json:"created_at"`
	UpdatedAt           string            `json:"updated_at"`
}

type Transaction struct {
	ID           string   `json:"id"`
	AccountID    string   `json:"account_id"`
	AccountName  string   `json:"account_name"`
	Date         string   `json:"date"`
	Month        string   `json:"month"`
	Description  string   `json:"description"`
	Merchant     string   `json:"merchant"`
	Category     string   `json:"category"`
	Subcategory  string   `json:"subcategory,omitempty"`
	Direction    string   `json:"direction"`
	AmountMinor  int64    `json:"amount_minor"`
	Currency     string   `json:"currency"`
	BalanceMinor *int64   `json:"balance_minor,omitempty"`
	SourceItemID string   `json:"source_item_id"`
	DocumentID   string   `json:"document_id"`
	DedupeKey    string   `json:"dedupe_key"`
	Warnings     []string `json:"warnings,omitempty"`
	CreatedAt    string   `json:"created_at"`
}

type HoldingSnapshot struct {
	ID                  string  `json:"id"`
	AccountID           string  `json:"account_id"`
	AccountName         string  `json:"account_name"`
	AsOfDate            string  `json:"as_of_date"`
	InstrumentName      string  `json:"instrument_name"`
	InstrumentSymbol    string  `json:"instrument_symbol,omitempty"`
	Quantity            float64 `json:"quantity,omitempty"`
	InvestedAmountMinor int64   `json:"invested_amount_minor"`
	CurrentValueMinor   int64   `json:"current_value_minor"`
	AllocationClass     string  `json:"allocation_class"`
	Currency            string  `json:"currency"`
	SourceItemID        string  `json:"source_item_id"`
	DocumentID          string  `json:"document_id"`
	CreatedAt           string  `json:"created_at"`
}

type Liability struct {
	ID            string `json:"id"`
	AccountID     string `json:"account_id"`
	AccountName   string `json:"account_name"`
	Kind          string `json:"kind"`
	AsOfDate      string `json:"as_of_date"`
	DueDate       string `json:"due_date,omitempty"`
	AmountMinor   int64  `json:"amount_minor"`
	Currency      string `json:"currency"`
	PaymentStatus string `json:"payment_status,omitempty"`
	SourceItemID  string `json:"source_item_id"`
	DocumentID    string `json:"document_id"`
	CreatedAt     string `json:"created_at"`
}

type RecurringPayment struct {
	Merchant           string   `json:"merchant"`
	Category           string   `json:"category"`
	AverageAmountMinor int64    `json:"average_amount_minor"`
	LastAmountMinor    int64    `json:"last_amount_minor"`
	Currency           string   `json:"currency"`
	Frequency          string   `json:"frequency"`
	Occurrences        int      `json:"occurrences"`
	LastSeenDate       string   `json:"last_seen_date"`
	NextExpectedDate   string   `json:"next_expected_date,omitempty"`
	TransactionIDs     []string `json:"transaction_ids"`
	Confidence         float64  `json:"confidence"`
}

type CategoryTotal struct {
	Category    string `json:"category"`
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

type MerchantTotal struct {
	Merchant    string `json:"merchant"`
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

type CashflowSummary struct {
	IncomeMinor      int64   `json:"income_minor"`
	ExpensesMinor    int64   `json:"expenses_minor"`
	InvestmentsMinor int64   `json:"investments_minor"`
	NetSavingsMinor  int64   `json:"net_savings_minor"`
	SavingsRate      float64 `json:"savings_rate"`
	Currency         string  `json:"currency"`
}

type NetWorthSummary struct {
	CashMinor        int64  `json:"cash_minor"`
	InvestmentsMinor int64  `json:"investments_minor"`
	LiabilitiesMinor int64  `json:"liabilities_minor"`
	NetWorthMinor    int64  `json:"net_worth_minor"`
	Currency         string `json:"currency"`
}

type InvestmentSummary struct {
	CurrentValueMinor   int64             `json:"current_value_minor"`
	InvestedAmountMinor int64             `json:"invested_amount_minor"`
	Allocation          []CategoryTotal   `json:"allocation"`
	Holdings            []HoldingSnapshot `json:"holdings"`
	Currency            string            `json:"currency"`
}

type CreditCardDueSummary struct {
	TotalDueMinor int64       `json:"total_due_minor"`
	Currency      string      `json:"currency"`
	Items         []Liability `json:"items"`
}

type Dashboard struct {
	Month               string               `json:"month"`
	GeneratedAt         string               `json:"generated_at"`
	NetWorth            NetWorthSummary      `json:"net_worth"`
	MonthlyCashflow     CashflowSummary      `json:"monthly_cashflow"`
	TopCategories       []CategoryTotal      `json:"top_categories"`
	TopMerchants        []MerchantTotal      `json:"top_merchants"`
	RecurringPayments   []RecurringPayment   `json:"recurring_payments"`
	CreditCardDue       CreditCardDueSummary `json:"credit_card_due"`
	InvestmentSummary   InvestmentSummary    `json:"investment_summary"`
	UnusualExpenses     []UnusualExpense     `json:"unusual_expenses"`
	DataQualityWarnings []string             `json:"data_quality_warnings,omitempty"`
}

type UnusualExpense struct {
	TransactionID       string  `json:"transaction_id"`
	Date                string  `json:"date"`
	Merchant            string  `json:"merchant"`
	Category            string  `json:"category"`
	AmountMinor         int64   `json:"amount_minor"`
	BaselineAmountMinor int64   `json:"baseline_amount_minor"`
	Reason              string  `json:"reason"`
	Confidence          float64 `json:"confidence"`
}

type AssistantQueryRequest struct {
	Question string `json:"question"`
	Month    string `json:"month,omitempty"`
}

type AssistantQueryResponse struct {
	Question    string            `json:"question"`
	Answer      string            `json:"answer"`
	Month       string            `json:"month"`
	Model       string            `json:"model,omitempty"`
	Sources     []AssistantSource `json:"sources,omitempty"`
	Warnings    []string          `json:"warnings,omitempty"`
	Metrics     map[string]any    `json:"metrics,omitempty"`
	GeneratedAt string            `json:"generated_at"`
}

type AssistantSource struct {
	Kind        string `json:"kind"`
	ID          string `json:"id,omitempty"`
	Description string `json:"description"`
}

type MonthlyReportRequest struct {
	Month string `json:"month"`
}

type MonthlyReport struct {
	Month       string          `json:"month"`
	Title       string          `json:"title"`
	SummaryText string          `json:"summary_text"`
	Cashflow    CashflowSummary `json:"cashflow"`
	Highlights  []string        `json:"highlights"`
	Warnings    []string        `json:"warnings,omitempty"`
	Model       string          `json:"model,omitempty"`
	GeneratedAt string          `json:"generated_at"`
}

func NowString() string {
	return time.Now().UTC().Format(time.RFC3339)
}
