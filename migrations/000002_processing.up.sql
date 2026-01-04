ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS processing_started_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_orders_status_processing_started_at
    ON orders(status, processing_started_at);