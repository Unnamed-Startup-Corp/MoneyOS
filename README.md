# MoneyOS

MoneyOS is a single-user, India/INR-first personal finance backend. It ingests statements, creates an auditable review queue, commits approved transactions into a ledger, and exposes dashboard, assistant, and monthly report APIs.

## Backend V1

- Go REST API with no runtime framework dependency.
- CSV upload and local parsing for bank/card style statements.
- Digital PDF upload with best-effort text extraction and an OCR-ready parser boundary.
- Optional OpenAI extraction and insights via the Responses API.
- Review/correction flow before data enters the canonical ledger.
- Dashboard analytics: net worth, cashflow, savings rate, top categories, merchants, recurring payments, credit card dues, investments, and unusual expenses.
- Insights-only AI assistant with deterministic fallback answers.
- Monthly report generation.
- Postgres migration and Docker Compose; set `DATABASE_URL` for durable storage, or leave it empty for in-memory local development.

## Run Locally

```powershell
go test ./...
go run ./cmd/moneyos-api
```

The API listens on `http://localhost:8080` by default.

## Run With Docker

Create a private `.env` file from `.env.example` and put your real `DATABASE_URL`, `MONEYOS_API_KEY`, and `OPENAI_API_KEY` there. When using Cloud SQL Auth Proxy from Docker on Windows, use `host.docker.internal` instead of `127.0.0.1` in `DATABASE_URL`.

```powershell
copy .env.example .env
docker compose up --build api
```

If port `8080` is already in use on your machine, set a different host port in `.env`:

```env
MONEYOS_HOST_PORT=8081
```

Then open `http://localhost:8081/healthz`.

For Cloud SQL Auth Proxy, keep the proxy running in another terminal:

```powershell
cloud-sql-proxy.exe --address 0.0.0.0 --port 5432 PROJECT:REGION:INSTANCE
```

If you want the old local Postgres container instead of GCP Cloud SQL:

```powershell
$env:DATABASE_URL = "postgres://moneyos:moneyos@postgres:5432/moneyos?sslmode=disable"
docker compose --profile local-db up --build api postgres
```

If `MONEYOS_API_KEY` is set, pass it with:

```powershell
$headers = @{ "X-MoneyOS-API-Key" = "dev-moneyos-key" }
```

## Upload A Statement

```powershell
curl.exe -X POST http://localhost:8080/v1/uploads `
  -H "X-MoneyOS-API-Key: dev-moneyos-key" `
  -F "statement_kind=bank" `
  -F "account_name=HDFC Savings" `
  -F "file=@sample.csv"
```

Review parsed items:

```powershell
curl.exe http://localhost:8080/v1/imports/{import_id} -H "X-MoneyOS-API-Key: dev-moneyos-key"
```

Correct one item:

```powershell
curl.exe -X PATCH http://localhost:8080/v1/imports/{import_id}/items/{item_id} `
  -H "Content-Type: application/json" `
  -H "X-MoneyOS-API-Key: dev-moneyos-key" `
  -d '{"category":"Food","merchant":"Swiggy"}'
```

Approve the import:

```powershell
curl.exe -X POST http://localhost:8080/v1/imports/{import_id}/approve -H "X-MoneyOS-API-Key: dev-moneyos-key"
```

## Useful Endpoints

- `GET /openapi.yaml`
- `POST /v1/uploads`
- `GET /v1/imports/{id}`
- `PATCH /v1/imports/{id}/items/{itemID}`
- `POST /v1/imports/{id}/approve`
- `GET /v1/dashboard?month=2026-05`
- `POST /v1/assistant/query`
- `POST /v1/reports/monthly`

## OpenAI Configuration

Set `OPENAI_API_KEY` to enable LLM extraction and richer assistant/report prose.

Defaults:

- `OPENAI_EXTRACTION_MODEL=gpt-5.4-mini`
- `OPENAI_INSIGHT_MODEL=gpt-5.5`

Without an API key, CSV uploads still work through the local parser and assistant/report endpoints return deterministic answers.
