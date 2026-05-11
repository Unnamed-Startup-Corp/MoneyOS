package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"moneyos/internal/config"
	"moneyos/internal/store"
)

func TestUploadReviewApproveDashboardFlow(t *testing.T) {
	srv := testServer(t, "")
	body, contentType := multipartCSV(t, "sample.csv", "Date,Narration,Debit,Credit,Balance\n05/05/2026,UPI/SWIGGY/ORDER123,850,,100000\n01/05/2026,Salary ACME,,210000,210000\n")
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/uploads", body)
	req.Header.Set("Content-Type", contentType)
	srv.Routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("upload status = %d body=%s", rr.Code, rr.Body.String())
	}
	var upload struct {
		Import struct {
			ID    string `json:"id"`
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		} `json:"import"`
	}
	if err := json.NewDecoder(rr.Body).Decode(&upload); err != nil {
		t.Fatal(err)
	}
	if upload.Import.ID == "" || len(upload.Import.Items) != 2 {
		t.Fatalf("bad upload response: %+v", upload)
	}

	patch := strings.NewReader(`{"category":"Food","merchant":"Swiggy"}`)
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/v1/imports/"+upload.Import.ID+"/items/"+upload.Import.Items[0].ID, patch)
	req.Header.Set("Content-Type", "application/json")
	srv.Routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("patch status = %d body=%s", rr.Code, rr.Body.String())
	}

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/v1/imports/"+upload.Import.ID+"/approve", nil)
	srv.Routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("approve status = %d body=%s", rr.Code, rr.Body.String())
	}

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/v1/dashboard?month=2026-05", nil)
	srv.Routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("dashboard status = %d body=%s", rr.Code, rr.Body.String())
	}
	var dashboard struct {
		MonthlyCashflow struct {
			IncomeMinor   int64 `json:"income_minor"`
			ExpensesMinor int64 `json:"expenses_minor"`
		} `json:"monthly_cashflow"`
	}
	if err := json.NewDecoder(rr.Body).Decode(&dashboard); err != nil {
		t.Fatal(err)
	}
	if dashboard.MonthlyCashflow.IncomeMinor != 21000000 || dashboard.MonthlyCashflow.ExpensesMinor != 85000 {
		t.Fatalf("cashflow = %+v", dashboard.MonthlyCashflow)
	}
}

func TestAPIKeyRequiredWhenConfigured(t *testing.T) {
	srv := testServer(t, "secret")
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/dashboard?month=2026-05", nil)
	srv.Routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rr.Code)
	}
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/healthz", nil)
	srv.Routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("health should bypass auth, got %d", rr.Code)
	}
}

func testServer(t *testing.T, apiKey string) *Server {
	t.Helper()
	return NewServer(Dependencies{
		Config: config.Config{
			MaxUploadBytes:   1024 * 1024,
			UploadDir:        t.TempDir(),
			SingleUserAPIKey: apiKey,
		},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Store:  store.NewMemoryStore(),
	})
}

func multipartCSV(t *testing.T, filename, contents string) (*bytes.Buffer, string) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(contents)); err != nil {
		t.Fatal(err)
	}
	_ = writer.WriteField("statement_kind", "bank")
	_ = writer.WriteField("account_name", "HDFC")
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body, writer.FormDataContentType()
}
