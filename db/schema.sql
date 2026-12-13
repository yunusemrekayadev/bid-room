CREATE TABLE IF NOT EXISTS tender (
    id text PRIMARY KEY,
    title_en text NOT NULL,
    title_tr text NOT NULL,
    description_en text NOT NULL,
    description_tr text NOT NULL,
    closes_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS sealed_bid (
    id uuid PRIMARY KEY,
    tender_id text NOT NULL REFERENCES tender(id),
    bidder text NOT NULL CHECK (bidder IN ('cedar', 'quill')),
    received_at timestamptz NOT NULL,
    ciphertext bytea NOT NULL CHECK (octet_length(ciphertext) > 28),
    fingerprint bytea NOT NULL CHECK (octet_length(fingerprint) = 32),
    UNIQUE (tender_id, bidder)
);

CREATE TABLE IF NOT EXISTS audit_event (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tender_id text NOT NULL REFERENCES tender(id),
    actor text NOT NULL,
    action text NOT NULL CHECK (action IN ('bid_received', 'review_opened')),
    receipt_id uuid REFERENCES sealed_bid(id),
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS audit_tender_idx ON audit_event (tender_id, id);
