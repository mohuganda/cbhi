-- Stores the outcome of requests sent with an Idempotency-Key header so that a
-- retried request returns the original response instead of running again.
-- IF NOT EXISTS keeps this safe on databases where the earlier hand-applied
-- 20261125_idempotency_keys.sql already created the table.
CREATE TABLE IF NOT EXISTS idempotency_key (
    id bigserial PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    idempotency_key varchar(255) NOT NULL CHECK (length(idempotency_key) > 0),
    request_method varchar(10) NOT NULL,
    request_path text NOT NULL,
    request_hash char(64) NOT NULL,
    status varchar(20) NOT NULL CHECK (status IN ('IN_PROGRESS', 'COMPLETED')),
    lock_token varchar(64) NOT NULL,
    locked_until timestamptz,
    response_status integer CHECK (response_status BETWEEN 100 AND 599),
    response_headers jsonb,
    response_body bytea,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    completed_at timestamptz,
    expires_at timestamptz NOT NULL,
    UNIQUE (user_id, idempotency_key),
    CHECK (
        (status = 'IN_PROGRESS' AND locked_until IS NOT NULL AND response_status IS NULL)
        OR (status = 'COMPLETED' AND response_status IS NOT NULL AND response_body IS NOT NULL)
    )
);
CREATE INDEX IF NOT EXISTS idempotency_key_expires_at_idx ON idempotency_key (expires_at);
