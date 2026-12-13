ALTER TABLE list_items
    ADD COLUMN created_at timestamptz(3),
    ADD COLUMN updated_at timestamptz(3);

ALTER TABLE inventory_items
    ADD COLUMN created_at timestamptz(3),
    ADD COLUMN updated_at timestamptz(3);

UPDATE list_items
SET created_at = uuid_extract_timestamp(id)
WHERE uuid_extract_version(id) = 7;

-- entity_id was assigned during migration 002 and cannot date legacy items.
UPDATE inventory_items
SET created_at = uuid_extract_timestamp(id::uuid)
WHERE CASE WHEN pg_input_is_valid(id, 'uuid') THEN uuid_extract_version(id::uuid) = 7 ELSE false END;

ALTER TABLE list_items ALTER COLUMN created_at SET DEFAULT statement_timestamp();
ALTER TABLE inventory_items ALTER COLUMN created_at SET DEFAULT statement_timestamp();
