DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM schema_migrations WHERE version = '008') THEN
        RAISE EXCEPTION 'migration 008 is already recorded';
    END IF;
END $$;

CREATE SEQUENCE IF NOT EXISTS trucks_display_id_seq
    AS INTEGER
    START WITH 1
    INCREMENT BY 1
    MINVALUE 1;

ALTER TABLE trucks
    ADD COLUMN IF NOT EXISTS display_id INTEGER;

WITH ordered_trucks AS (
    SELECT
        truck_id,
        ROW_NUMBER() OVER (ORDER BY truck_id COLLATE "C" ASC) AS assigned_display_id
    FROM trucks
)
UPDATE trucks t
SET display_id = ordered_trucks.assigned_display_id
FROM ordered_trucks
WHERE t.truck_id = ordered_trucks.truck_id
  AND t.display_id IS NULL;

SELECT setval(
    'trucks_display_id_seq',
    COALESCE((SELECT MAX(display_id) FROM trucks), 1),
    EXISTS (SELECT 1 FROM trucks)
);

ALTER TABLE trucks
    ALTER COLUMN display_id SET DEFAULT nextval('trucks_display_id_seq'),
    ALTER COLUMN display_id SET NOT NULL;

ALTER SEQUENCE trucks_display_id_seq OWNED BY trucks.display_id;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'trucks_display_id_key'
          AND conrelid = 'trucks'::regclass
    ) THEN
        ALTER TABLE trucks
            ADD CONSTRAINT trucks_display_id_key UNIQUE (display_id);
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'trucks_display_id_check'
          AND conrelid = 'trucks'::regclass
    ) THEN
        ALTER TABLE trucks
            ADD CONSTRAINT trucks_display_id_check CHECK (display_id >= 1);
    END IF;
END $$;

INSERT INTO schema_migrations (version) VALUES ('008')
ON CONFLICT (version) DO NOTHING;
