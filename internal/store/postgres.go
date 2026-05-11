package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"moneyos/internal/domain"
	"moneyos/internal/finance"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &PostgresStore{pool: pool}, nil
}

func (s *PostgresStore) Close() {
	s.pool.Close()
}

func (s *PostgresStore) RunMigrations(ctx context.Context, dir string) error {
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if _, err := s.pool.Exec(ctx, string(data)); err != nil {
			return fmt.Errorf("run migration %s: %w", file, err)
		}
	}
	return nil
}

func (s *PostgresStore) SaveDocumentWithImport(ctx context.Context, doc domain.UploadedDocument, batch domain.ImportBatch) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)

	warnings := mustJSON(doc.Warnings)
	if _, err := tx.Exec(ctx, `
		INSERT INTO uploaded_documents (
			id, original_name, stored_path, content_type, size_bytes, statement_kind,
			account_name, status, warnings, extraction_model, failure_reason, created_at, processed_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
	`, doc.ID, doc.OriginalName, doc.StoredPath, doc.ContentType, doc.SizeBytes, doc.StatementKind,
		doc.AccountName, doc.Status, warnings, nullableString(doc.ExtractionModel), nullableString(doc.FailureReason),
		parseTimeOrNow(doc.CreatedAt), parseOptionalTime(doc.ProcessedAt)); err != nil {
		return err
	}

	batch.Summary = summarizeBatch(batch.Items)
	if _, err := tx.Exec(ctx, `
		INSERT INTO import_batches (id, document_id, status, warnings, approved_item_ids, created_at, approved_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, batch.ID, batch.DocumentID, batch.Status, mustJSON(batch.Warnings), mustJSON(batch.ApprovedItemIDs),
		parseTimeOrNow(batch.CreatedAt), parseOptionalTime(batch.ApprovedAt)); err != nil {
		return err
	}

	for _, item := range batch.Items {
		if err := insertParsedItem(ctx, tx, item); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *PostgresStore) GetDocument(ctx context.Context, id string) (domain.UploadedDocument, error) {
	var doc domain.UploadedDocument
	var warnings []byte
	var extractionModel, failureReason *string
	var createdAt time.Time
	var processedAt *time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT id, original_name, stored_path, content_type, size_bytes, statement_kind,
			account_name, status, warnings, extraction_model, failure_reason, created_at, processed_at
		FROM uploaded_documents
		WHERE id = $1
	`, id).Scan(&doc.ID, &doc.OriginalName, &doc.StoredPath, &doc.ContentType, &doc.SizeBytes,
		&doc.StatementKind, &doc.AccountName, &doc.Status, &warnings, &extractionModel, &failureReason,
		&createdAt, &processedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return domain.UploadedDocument{}, ErrNotFound
		}
		return domain.UploadedDocument{}, err
	}
	doc.Warnings = decodeStrings(warnings)
	doc.ExtractionModel = stringFromPtr(extractionModel)
	doc.FailureReason = stringFromPtr(failureReason)
	doc.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	doc.ProcessedAt = formatOptionalTime(processedAt)
	return doc, nil
}

func (s *PostgresStore) GetImportBatch(ctx context.Context, id string) (domain.ImportBatch, error) {
	batch, err := s.getImportBatch(ctx, s.pool, id)
	if err != nil {
		return domain.ImportBatch{}, err
	}
	return batch, nil
}

func (s *PostgresStore) UpdateParsedItem(ctx context.Context, batchID string, item domain.ParsedItem) (domain.ParsedItem, error) {
	batch, err := s.GetImportBatch(ctx, batchID)
	if err != nil {
		return domain.ParsedItem{}, err
	}
	if batch.Status == domain.ImportStatusApproved {
		return domain.ParsedItem{}, ErrInvalidStatus
	}
	found := false
	for _, existing := range batch.Items {
		if existing.ID == item.ID {
			found = true
			item.DocumentID = existing.DocumentID
			item.CreatedAt = existing.CreatedAt
			break
		}
	}
	if !found {
		return domain.ParsedItem{}, ErrNotFound
	}
	item.ImportBatchID = batchID
	item.Status = domain.ParsedItemStatusCorrected
	item.UpdatedAt = domain.NowString()
	item.DedupeKey = finance.DedupeKey(item)
	if item.Currency == "" {
		item.Currency = domain.CurrencyINR
	}
	if err := updateParsedItem(ctx, s.pool, item); err != nil {
		return domain.ParsedItem{}, err
	}
	return item, nil
}

func (s *PostgresStore) ApproveImport(ctx context.Context, batchID string) (ApprovalResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ApprovalResult{}, err
	}
	defer rollback(ctx, tx)

	batch, err := s.getImportBatch(ctx, tx, batchID)
	if err != nil {
		return ApprovalResult{}, err
	}
	if batch.Status == domain.ImportStatusApproved {
		return ApprovalResult{Batch: batch}, nil
	}

	result := ApprovalResult{Warnings: append([]string{}, batch.Warnings...)}
	now := domain.NowString()
	for i := range batch.Items {
		item := batch.Items[i]
		if item.Status == domain.ParsedItemStatusSkipped {
			continue
		}
		if item.DedupeKey == "" {
			item.DedupeKey = finance.DedupeKey(item)
		}
		if item.Kind == domain.ItemKindTransaction && item.DedupeKey != "" {
			var existingID string
			err := tx.QueryRow(ctx, `SELECT id FROM transactions WHERE dedupe_key = $1`, item.DedupeKey).Scan(&existingID)
			if err == nil {
				item.DuplicateOf = existingID
				item.Warnings = appendUnique(item.Warnings, "possible duplicate of approved transaction "+existingID)
				result.Warnings = appendUnique(result.Warnings, "skipped duplicate transaction "+item.ID)
				batch.Items[i] = item
				if err := updateParsedItem(ctx, tx, item); err != nil {
					return ApprovalResult{}, err
				}
				continue
			}
			if err != pgx.ErrNoRows {
				return ApprovalResult{}, err
			}
		}

		account, err := upsertAccount(ctx, tx, item, now)
		if err != nil {
			return ApprovalResult{}, err
		}
		switch item.Kind {
		case domain.ItemKindTransaction:
			txRow := transactionFromItem(item, account, now)
			if err := insertTransaction(ctx, tx, txRow); err != nil {
				return ApprovalResult{}, err
			}
			result.Transactions = append(result.Transactions, txRow)
		case domain.ItemKindHolding:
			holding := holdingFromItem(item, account, now)
			if err := insertHolding(ctx, tx, holding); err != nil {
				return ApprovalResult{}, err
			}
			result.Holdings = append(result.Holdings, holding)
		case domain.ItemKindLiability, domain.ItemKindCreditCardDue:
			liability := liabilityFromItem(item, account, now)
			if err := insertLiability(ctx, tx, liability); err != nil {
				return ApprovalResult{}, err
			}
			result.Liabilities = append(result.Liabilities, liability)
		}

		item.Status = domain.ParsedItemStatusApproved
		item.UpdatedAt = now
		batch.Items[i] = item
		batch.ApprovedItemIDs = append(batch.ApprovedItemIDs, item.ID)
		if err := updateParsedItem(ctx, tx, item); err != nil {
			return ApprovalResult{}, err
		}
	}

	batch.Status = domain.ImportStatusApproved
	batch.ApprovedAt = now
	batch.Summary = summarizeBatch(batch.Items)
	if _, err := tx.Exec(ctx, `
		UPDATE import_batches
		SET status = $2, approved_item_ids = $3, approved_at = $4
		WHERE id = $1
	`, batch.ID, batch.Status, mustJSON(batch.ApprovedItemIDs), parseTimeOrNow(batch.ApprovedAt)); err != nil {
		return ApprovalResult{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE uploaded_documents
		SET status = $2, processed_at = $3
		WHERE id = $1
	`, batch.DocumentID, domain.DocumentStatusProcessed, parseTimeOrNow(now)); err != nil {
		return ApprovalResult{}, err
	}

	result.Batch = batch
	if err := tx.Commit(ctx); err != nil {
		return ApprovalResult{}, err
	}
	return result, nil
}

func (s *PostgresStore) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, account_id, account_name, tx_date, month, description, merchant,
			category, COALESCE(subcategory, ''), direction, amount_minor, currency, balance_minor,
			source_item_id, document_id, dedupe_key, warnings, created_at
		FROM transactions
		ORDER BY tx_date, id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.Transaction{}
	for rows.Next() {
		var tx domain.Transaction
		var date time.Time
		var createdAt time.Time
		var warnings []byte
		if err := rows.Scan(&tx.ID, &tx.AccountID, &tx.AccountName, &date, &tx.Month, &tx.Description,
			&tx.Merchant, &tx.Category, &tx.Subcategory, &tx.Direction, &tx.AmountMinor, &tx.Currency,
			&tx.BalanceMinor, &tx.SourceItemID, &tx.DocumentID, &tx.DedupeKey, &warnings, &createdAt); err != nil {
			return nil, err
		}
		tx.Date = date.Format("2006-01-02")
		tx.Warnings = decodeStrings(warnings)
		tx.CreatedAt = createdAt.UTC().Format(time.RFC3339)
		out = append(out, tx)
	}
	return out, rows.Err()
}

func (s *PostgresStore) ListHoldings(ctx context.Context) ([]domain.HoldingSnapshot, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, account_id, account_name, as_of_date, instrument_name, COALESCE(instrument_symbol, ''),
			COALESCE(quantity, 0), invested_amount_minor, current_value_minor, allocation_class,
			currency, source_item_id, document_id, created_at
		FROM holding_snapshots
		ORDER BY as_of_date, instrument_name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.HoldingSnapshot{}
	for rows.Next() {
		var holding domain.HoldingSnapshot
		var asOf time.Time
		var createdAt time.Time
		if err := rows.Scan(&holding.ID, &holding.AccountID, &holding.AccountName, &asOf,
			&holding.InstrumentName, &holding.InstrumentSymbol, &holding.Quantity,
			&holding.InvestedAmountMinor, &holding.CurrentValueMinor, &holding.AllocationClass,
			&holding.Currency, &holding.SourceItemID, &holding.DocumentID, &createdAt); err != nil {
			return nil, err
		}
		holding.AsOfDate = asOf.Format("2006-01-02")
		holding.CreatedAt = createdAt.UTC().Format(time.RFC3339)
		out = append(out, holding)
	}
	return out, rows.Err()
}

func (s *PostgresStore) ListLiabilities(ctx context.Context) ([]domain.Liability, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, account_id, account_name, kind, as_of_date, due_date, amount_minor, currency,
			COALESCE(payment_status, ''), source_item_id, document_id, created_at
		FROM liabilities
		ORDER BY as_of_date, id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.Liability{}
	for rows.Next() {
		var liability domain.Liability
		var asOf time.Time
		var dueDate *time.Time
		var createdAt time.Time
		if err := rows.Scan(&liability.ID, &liability.AccountID, &liability.AccountName, &liability.Kind,
			&asOf, &dueDate, &liability.AmountMinor, &liability.Currency, &liability.PaymentStatus,
			&liability.SourceItemID, &liability.DocumentID, &createdAt); err != nil {
			return nil, err
		}
		liability.AsOfDate = asOf.Format("2006-01-02")
		liability.DueDate = formatDateOptional(dueDate)
		liability.CreatedAt = createdAt.UTC().Format(time.RFC3339)
		out = append(out, liability)
	}
	return out, rows.Err()
}

func (s *PostgresStore) ListAccounts(ctx context.Context) ([]domain.Account, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, kind, currency, cash_balance_minor, created_at, updated_at
		FROM accounts
		ORDER BY name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.Account{}
	for rows.Next() {
		var account domain.Account
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&account.ID, &account.Name, &account.Kind, &account.Currency,
			&account.CashBalanceMinor, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		account.CreatedAt = createdAt.UTC().Format(time.RFC3339)
		account.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
		out = append(out, account)
	}
	return out, rows.Err()
}

type dbtx interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (s *PostgresStore) getImportBatch(ctx context.Context, q dbtx, id string) (domain.ImportBatch, error) {
	var batch domain.ImportBatch
	var warnings, approvedIDs []byte
	var createdAt time.Time
	var approvedAt *time.Time
	err := q.QueryRow(ctx, `
		SELECT id, document_id, status, warnings, approved_item_ids, created_at, approved_at
		FROM import_batches
		WHERE id = $1
	`, id).Scan(&batch.ID, &batch.DocumentID, &batch.Status, &warnings, &approvedIDs, &createdAt, &approvedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return domain.ImportBatch{}, ErrNotFound
		}
		return domain.ImportBatch{}, err
	}
	batch.Warnings = decodeStrings(warnings)
	batch.ApprovedItemIDs = decodeStrings(approvedIDs)
	batch.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	batch.ApprovedAt = formatOptionalTime(approvedAt)

	rows, err := q.Query(ctx, `SELECT payload FROM parsed_items WHERE import_batch_id = $1 ORDER BY created_at, id`, id)
	if err != nil {
		return domain.ImportBatch{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return domain.ImportBatch{}, err
		}
		var item domain.ParsedItem
		if err := json.Unmarshal(payload, &item); err != nil {
			return domain.ImportBatch{}, err
		}
		batch.Items = append(batch.Items, item)
	}
	if err := rows.Err(); err != nil {
		return domain.ImportBatch{}, err
	}
	batch.Summary = summarizeBatch(batch.Items)
	return batch, nil
}

func insertParsedItem(ctx context.Context, q dbtx, item domain.ParsedItem) error {
	payload := mustJSON(item)
	_, err := q.Exec(ctx, `
		INSERT INTO parsed_items (
			id, import_batch_id, document_id, kind, status, payload, dedupe_key, duplicate_of,
			confidence, source_type, evidence, warnings, raw, corrected_fields, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
	`, item.ID, item.ImportBatchID, item.DocumentID, item.Kind, item.Status, payload, nullableString(item.DedupeKey),
		nullableString(item.DuplicateOf), item.Confidence, item.SourceType, item.Evidence, mustJSON(item.Warnings),
		mustJSON(item.Raw), mustJSON(item.CorrectedFields), parseTimeOrNow(item.CreatedAt), parseTimeOrNow(item.UpdatedAt))
	return err
}

func updateParsedItem(ctx context.Context, q dbtx, item domain.ParsedItem) error {
	payload := mustJSON(item)
	tag, err := q.Exec(ctx, `
		UPDATE parsed_items
		SET kind = $2, status = $3, payload = $4, dedupe_key = $5, duplicate_of = $6,
			confidence = $7, source_type = $8, evidence = $9, warnings = $10, raw = $11,
			corrected_fields = $12, updated_at = $13
		WHERE id = $1 AND import_batch_id = $14
	`, item.ID, item.Kind, item.Status, payload, nullableString(item.DedupeKey), nullableString(item.DuplicateOf),
		item.Confidence, item.SourceType, item.Evidence, mustJSON(item.Warnings), mustJSON(item.Raw),
		mustJSON(item.CorrectedFields), parseTimeOrNow(item.UpdatedAt), item.ImportBatchID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func upsertAccount(ctx context.Context, q dbtx, item domain.ParsedItem, now string) (domain.Account, error) {
	name := item.AccountName
	if name == "" {
		name = "Default Account"
	}
	kind := item.AccountKind
	if kind == "" {
		kind = inferAccountKind(item)
	}
	var account domain.Account
	var createdAt, updatedAt time.Time
	err := q.QueryRow(ctx, `
		INSERT INTO accounts (id, name, kind, currency, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$5)
		ON CONFLICT (name, kind) DO UPDATE SET updated_at = EXCLUDED.updated_at
		RETURNING id, name, kind, currency, cash_balance_minor, created_at, updated_at
	`, finance.NewID("acct"), name, kind, domain.CurrencyINR, parseTimeOrNow(now)).
		Scan(&account.ID, &account.Name, &account.Kind, &account.Currency, &account.CashBalanceMinor, &createdAt, &updatedAt)
	if err != nil {
		return domain.Account{}, err
	}
	account.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	account.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return account, nil
}

func transactionFromItem(item domain.ParsedItem, account domain.Account, now string) domain.Transaction {
	return domain.Transaction{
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
}

func insertTransaction(ctx context.Context, q dbtx, tx domain.Transaction) error {
	_, err := q.Exec(ctx, `
		INSERT INTO transactions (
			id, account_id, account_name, tx_date, month, description, merchant, category,
			subcategory, direction, amount_minor, currency, balance_minor, source_item_id,
			document_id, dedupe_key, warnings, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
	`, tx.ID, tx.AccountID, tx.AccountName, tx.Date, tx.Month, tx.Description, tx.Merchant, tx.Category,
		nullableString(tx.Subcategory), tx.Direction, tx.AmountMinor, tx.Currency, tx.BalanceMinor,
		tx.SourceItemID, tx.DocumentID, tx.DedupeKey, mustJSON(tx.Warnings), parseTimeOrNow(tx.CreatedAt))
	if err != nil {
		return err
	}
	if tx.BalanceMinor != nil {
		_, err = q.Exec(ctx, `UPDATE accounts SET cash_balance_minor = $2, updated_at = $3 WHERE id = $1 AND kind <> 'credit_card'`,
			tx.AccountID, *tx.BalanceMinor, parseTimeOrNow(tx.CreatedAt))
	}
	return err
}

func holdingFromItem(item domain.ParsedItem, account domain.Account, now string) domain.HoldingSnapshot {
	return domain.HoldingSnapshot{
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
}

func insertHolding(ctx context.Context, q dbtx, holding domain.HoldingSnapshot) error {
	_, err := q.Exec(ctx, `
		INSERT INTO holding_snapshots (
			id, account_id, account_name, as_of_date, instrument_name, instrument_symbol,
			quantity, invested_amount_minor, current_value_minor, allocation_class, currency,
			source_item_id, document_id, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
	`, holding.ID, holding.AccountID, holding.AccountName, holding.AsOfDate, holding.InstrumentName,
		nullableString(holding.InstrumentSymbol), holding.Quantity, holding.InvestedAmountMinor,
		holding.CurrentValueMinor, holding.AllocationClass, holding.Currency, holding.SourceItemID,
		holding.DocumentID, parseTimeOrNow(holding.CreatedAt))
	return err
}

func liabilityFromItem(item domain.ParsedItem, account domain.Account, now string) domain.Liability {
	amount := item.AmountMinor
	if item.DueAmountMinor > 0 {
		amount = item.DueAmountMinor
	}
	return domain.Liability{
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
}

func insertLiability(ctx context.Context, q dbtx, liability domain.Liability) error {
	_, err := q.Exec(ctx, `
		INSERT INTO liabilities (
			id, account_id, account_name, kind, as_of_date, due_date, amount_minor, currency,
			payment_status, source_item_id, document_id, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
	`, liability.ID, liability.AccountID, liability.AccountName, liability.Kind, liability.AsOfDate,
		nullableDate(liability.DueDate), liability.AmountMinor, liability.Currency, nullableString(liability.PaymentStatus),
		liability.SourceItemID, liability.DocumentID, parseTimeOrNow(liability.CreatedAt))
	return err
}

func rollback(ctx context.Context, tx pgx.Tx) {
	_ = tx.Rollback(ctx)
}

func mustJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		return []byte("null")
	}
	return data
}

func decodeStrings(data []byte) []string {
	var out []string
	_ = json.Unmarshal(data, &out)
	return out
}

func parseTimeOrNow(value string) time.Time {
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed
	}
	return time.Now().UTC()
}

func parseOptionalTime(value string) *time.Time {
	if value == "" {
		return nil
	}
	parsed := parseTimeOrNow(value)
	return &parsed
}

func formatOptionalTime(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func formatDateOptional(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.Format("2006-01-02")
}

func nullableString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func nullableDate(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func stringFromPtr(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
