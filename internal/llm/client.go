package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client interface {
	ExtractFinancialItems(ctx context.Context, req ExtractionRequest) (ExtractionResponse, error)
	GenerateInsight(ctx context.Context, req InsightRequest) (InsightResponse, error)
}

type OpenAIConfig struct {
	APIKey          string
	BaseURL         string
	ExtractionModel string
	InsightModel    string
	Timeout         time.Duration
}

type OpenAIClient struct {
	cfg        OpenAIConfig
	httpClient *http.Client
}

func NewOpenAIClient(cfg OpenAIConfig) *OpenAIClient {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.openai.com/v1"
	}
	if cfg.ExtractionModel == "" {
		cfg.ExtractionModel = "gpt-5.4-mini"
	}
	if cfg.InsightModel == "" {
		cfg.InsightModel = "gpt-5.5"
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 60 * time.Second
	}
	return &OpenAIClient{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: cfg.Timeout},
	}
}

func (c *OpenAIClient) ExtractionModel() string {
	return c.cfg.ExtractionModel
}

func (c *OpenAIClient) InsightModel() string {
	return c.cfg.InsightModel
}

func (c *OpenAIClient) ExtractFinancialItems(ctx context.Context, req ExtractionRequest) (ExtractionResponse, error) {
	if strings.TrimSpace(c.cfg.APIKey) == "" {
		return ExtractionResponse{}, errors.New("OPENAI_API_KEY is not configured")
	}
	prompt := buildExtractionPrompt(req)
	resp, err := c.responsesJSON(ctx, c.cfg.ExtractionModel, prompt, extractionSchema())
	if err != nil {
		return ExtractionResponse{}, err
	}
	var out ExtractionResponse
	if err := json.Unmarshal([]byte(resp), &out); err != nil {
		return ExtractionResponse{}, fmt.Errorf("decode extraction response: %w", err)
	}
	return out, nil
}

func (c *OpenAIClient) GenerateInsight(ctx context.Context, req InsightRequest) (InsightResponse, error) {
	if strings.TrimSpace(c.cfg.APIKey) == "" {
		return InsightResponse{}, errors.New("OPENAI_API_KEY is not configured")
	}
	promptBytes, _ := json.MarshalIndent(req, "", "  ")
	prompt := "You are MoneyOS, an India-first personal finance assistant. Use only the supplied deterministic metrics. Do not provide investment buy/sell advice, tax advice, or guarantees. Answer concisely and include important caveats.\n\n" + string(promptBytes)
	resp, err := c.responsesText(ctx, c.cfg.InsightModel, prompt)
	if err != nil {
		return InsightResponse{}, err
	}
	return InsightResponse{Answer: strings.TrimSpace(resp), Model: c.cfg.InsightModel}, nil
}

func (c *OpenAIClient) responsesText(ctx context.Context, model, prompt string) (string, error) {
	body := map[string]any{
		"model": model,
		"input": []map[string]any{
			{
				"role": "user",
				"content": []map[string]string{
					{"type": "input_text", "text": prompt},
				},
			},
		},
	}
	raw, err := c.doResponses(ctx, body)
	if err != nil {
		return "", err
	}
	return extractResponseText(raw)
}

func (c *OpenAIClient) responsesJSON(ctx context.Context, model, prompt string, schema map[string]any) (string, error) {
	body := map[string]any{
		"model": model,
		"input": []map[string]any{
			{
				"role": "user",
				"content": []map[string]string{
					{"type": "input_text", "text": prompt},
				},
			},
		},
		"text": map[string]any{
			"format": map[string]any{
				"type":   "json_schema",
				"name":   "moneyos_extraction",
				"schema": schema,
				"strict": true,
			},
		},
	}
	raw, err := c.doResponses(ctx, body)
	if err != nil {
		return "", err
	}
	return extractResponseText(raw)
}

func (c *OpenAIClient) doResponses(ctx context.Context, body map[string]any) (map[string]any, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/responses", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("openai responses api returned %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	var decoded map[string]any
	if err := json.Unmarshal(respBody, &decoded); err != nil {
		return nil, err
	}
	return decoded, nil
}

func extractResponseText(raw map[string]any) (string, error) {
	if text, ok := raw["output_text"].(string); ok && strings.TrimSpace(text) != "" {
		return text, nil
	}
	output, _ := raw["output"].([]any)
	for _, item := range output {
		itemMap, _ := item.(map[string]any)
		content, _ := itemMap["content"].([]any)
		for _, contentItem := range content {
			contentMap, _ := contentItem.(map[string]any)
			if text, ok := contentMap["text"].(string); ok && strings.TrimSpace(text) != "" {
				return text, nil
			}
		}
	}
	return "", errors.New("response did not contain output text")
}

func buildExtractionPrompt(req ExtractionRequest) string {
	payload, _ := json.MarshalIndent(req, "", "  ")
	return `Extract personal-finance data from this uploaded statement for MoneyOS.

Rules:
- India/INR-first. Use currency INR unless the document explicitly says otherwise.
- Return debits/expenses as negative amount_minor and credits/income as positive amount_minor.
- amount_minor is paise, so INR 123.45 is 12345.
- Normalize dates to YYYY-MM-DD. If a date is missing, leave it blank and add a warning.
- Use transaction, holding, liability, or credit_card_due item kinds.
- Include evidence copied from the source row/text.
- Do not invent data that is not present.

Input:` + "\n" + string(payload)
}

func extractionSchema() map[string]any {
	item := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"kind":                  map[string]any{"type": "string"},
			"account_name":          map[string]any{"type": "string"},
			"account_kind":          map[string]any{"type": "string"},
			"date":                  map[string]any{"type": "string"},
			"description":           map[string]any{"type": "string"},
			"merchant":              map[string]any{"type": "string"},
			"category":              map[string]any{"type": "string"},
			"subcategory":           map[string]any{"type": "string"},
			"direction":             map[string]any{"type": "string"},
			"amount_minor":          map[string]any{"type": "integer"},
			"currency":              map[string]any{"type": "string"},
			"balance_minor":         map[string]any{"type": "integer"},
			"instrument_name":       map[string]any{"type": "string"},
			"instrument_symbol":     map[string]any{"type": "string"},
			"quantity":              map[string]any{"type": "number"},
			"invested_amount_minor": map[string]any{"type": "integer"},
			"current_value_minor":   map[string]any{"type": "integer"},
			"allocation_class":      map[string]any{"type": "string"},
			"due_date":              map[string]any{"type": "string"},
			"due_amount_minor":      map[string]any{"type": "integer"},
			"payment_status":        map[string]any{"type": "string"},
			"confidence":            map[string]any{"type": "number"},
			"evidence":              map[string]any{"type": "string"},
			"warnings":              map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		},
		"required": []string{"kind", "date", "description", "amount_minor", "currency", "confidence", "evidence", "warnings"},
	}
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"items":    map[string]any{"type": "array", "items": item},
			"warnings": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		},
		"required": []string{"items", "warnings"},
	}
}
