package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"moneyos/internal/analytics"
	"moneyos/internal/assistant"
	"moneyos/internal/config"
	"moneyos/internal/domain"
	"moneyos/internal/finance"
	"moneyos/internal/ingest"
	"moneyos/internal/llm"
	"moneyos/internal/reports"
	"moneyos/internal/store"
)

type Dependencies struct {
	Config config.Config
	Logger *slog.Logger
	Store  store.Store
	LLM    llm.Client
}

type Server struct {
	cfg       config.Config
	logger    *slog.Logger
	store     store.Store
	parser    ingest.Parser
	analytics analytics.Service
	assistant assistant.Service
	reports   reports.Service
}

func NewServer(deps Dependencies) *Server {
	analyticsSvc := analytics.Service{Store: deps.Store}
	return &Server{
		cfg:       deps.Config,
		logger:    deps.Logger,
		store:     deps.Store,
		parser:    ingest.Parser{LLM: deps.LLM},
		analytics: analyticsSvc,
		assistant: assistant.Service{Store: deps.Store, Analytics: analyticsSvc, LLM: deps.LLM},
		reports:   reports.Service{Analytics: analyticsSvc, LLM: deps.LLM},
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /openapi.yaml", s.openapi)
	mux.HandleFunc("POST /v1/uploads", s.upload)
	mux.HandleFunc("GET /v1/imports/{id}", s.getImport)
	mux.HandleFunc("PATCH /v1/imports/{id}/items/{itemID}", s.updateImportItem)
	mux.HandleFunc("POST /v1/imports/{id}/approve", s.approveImport)
	mux.HandleFunc("GET /v1/dashboard", s.dashboard)
	mux.HandleFunc("POST /v1/assistant/query", s.assistantQuery)
	mux.HandleFunc("POST /v1/reports/monthly", s.monthlyReport)
	return s.recover(s.authenticate(s.logRequests(mux)))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) openapi(w http.ResponseWriter, r *http.Request) {
	data, err := os.ReadFile("docs/openapi.yaml")
	if err != nil {
		writeError(w, http.StatusNotFound, "openapi spec not found")
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUploadBytes)
	if err := r.ParseMultipartForm(s.cfg.MaxUploadBytes); err != nil {
		writeError(w, http.StatusBadRequest, "invalid multipart upload or file too large")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file field is required")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, s.cfg.MaxUploadBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "could not read upload")
		return
	}
	if int64(len(data)) > s.cfg.MaxUploadBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "upload exceeds maximum size")
		return
	}

	contentType := ingest.DetectContentType(header.Filename, data)
	if !ingest.SupportedFile(header.Filename, contentType) {
		writeError(w, http.StatusUnsupportedMediaType, "supported files are CSV and digital PDF")
		return
	}

	docID := finance.NewID("doc")
	storedName := docID + "_" + safeFilename(header.Filename)
	storedPath := filepath.Join(s.cfg.UploadDir, storedName)
	if err := os.MkdirAll(s.cfg.UploadDir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create upload directory")
		return
	}
	if err := os.WriteFile(storedPath, data, 0o600); err != nil {
		writeError(w, http.StatusInternalServerError, "could not store upload")
		return
	}

	doc := domain.UploadedDocument{
		ID:            docID,
		OriginalName:  header.Filename,
		StoredPath:    storedPath,
		ContentType:   contentType,
		SizeBytes:     int64(len(data)),
		StatementKind: strings.TrimSpace(r.FormValue("statement_kind")),
		AccountName:   strings.TrimSpace(r.FormValue("account_name")),
		Status:        domain.DocumentStatusUploaded,
		CreatedAt:     domain.NowString(),
	}
	if doc.StatementKind == "" {
		doc.StatementKind = "bank"
	}
	if doc.AccountName == "" {
		doc.AccountName = "Default Account"
	}

	parseResult := s.parser.Parse(r.Context(), ingest.ParseRequest{
		DocumentID:    doc.ID,
		FileName:      header.Filename,
		ContentType:   contentType,
		StatementKind: doc.StatementKind,
		AccountName:   doc.AccountName,
		Data:          data,
	})
	doc.Warnings = append(doc.Warnings, parseResult.Warnings...)
	if parseResult.Model != "" {
		doc.ExtractionModel = parseResult.Model
	}
	batch := domain.ImportBatch{
		ID:         parseResult.BatchID,
		DocumentID: doc.ID,
		Status:     domain.ImportStatusNeedsReview,
		Items:      parseResult.Items,
		Warnings:   parseResult.Warnings,
		CreatedAt:  domain.NowString(),
	}
	if len(parseResult.Items) == 0 {
		batch.Warnings = append(batch.Warnings, "no parsed items; upload is stored for audit but needs a richer parser/OCR")
	}
	if err := s.store.SaveDocumentWithImport(r.Context(), doc, batch); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save import")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"document": doc, "import": batch})
}

func (s *Server) getImport(w http.ResponseWriter, r *http.Request) {
	batch, err := s.store.GetImportBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (s *Server) updateImportItem(w http.ResponseWriter, r *http.Request) {
	batch, err := s.store.GetImportBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	itemID := r.PathValue("itemID")
	var patch map[string]any
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	var item domain.ParsedItem
	found := false
	for _, existing := range batch.Items {
		if existing.ID == itemID {
			item = existing
			found = true
			break
		}
	}
	if !found {
		writeError(w, http.StatusNotFound, "item not found")
		return
	}
	applyParsedItemPatch(&item, patch)
	item.CorrectedFields = correctedFieldNames(patch)
	updated, err := s.store.UpdateParsedItem(r.Context(), batch.ID, item)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) approveImport(w http.ResponseWriter, r *http.Request) {
	result, err := s.store.ApproveImport(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	if month != "" && len(month) != 7 {
		writeError(w, http.StatusBadRequest, "month must be YYYY-MM")
		return
	}
	dashboard, err := s.analytics.Dashboard(r.Context(), month)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not build dashboard")
		return
	}
	writeJSON(w, http.StatusOK, dashboard)
}

func (s *Server) assistantQuery(w http.ResponseWriter, r *http.Request) {
	var req domain.AssistantQueryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if strings.TrimSpace(req.Question) == "" {
		writeError(w, http.StatusBadRequest, "question is required")
		return
	}
	resp, err := s.assistant.Answer(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not answer question")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) monthlyReport(w http.ResponseWriter, r *http.Request) {
	var req domain.MonthlyReportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.Month == "" || len(req.Month) != 7 {
		writeError(w, http.StatusBadRequest, "month is required as YYYY-MM")
		return
	}
	report, err := s.reports.Monthly(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not generate report")
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.SingleUserAPIKey == "" || r.URL.Path == "/healthz" || r.URL.Path == "/openapi.yaml" {
			next.ServeHTTP(w, r)
			return
		}
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" {
			token = r.Header.Get("X-MoneyOS-API-Key")
		}
		if token != s.cfg.SingleUserAPIKey {
			writeError(w, http.StatusUnauthorized, "missing or invalid api key")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				if s.logger != nil {
					s.logger.Error("request panic", "error", recovered, "path", r.URL.Path)
				}
				writeError(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, store.ErrInvalidStatus):
		writeError(w, http.StatusConflict, "invalid status")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict")
	default:
		writeError(w, http.StatusInternalServerError, "storage error")
	}
}

func applyParsedItemPatch(item *domain.ParsedItem, patch map[string]any) {
	for key, value := range patch {
		switch key {
		case "kind":
			item.Kind = stringValue(value, item.Kind)
		case "account_name":
			item.AccountName = stringValue(value, item.AccountName)
		case "account_kind":
			item.AccountKind = stringValue(value, item.AccountKind)
		case "date":
			item.Date = stringValue(value, item.Date)
		case "description":
			item.Description = stringValue(value, item.Description)
		case "merchant":
			item.Merchant = stringValue(value, item.Merchant)
		case "category":
			item.Category = stringValue(value, item.Category)
		case "subcategory":
			item.Subcategory = stringValue(value, item.Subcategory)
		case "direction":
			item.Direction = stringValue(value, item.Direction)
		case "amount_minor":
			item.AmountMinor = int64Value(value, item.AmountMinor)
		case "currency":
			item.Currency = stringValue(value, item.Currency)
		case "instrument_name":
			item.InstrumentName = stringValue(value, item.InstrumentName)
		case "instrument_symbol":
			item.InstrumentSymbol = stringValue(value, item.InstrumentSymbol)
		case "quantity":
			item.Quantity = float64Value(value, item.Quantity)
		case "invested_amount_minor":
			item.InvestedAmountMinor = int64Value(value, item.InvestedAmountMinor)
		case "current_value_minor":
			item.CurrentValueMinor = int64Value(value, item.CurrentValueMinor)
		case "allocation_class":
			item.AllocationClass = stringValue(value, item.AllocationClass)
		case "due_date":
			item.DueDate = stringValue(value, item.DueDate)
		case "due_amount_minor":
			item.DueAmountMinor = int64Value(value, item.DueAmountMinor)
		case "payment_status":
			item.PaymentStatus = stringValue(value, item.PaymentStatus)
		case "status":
			item.Status = stringValue(value, item.Status)
		}
	}
}

func correctedFieldNames(patch map[string]any) []string {
	out := make([]string, 0, len(patch))
	for key := range patch {
		out = append(out, key)
	}
	return out
}

func stringValue(value any, fallback string) string {
	if typed, ok := value.(string); ok {
		return typed
	}
	return fallback
}

func int64Value(value any, fallback int64) int64 {
	switch typed := value.(type) {
	case float64:
		return int64(typed)
	case int64:
		return typed
	case json.Number:
		parsed, err := typed.Int64()
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func float64Value(value any, fallback float64) float64 {
	if typed, ok := value.(float64); ok {
		return typed
	}
	return fallback
}

func safeFilename(name string) string {
	base := filepath.Base(name)
	base = strings.ReplaceAll(base, "\\", "_")
	base = strings.ReplaceAll(base, "/", "_")
	base = strings.TrimSpace(base)
	if base == "" || base == "." {
		return "upload"
	}
	var b strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func RequestContext(r *http.Request) context.Context {
	return r.Context()
}
