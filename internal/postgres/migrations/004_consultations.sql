CREATE TABLE consultations (
    owner_id uuid NOT NULL REFERENCES owners(id),
    thread_id text NOT NULL CHECK (octet_length(thread_id) BETWEEN 1 AND 128),
    book_version text NOT NULL CHECK (book_version <> ''),
    turn bigint NOT NULL CHECK (turn > 0),
    expires_at timestamptz NOT NULL,
    context_data jsonb NOT NULL CHECK (jsonb_typeof(context_data)='object'),
    PRIMARY KEY (owner_id,thread_id)
);
CREATE INDEX consultation_expiry ON consultations(owner_id,expires_at);

-- 外部操作の経過は会話の期限や家計の版に依存しない。
ALTER TABLE owners
    ADD COLUMN queue_revision bigint NOT NULL DEFAULT 0 CHECK(queue_revision>=0),
    ADD COLUMN queue_data jsonb,
    ADD CONSTRAINT queue_state CHECK (
        (queue_revision=0 AND queue_data IS NULL) OR
        (queue_revision>0 AND queue_data IS NOT NULL AND jsonb_typeof(queue_data)='object')
    );
