package store

import (
	"context"
	"sort"
	"strings"
	"sync"

	"moneyos/internal/domain"
	"moneyos/internal/finance"
)

type MemoryStore struct {
	mu           sync.RWMutex
	documents    map[string]domain.UploadedDocument
	imports      map[string]domain.ImportBatch
	accounts     map[string]domain.Account
	transactions map[string]domain.Transaction
	holdings     map[string]domain.HoldingSnapshot
	liabilities  map[string]domain.Liability
	dedupeIndex  map[string]string
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		documents:    map[string]domain.UploadedDocument{},
		imports:      map[string]domain.ImportBatch{},
		accounts:     map[string]domain.Account{},
		transactions: map[string]domain.Transaction{},
		holdings:     map[string]domain.HoldingSnapshot{},
		liabilities:  map[string]domain.Liability{},
		dedupeIndex:  map[string]string{},
	}
}

func (s *MemoryStore) SaveDocumentWithImport(_ context.Context, doc domain.UploadedDocument, batch domain.ImportBatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.documents[doc.ID] = doc
	batch.Summary = summarizeBatch(batch.Items)
	s.imports[batch.ID] = batch
	return nil
}

func (s *MemoryStore) GetDocument(_ context.Context, id string) (domain.UploadedDocument, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	doc, ok := s.documents[id]
	if !ok {
		return domain.UploadedDocument{}, ErrNotFound
	}
	return doc, nil
}

func (s *MemoryStore) GetImportBatch(_ context.Context, id string) (domain.ImportBatch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	batch, ok := s.imports[id]
	if !ok {
		return domain.ImportBatch{}, ErrNotFound
	}
	batch.Summary = summarizeBatch(batch.Items)
	return batch, nil
}

func (s *MemoryStore) UpdateParsedItem(_ context.Context, batchID string, item domain.ParsedItem) (domain.ParsedItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	batch, ok := s.imports[batchID]
	if !ok {
		return domain.ParsedItem{}, ErrNotFound
	}
	if batch.Status == domain.ImportStatusApproved {
		return domain.ParsedItem{}, ErrInvalidStatus
	}
	for i := range batch.Items {
		if batch.Items[i].ID == item.ID {
			item.ImportBatchID = batchID
			item.DocumentID = batch.Items[i].DocumentID
			item.CreatedAt = batch.Items[i].CreatedAt
			item.UpdatedAt = domain.NowString()
			item.Status = domain.ParsedItemStatusCorrected
			if item.Currency == "" {
				item.Currency = domain.CurrencyINR
			}
			item.DedupeKey = finance.DedupeKey(item)
			batch.Items[i] = item
			batch.Summary = summarizeBatch(batch.Items)
			s.imports[batchID] = batch
			return item, nil
		}
	}
	return domain.ParsedItem{}, ErrNotFound
}

func (s *MemoryStore) ApproveImport(_ context.Context, batchID string) (ApprovalResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	batch, ok := s.imports[batchID]
	if !ok {
		return ApprovalResult{}, ErrNotFound
	}
	if batch.Status == domain.ImportStatusApproved {
		return ApprovalResult{Batch: batch}, nil
	}

	now := domain.NowString()
	result := ApprovalResult{Warnings: append([]string{}, batch.Warnings...)}
	for i := range batch.Items {
		item := batch.Items[i]
		if item.Status == domain.ParsedItemStatusSkipped {
			continue
		}
		if item.DedupeKey == "" {
			item.DedupeKey = finance.DedupeKey(item)
		}
		if item.Kind == domain.ItemKindTransaction && item.DedupeKey != "" {
			if existingID, ok := s.dedupeIndex[item.DedupeKey]; ok {
				item.DuplicateOf = existingID
				item.Warnings = appendUnique(item.Warnings, "possible duplicate of approved transaction "+existingID)
				result.Warnings = appendUnique(result.Warnings, "skipped duplicate transaction "+item.ID)
				batch.Items[i] = item
				continue
			}
		}

		account := s.accountForItem(item, now)
		switch item.Kind {
		case domain.ItemKindTransaction:
			tx := domain.Transaction{
				ID:           finance.NewID("txn"),
				AccountID:    account.ID,
				AccountName:  account.Name,
				Date:         item.Date,
				Month:        finance.MonthOf(item.Date),
				Description:  item.Description,
				Merchant:     item.Merchant,
				Category:     item.Category,
				Subcategory:  item.Subcategory,
				Direction:    item.Direction,
				AmountMinor:  item.AmountMinor,
				Currency:     item.Currency,
				BalanceMinor: item.BalanceMinor,
				SourceItemID: item.ID,
				DocumentID:   item.DocumentID,
				DedupeKey:    item.DedupeKey,
				Warnings:     item.Warnings,
				CreatedAt:    now,
			}
			if tx.Month == "" {
				tx.Warnings = appendUnique(tx.Warnings, "missing or invalid transaction date")
			}
			s.transactions[tx.ID] = tx
			if tx.DedupeKey != "" {
				s.dedupeIndex[tx.DedupeKey] = tx.ID
			}
			if tx.BalanceMinor != nil && account.Kind != "credit_card" {
				account.CashBalanceMinor = *tx.BalanceMinor
				account.UpdatedAt = now
				s.accounts[account.ID] = account
			}
			result.Transactions = append(result.Transactions, tx)
		case domain.ItemKindHolding:
			holding := domain.HoldingSnapshot{
				ID:                  finance.NewID("hld"),
				AccountID:           account.ID,
				AccountName:         account.Name,
				AsOfDate:            item.Date,
				InstrumentName:      item.InstrumentName,
				InstrumentSymbol:    item.InstrumentSymbol,
				Quantity:            item.Quantity,
				InvestedAmountMinor: item.InvestedAmountMinor,
				CurrentValueMinor:   item.CurrentValueMinor,
				AllocationClass:     item.AllocationClass,
				Currency:            item.Currency,
				SourceItemID:        item.ID,
				DocumentID:          item.DocumentID,
				CreatedAt:           now,
			}
			s.holdings[holding.ID] = holding
			result.Holdings = append(result.Holdings, holding)
		case domain.ItemKindLiability, domain.ItemKindCreditCardDue:
			amount := item.AmountMinor
			if item.DueAmountMinor > 0 {
				amount = item.DueAmountMinor
			}
			liability := domain.Liability{
				ID:            finance.NewID("lia"),
				AccountID:     account.ID,
				AccountName:   account.Name,
				Kind:          item.Kind,
				AsOfDate:      item.Date,
				DueDate:       item.DueDate,
				AmountMinor:   finance.AbsMinor(amount),
				Currency:      item.Currency,
				PaymentStatus: item.PaymentStatus,
				SourceItemID:  item.ID,
				DocumentID:    item.DocumentID,
				CreatedAt:     now,
			}
			s.liabilities[liability.ID] = liability
			result.Liabilities = append(result.Liabilities, liability)
		}

		item.Status = domain.ParsedItemStatusApproved
		item.UpdatedAt = now
		batch.Items[i] = item
		batch.ApprovedItemIDs = append(batch.ApprovedItemIDs, item.ID)
	}

	batch.Status = domain.ImportStatusApproved
	batch.ApprovedAt = now
	batch.Summary = summarizeBatch(batch.Items)
	s.imports[batchID] = batch
	doc := s.documents[batch.DocumentID]
	doc.Status = domain.DocumentStatusProcessed
	doc.ProcessedAt = now
	s.documents[doc.ID] = doc

	result.Batch = batch
	return result, nil
}

func (s *MemoryStore) ListTransactions(_ context.Context) ([]domain.Transaction, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]domain.Transaction, 0, len(s.transactions))
	for _, tx := range s.transactions {
		out = append(out, tx)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date == out[j].Date {
			return out[i].ID < out[j].ID
		}
		return out[i].Date < out[j].Date
	})
	return out, nil
}

func (s *MemoryStore) ListHoldings(_ context.Context) ([]domain.HoldingSnapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]domain.HoldingSnapshot, 0, len(s.holdings))
	for _, holding := range s.holdings {
		out = append(out, holding)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AsOfDate == out[j].AsOfDate {
			return out[i].InstrumentName < out[j].InstrumentName
		}
		return out[i].AsOfDate < out[j].AsOfDate
	})
	return out, nil
}

func (s *MemoryStore) ListLiabilities(_ context.Context) ([]domain.Liability, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]domain.Liability, 0, len(s.liabilities))
	for _, liability := range s.liabilities {
		out = append(out, liability)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AsOfDate == out[j].AsOfDate {
			return out[i].ID < out[j].ID
		}
		return out[i].AsOfDate < out[j].AsOfDate
	})
	return out, nil
}

func (s *MemoryStore) ListAccounts(_ context.Context) ([]domain.Account, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]domain.Account, 0, len(s.accounts))
	for _, account := range s.accounts {
		out = append(out, account)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *MemoryStore) accountForItem(item domain.ParsedItem, now string) domain.Account {
	name := strings.TrimSpace(item.AccountName)
	if name == "" {
		name = "Default Account"
	}
	kind := strings.TrimSpace(item.AccountKind)
	if kind == "" {
		kind = inferAccountKind(item)
	}
	key := strings.ToLower(kind + ":" + name)
	for _, account := range s.accounts {
		if strings.ToLower(account.Kind+":"+account.Name) == key {
			return account
		}
	}
	account := domain.Account{
		ID:        finance.NewID("acct"),
		Name:      name,
		Kind:      kind,
		Currency:  domain.CurrencyINR,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.accounts[account.ID] = account
	return account
}

func summarizeBatch(items []domain.ParsedItem) domain.ImportBatchSummary {
	var summary domain.ImportBatchSummary
	for _, item := range items {
		summary.TotalItems++
		if item.Status == domain.ParsedItemStatusParsed || item.Status == domain.ParsedItemStatusCorrected {
			summary.NeedsReview++
		}
		if item.Confidence > 0 && item.Confidence < 0.7 {
			summary.LowConfidence++
		}
		if item.DuplicateOf != "" {
			summary.PossibleDupes++
		}
		switch item.Kind {
		case domain.ItemKindTransaction:
			summary.Transactions++
		case domain.ItemKindHolding:
			summary.Holdings++
		case domain.ItemKindLiability:
			summary.Liabilities++
		case domain.ItemKindCreditCardDue:
			summary.CreditCardDues++
		}
	}
	return summary
}

func inferAccountKind(item domain.ParsedItem) string {
	switch item.Kind {
	case domain.ItemKindHolding:
		return "investment"
	case domain.ItemKindCreditCardDue:
		return "credit_card"
	default:
		if strings.Contains(strings.ToLower(item.AccountName), "credit") {
			return "credit_card"
		}
		return "bank"
	}
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}
