ALTER TABLE lottery_pools
    ADD COLUMN IF NOT EXISTS credit_basis VARCHAR(32) NOT NULL DEFAULT 'credited_usd'
        CHECK (credit_basis IN ('credited_usd', 'paid_principal_cny')),
    ADD COLUMN IF NOT EXISTS grant_starts_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS grant_ends_at TIMESTAMPTZ;
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'lottery_pools'::regclass AND conname = 'lottery_pool_grant_window') THEN
        ALTER TABLE lottery_pools ADD CONSTRAINT lottery_pool_grant_window
            CHECK (grant_starts_at IS NULL OR grant_ends_at IS NULL OR grant_starts_at < grant_ends_at);
    END IF;
END $$;

-- 零户迁移没有逐户流水，仍须占用批次号，且不得跨池复用。
CREATE TABLE IF NOT EXISTS lottery_ticket_migrations (
    migration_key VARCHAR(100) PRIMARY KEY,
    from_pool_id BIGINT NOT NULL REFERENCES lottery_pools(id),
    to_pool_id BIGINT NOT NULL REFERENCES lottery_pools(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    rolled_back_at TIMESTAMPTZ,
    CHECK (from_pool_id <> to_pool_id)
);
