CREATE TABLE record_photos (
    owner_id uuid NOT NULL,
    revision bigint NOT NULL,
    original bytea NOT NULL CHECK (octet_length(original) BETWEEN 1 AND 6291456),
    PRIMARY KEY (owner_id, revision),
    FOREIGN KEY (owner_id, revision) REFERENCES records(owner_id, revision)
);
REVOKE ALL ON record_photos FROM PUBLIC;

-- 直前の版で保存した原本を分離する。復元時に参照先の内容を照合する。
INSERT INTO record_photos(owner_id,revision,original)
SELECT owner_id,revision,decode(payload #>> '{Day,Photo}', 'base64')
FROM records WHERE payload #>> '{Day,Photo}' IS NOT NULL;

UPDATE records r SET payload = jsonb_set(r.payload #- '{Day,Photo}', '{PhotoDigest}',
    to_jsonb(encode(sha256(p.original), 'hex')))
FROM record_photos p WHERE r.owner_id=p.owner_id AND r.revision=p.revision;

ALTER TABLE records ADD CONSTRAINT private_photo_reference CHECK (
    payload #>> '{Day,Photo}' IS NULL AND
    (NOT (payload ? 'PhotoDigest') OR
       (jsonb_typeof(payload->'Day')='object' AND payload->>'PhotoDigest' ~ '^[a-f0-9]{64}$') IS TRUE)
);
