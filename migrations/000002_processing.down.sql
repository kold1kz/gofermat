DROP INDEX IF EXISTS idx_orders_status_processing_started_at;

ALTER TABLE orders
    DROP COLUMN IF EXISTS processing_started_at;