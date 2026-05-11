package llm

type ExtractionRequest struct {
	StatementKind string              `json:"statement_kind"`
	AccountName   string              `json:"account_name"`
	SourceType    string              `json:"source_type"`
	FileName      string              `json:"file_name"`
	Text          string              `json:"text,omitempty"`
	Rows          []map[string]string `json:"rows,omitempty"`
}

type ExtractionResponse struct {
	Items    []ExtractedItem `json:"items"`
	Warnings []string        `json:"warnings"`
}

type ExtractedItem struct {
	Kind                string   `json:"kind"`
	AccountName         string   `json:"account_name"`
	AccountKind         string   `json:"account_kind"`
	Date                string   `json:"date"`
	Description         string   `json:"description"`
	Merchant            string   `json:"merchant"`
	Category            string   `json:"category"`
	Subcategory         string   `json:"subcategory"`
	Direction           string   `json:"direction"`
	AmountMinor         int64    `json:"amount_minor"`
	Currency            string   `json:"currency"`
	BalanceMinor        int64    `json:"balance_minor"`
	InstrumentName      string   `json:"instrument_name"`
	InstrumentSymbol    string   `json:"instrument_symbol"`
	Quantity            float64  `json:"quantity"`
	InvestedAmountMinor int64    `json:"invested_amount_minor"`
	CurrentValueMinor   int64    `json:"current_value_minor"`
	AllocationClass     string   `json:"allocation_class"`
	DueDate             string   `json:"due_date"`
	DueAmountMinor      int64    `json:"due_amount_minor"`
	PaymentStatus       string   `json:"payment_status"`
	Confidence          float64  `json:"confidence"`
	Evidence            string   `json:"evidence"`
	Warnings            []string `json:"warnings"`
}

type InsightRequest struct {
	Question     string `json:"question"`
	Month        string `json:"month"`
	Analytics    any    `json:"analytics"`
	Transactions any    `json:"transactions,omitempty"`
	Instruction  string `json:"instruction"`
}

type InsightResponse struct {
	Answer string
	Model  string
}
