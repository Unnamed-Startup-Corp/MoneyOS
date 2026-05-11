CREATE TABLE IF NOT EXISTS accounts (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    kind TEXT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'INR',
    cash_balance_minor BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (name, kind)
);

CREATE TABLE IF NOT EXISTS uploaded_documents (
    id TEXT PRIMARY KEY,
    original_name TEXT NOT NULL,
    stored_path TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size_bytes BIGINT NOT NULL,
    statement_kind TEXT NOT NULL,
    account_name TEXT NOT NULL,
    status TEXT NOT NULL,
    warnings JSONB NOT NULL DEFAULT '[]',
    extraction_model TEXT,
    failure_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS import_batches (
    id TEXT PRIMARY KEY,
    document_id TEXT NOT NULL REFERENCES uploaded_documents(id),
    status TEXT NOT NULL,
    warnings JSONB NOT NULL DEFAULT '[]',
    approved_item_ids JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    approved_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS parsed_items (
    id TEXT PRIMARY KEY,
    import_batch_id TEXT NOT NULL REFERENCES import_batches(id),
    document_id TEXT NOT NULL REFERENCES uploaded_documents(id),
    kind TEXT NOT NULL,
    status TEXT NOT NULL,
    payload JSONB NOT NULL,
    dedupe_key TEXT,
    duplicate_of TEXT,
    confidence NUMERIC NOT NULL DEFAULT 0,
    source_type TEXT NOT NULL,
    evidence TEXT,
    warnings JSONB NOT NULL DEFAULT '[]',
    raw JSONB NOT NULL DEFAULT '{}',
    corrected_fields JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_parsed_items_import_batch ON parsed_items(import_batch_id);
CREATE INDEX IF NOT EXISTS idx_parsed_items_dedupe ON parsed_items(dedupe_key);

CREATE TABLE IF NOT EXISTS transactions (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id),
    account_name TEXT NOT NULL,
    tx_date DATE NOT NULL,
    month TEXT NOT NULL,
    description TEXT NOT NULL,
    merchant TEXT NOT NULL,
    category TEXT NOT NULL,
    subcategory TEXT,
    direction TEXT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'INR',
    balance_minor BIGINT,
    source_item_id TEXT NOT NULL REFERENCES parsed_items(id),
    document_id TEXT NOT NULL REFERENCES uploaded_documents(id),
    dedupe_key TEXT NOT NULL UNIQUE,
    warnings JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_transactions_month ON transactions(month);
CREATE INDEX IF NOT EXISTS idx_transactions_merchant ON transactions(merchant);
CREATE INDEX IF NOT EXISTS idx_transactions_category ON transactions(category);

CREATE TABLE IF NOT EXISTS holding_snapshots (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id),
    account_name TEXT NOT NULL,
    as_of_date DATE NOT NULL,
    instrument_name TEXT NOT NULL,
    instrument_symbol TEXT,
    quantity NUMERIC,
    invested_amount_minor BIGINT NOT NULL DEFAULT 0,
    current_value_minor BIGINT NOT NULL DEFAULT 0,
    allocation_class TEXT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'INR',
    source_item_id TEXT NOT NULL REFERENCES parsed_items(id),
    document_id TEXT NOT NULL REFERENCES uploaded_documents(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_holding_snapshots_as_of ON holding_snapshots(as_of_date);

CREATE TABLE IF NOT EXISTS liabilities (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id),
    account_name TEXT NOT NULL,
    kind TEXT NOT NULL,
    as_of_date DATE NOT NULL,
    due_date DATE,
    amount_minor BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'INR',
    payment_status TEXT,
    source_item_id TEXT NOT NULL REFERENCES parsed_items(id),
    document_id TEXT NOT NULL REFERENCES uploaded_documents(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS merchant_category_overrides (
    merchant_key TEXT PRIMARY KEY,
    merchant_name TEXT NOT NULL,
    category TEXT NOT NULL,
    subcategory TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

