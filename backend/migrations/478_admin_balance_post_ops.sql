CREATE TABLE IF NOT EXISTS admin_balance_post_ops (
    id BIGSERIAL PRIMARY KEY,
    operation_key VARCHAR(128) NOT NULL,
    adjustment_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    op_type VARCHAR(32) NOT NULL CHECK (op_type IN ('lottery_recharge','invite_rebate_reverse','invite_rebate_accrue')),
    operation VARCHAR(16) NOT NULL,
    amount NUMERIC(20,8) NOT NULL,
    delta NUMERIC(20,8) NOT NULL,
    notes TEXT NOT NULL DEFAULT '',
    occurred_at TIMESTAMPTZ NOT NULL,
    rule_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(24) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','succeeded','failed')),
    attempts INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 10,
    next_retry_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    UNIQUE (operation_key, op_type)
);
CREATE INDEX IF NOT EXISTS admin_balance_post_ops_due
    ON admin_balance_post_ops (next_retry_at, id) WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS admin_balance_post_ops_prior
    ON admin_balance_post_ops (user_id, id) WHERE status <> 'succeeded' AND op_type <> 'lottery_recharge';

CREATE INDEX IF NOT EXISTS admin_balance_post_ops_lottery_prior
    ON admin_balance_post_ops (user_id, occurred_at, id)
    WHERE op_type = 'lottery_recharge' AND status IN ('pending', 'failed');

-- 一笔退款可以分摊到多条返佣流水，按整个操作去重。
CREATE TABLE IF NOT EXISTS admin_balance_affiliate_receipts (
    operation_key VARCHAR(128) PRIMARY KEY,
    adjustment_id BIGINT NOT NULL UNIQUE,
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
