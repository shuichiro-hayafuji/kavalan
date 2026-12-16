-- 同じ所有者の直前の版を参照する。最初の行だけが操作IDを持たない。
CREATE TABLE records (
    owner_id uuid NOT NULL REFERENCES owners(id),
    revision bigint NOT NULL CHECK (revision > 0),
    previous_revision bigint GENERATED ALWAYS AS
        (CASE WHEN revision > 1 THEN revision - 1 END) STORED,
    operation_id text,
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (owner_id, revision),
    UNIQUE (owner_id, operation_id),
    FOREIGN KEY (owner_id, previous_revision) REFERENCES records(owner_id, revision),
    CHECK ((revision = 1) = (operation_id IS NULL)),
    CHECK (operation_id IS NULL OR (btrim(operation_id) <> '' AND octet_length(operation_id) BETWEEN 1 AND 128))
);
