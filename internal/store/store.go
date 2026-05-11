package store

import (
	"context"
	"errors"

	"moneyos/internal/domain"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrConflict      = errors.New("conflict")
	ErrInvalidStatus = errors.New("invalid status")
)

type Store interface {
	SaveDocumentWithImport(ctx context.Context, doc domain.UploadedDocument, batch domain.ImportBatch) error
	GetDocument(ctx context.Context, id string) (domain.UploadedDocument, error)
	GetImportBatch(ctx context.Context, id string) (domain.ImportBatch, error)
	UpdateParsedItem(ctx context.Context, batchID string, item domain.ParsedItem) (domain.ParsedItem, error)
	ApproveImport(ctx context.Context, batchID string) (ApprovalResult, error)
	ListTransactions(ctx context.Context) ([]domain.Transaction, error)
	ListHoldings(ctx context.Context) ([]domain.HoldingSnapshot, error)
	ListLiabilities(ctx context.Context) ([]domain.Liability, error)
	ListAccounts(ctx context.Context) ([]domain.Account, error)
}

type ApprovalResult struct {
	Batch        domain.ImportBatch       `json:"batch"`
	Transactions []domain.Transaction     `json:"transactions"`
	Holdings     []domain.HoldingSnapshot `json:"holdings"`
	Liabilities  []domain.Liability       `json:"liabilities"`
	Warnings     []string                 `json:"warnings,omitempty"`
}
