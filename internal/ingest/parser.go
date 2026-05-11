package ingest

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"

	"moneyos/internal/domain"
	"moneyos/internal/finance"
	"moneyos/internal/llm"
)

type Parser struct {
	LLM llm.Client
}

type ParseRequest struct {
	DocumentID    string
	FileName      string
	ContentType   string
	StatementKind string
	AccountName   string
	Data          []byte
}

type ParseResult struct {
	BatchID  string
	Items    []domain.ParsedItem
	Warnings []string
	Model    string
}

func (p Parser) Parse(ctx context.Context, req ParseRequest) ParseResult {
	sourceType := sourceType(req.FileName, req.ContentType)
	now := domain.NowString()
	batchID := finance.NewID("imp")
	warnings := []string{}
	var rows []map[string]string
	var text string
	var localItems []domain.ParsedItem

	switch sourceType {
	case "csv":
		parsedRows, err := ParseCSV(req.Data)
		if err != nil {
			warnings = append(warnings, "csv parse failed: "+err.Error())
		} else {
			rows = parsedRows
			localItems = LocalItemsFromRows(batchID, req.DocumentID, req.AccountName, req.StatementKind, rows, now)
		}
	case "pdf":
		text = ExtractPrintablePDFText(req.Data)
		if strings.TrimSpace(text) == "" {
			warnings = append(warnings, "pdf text extraction found no readable text; scanned PDFs need OCR in a later version")
		}
	default:
		warnings = append(warnings, "unsupported file type")
	}

	if p.LLM != nil && (len(rows) > 0 || text != "") {
		resp, err := p.LLM.ExtractFinancialItems(ctx, llm.ExtractionRequest{
			StatementKind: req.StatementKind,
			AccountName:   req.AccountName,
			SourceType:    sourceType,
			FileName:      req.FileName,
			Text:          text,
			Rows:          rows,
		})
		if err == nil && len(resp.Items) > 0 {
			items := ItemsFromLLM(batchID, req.DocumentID, req.AccountName, sourceType, resp.Items, now)
			return ParseResult{BatchID: batchID, Items: items, Warnings: append(warnings, resp.Warnings...)}
		}
		if err != nil {
			warnings = append(warnings, "llm extraction unavailable, used local parser: "+err.Error())
		}
	}

	if len(localItems) == 0 && sourceType == "pdf" {
		warnings = append(warnings, "no parsed items were created from this PDF")
	}
	return ParseResult{BatchID: batchID, Items: localItems, Warnings: warnings}
}

func ParseCSV(data []byte) ([]map[string]string, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1
	headers, err := reader.Read()
	if err != nil {
		return nil, err
	}
	for i := range headers {
		headers[i] = normalizeHeader(headers[i])
	}
	rows := []map[string]string{}
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		row := map[string]string{}
		for i, header := range headers {
			if i < len(record) {
				row[header] = strings.TrimSpace(record[i])
			}
		}
		if hasAnyValue(row) {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func LocalItemsFromRows(batchID, documentID, accountName, statementKind string, rows []map[string]string, now string) []domain.ParsedItem {
	items := make([]domain.ParsedItem, 0, len(rows))
	for _, row := range rows {
		item := itemFromRow(batchID, documentID, accountName, statementKind, row, now)
		item.DedupeKey = finance.DedupeKey(item)
		items = append(items, item)
	}
	return items
}

func ItemsFromLLM(batchID, documentID, defaultAccount, sourceType string, extracted []llm.ExtractedItem, now string) []domain.ParsedItem {
	items := make([]domain.ParsedItem, 0, len(extracted))
	for _, ext := range extracted {
		account := firstNonEmpty(ext.AccountName, defaultAccount)
		date, ok := finance.NormalizeDate(ext.Date)
		warnings := append([]string{}, ext.Warnings...)
		if ext.Date != "" && !ok {
			warnings = append(warnings, "could not normalize date "+ext.Date)
		}
		if ext.Currency == "" {
			ext.Currency = domain.CurrencyINR
		}
		if ext.Kind == "" {
			ext.Kind = domain.ItemKindTransaction
		}
		if ext.Merchant == "" {
			ext.Merchant = finance.NormalizeMerchant(ext.Description)
		}
		if ext.Category == "" || ext.Direction == "" {
			category := finance.Categorize(ext.Description, ext.Merchant, ext.AmountMinor)
			if ext.Category == "" {
				ext.Category = category.Category
				ext.Subcategory = category.Subcategory
			}
			if ext.Direction == "" {
				ext.Direction = category.Direction
			}
		}
		confidence := ext.Confidence
		if confidence <= 0 {
			confidence = 0.72
		}
		item := domain.ParsedItem{
			ID:                  finance.NewID("pit"),
			ImportBatchID:       batchID,
			DocumentID:          documentID,
			Kind:                ext.Kind,
			Status:              domain.ParsedItemStatusParsed,
			AccountName:         account,
			AccountKind:         ext.AccountKind,
			Date:                date,
			Description:         ext.Description,
			Merchant:            ext.Merchant,
			Category:            ext.Category,
			Subcategory:         ext.Subcategory,
			Direction:           ext.Direction,
			AmountMinor:         ext.AmountMinor,
			Currency:            ext.Currency,
			InstrumentName:      ext.InstrumentName,
			InstrumentSymbol:    ext.InstrumentSymbol,
			Quantity:            ext.Quantity,
			InvestedAmountMinor: ext.InvestedAmountMinor,
			CurrentValueMinor:   ext.CurrentValueMinor,
			AllocationClass:     firstNonEmpty(ext.AllocationClass, "Other"),
			DueDate:             normalizeMaybeDate(ext.DueDate),
			DueAmountMinor:      ext.DueAmountMinor,
			PaymentStatus:       ext.PaymentStatus,
			Confidence:          confidence,
			SourceType:          sourceType,
			Evidence:            ext.Evidence,
			Warnings:            warnings,
			CreatedAt:           now,
			UpdatedAt:           now,
		}
		if ext.BalanceMinor != 0 {
			item.BalanceMinor = &ext.BalanceMinor
		}
		item.DedupeKey = finance.DedupeKey(item)
		items = append(items, item)
	}
	return items
}

func itemFromRow(batchID, documentID, accountName, statementKind string, row map[string]string, now string) domain.ParsedItem {
	dateRaw := firstExisting(row, "date", "transaction date", "txn date", "value date", "posted date")
	date, ok := finance.NormalizeDate(dateRaw)
	warnings := []string{}
	if dateRaw != "" && !ok {
		warnings = append(warnings, "could not normalize date "+dateRaw)
	}
	description := firstExisting(row, "description", "narration", "particulars", "details", "merchant", "transaction details")
	merchant := finance.NormalizeMerchant(description)
	amountMinor, direction, amountWarnings := parseRowAmount(row)
	warnings = append(warnings, amountWarnings...)
	balanceMinor := parseOptionalAmount(firstExisting(row, "balance", "closing balance", "available balance"))
	category := finance.Categorize(description, merchant, amountMinor)
	if direction == "" {
		direction = category.Direction
	}
	item := domain.ParsedItem{
		ID:            finance.NewID("pit"),
		ImportBatchID: batchID,
		DocumentID:    documentID,
		Kind:          domain.ItemKindTransaction,
		Status:        domain.ParsedItemStatusParsed,
		AccountName:   firstNonEmpty(accountName, firstExisting(row, "account", "account name")),
		AccountKind:   accountKindFromStatement(statementKind),
		Date:          date,
		Description:   description,
		Merchant:      merchant,
		Category:      category.Category,
		Subcategory:   category.Subcategory,
		Direction:     direction,
		AmountMinor:   amountMinor,
		Currency:      domain.CurrencyINR,
		BalanceMinor:  balanceMinor,
		Confidence:    localConfidence(date, description, amountMinor, warnings),
		SourceType:    "csv",
		Evidence:      evidenceFromRow(row),
		Warnings:      warnings,
		Raw:           row,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	return item
}

func parseRowAmount(row map[string]string) (int64, string, []string) {
	warnings := []string{}
	debitRaw := firstExisting(row, "debit", "withdrawal", "withdrawals", "paid out", "dr")
	creditRaw := firstExisting(row, "credit", "deposit", "deposits", "paid in", "cr")
	if debitRaw != "" {
		minor, err := finance.ParseINRMinor(debitRaw)
		if err == nil {
			return -finance.AbsMinor(minor), domain.DirectionExpense, warnings
		}
		warnings = append(warnings, "could not parse debit amount")
	}
	if creditRaw != "" {
		minor, err := finance.ParseINRMinor(creditRaw)
		if err == nil {
			return finance.AbsMinor(minor), domain.DirectionIncome, warnings
		}
		warnings = append(warnings, "could not parse credit amount")
	}
	amountRaw := firstExisting(row, "amount", "transaction amount", "amt")
	minor, err := finance.ParseINRMinor(amountRaw)
	if err != nil {
		return 0, "", append(warnings, "could not parse amount")
	}
	kind := strings.ToLower(firstExisting(row, "type", "transaction type", "dr/cr", "debit/credit"))
	switch {
	case strings.Contains(kind, "debit"), strings.Contains(kind, "dr"), strings.Contains(kind, "withdraw"):
		return -finance.AbsMinor(minor), domain.DirectionExpense, warnings
	case strings.Contains(kind, "credit"), strings.Contains(kind, "cr"), strings.Contains(kind, "deposit"):
		return finance.AbsMinor(minor), domain.DirectionIncome, warnings
	default:
		if minor < 0 {
			return minor, domain.DirectionExpense, warnings
		}
		return minor, "", append(warnings, "ambiguous debit/credit direction")
	}
}

func parseOptionalAmount(raw string) *int64 {
	if raw == "" {
		return nil
	}
	minor, err := finance.ParseINRMinor(raw)
	if err != nil {
		return nil
	}
	return &minor
}

func ExtractPrintablePDFText(data []byte) string {
	var b strings.Builder
	lastSpace := false
	for _, r := range string(data) {
		if r == '\n' || r == '\r' {
			if !lastSpace {
				b.WriteByte('\n')
				lastSpace = true
			}
			continue
		}
		if unicode.IsPrint(r) && (unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsPunct(r) || unicode.IsSpace(r)) {
			if unicode.IsSpace(r) {
				if !lastSpace {
					b.WriteByte(' ')
					lastSpace = true
				}
				continue
			}
			b.WriteRune(r)
			lastSpace = false
		}
	}
	return finance.CleanText(b.String())
}

func DetectContentType(filename string, data []byte) string {
	if len(data) > 0 {
		detected := http.DetectContentType(data)
		if detected != "application/octet-stream" {
			return detected
		}
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if ext != "" {
		if typ := mime.TypeByExtension(ext); typ != "" {
			return typ
		}
	}
	return "application/octet-stream"
}

func SupportedFile(filename, contentType string) bool {
	return sourceType(filename, contentType) != "unsupported"
}

func sourceType(filename, contentType string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	ct := strings.ToLower(contentType)
	switch {
	case ext == ".csv" || strings.Contains(ct, "csv") || strings.Contains(ct, "text/plain"):
		return "csv"
	case ext == ".pdf" || strings.Contains(ct, "pdf"):
		return "pdf"
	default:
		return "unsupported"
	}
}

func normalizeHeader(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "_", " ")
	value = strings.ReplaceAll(value, "-", " ")
	return strings.Join(strings.Fields(value), " ")
}

func firstExisting(row map[string]string, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(row[normalizeHeader(key)]); value != "" {
			return value
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func normalizeMaybeDate(value string) string {
	normalized, ok := finance.NormalizeDate(value)
	if !ok {
		return ""
	}
	return normalized
}

func evidenceFromRow(row map[string]string) string {
	parts := make([]string, 0, len(row))
	for key, value := range row {
		if strings.TrimSpace(value) != "" {
			parts = append(parts, key+"="+value)
		}
	}
	return strings.Join(parts, "; ")
}

func hasAnyValue(row map[string]string) bool {
	for _, value := range row {
		if strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

func accountKindFromStatement(statementKind string) string {
	switch strings.ToLower(statementKind) {
	case "credit_card", "credit-card", "card":
		return "credit_card"
	case "investment", "investments", "brokerage":
		return "investment"
	default:
		return "bank"
	}
}

func localConfidence(date, description string, amountMinor int64, warnings []string) float64 {
	confidence := 0.88
	if date == "" {
		confidence -= 0.2
	}
	if description == "" {
		confidence -= 0.2
	}
	if amountMinor == 0 {
		confidence -= 0.25
	}
	if len(warnings) > 0 {
		confidence -= 0.1
	}
	if confidence < 0.2 {
		return 0.2
	}
	return confidence
}
