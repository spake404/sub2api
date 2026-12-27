-- 模型广场按一亿分之一美元结算，金额展示列只由原子单位生成。
CREATE TABLE IF NOT EXISTS mc_market_orders (
    id BIGSERIAL PRIMARY KEY,
    order_no TEXT NOT NULL UNIQUE,
    idempotency_key TEXT NOT NULL UNIQUE,
    work_id TEXT NOT NULL,
    work_name TEXT NOT NULL,
    work_version BIGINT NOT NULL CHECK (work_version > 0),
    work_kind TEXT NOT NULL,
    seller_user_id BIGINT NOT NULL REFERENCES users(id),
    buyer_user_id BIGINT NOT NULL REFERENCES users(id),
    is_derivative BOOLEAN NOT NULL,
    root_author_user_id BIGINT REFERENCES users(id),
    same_actor_as_root_author BOOLEAN NOT NULL,
    split_mode TEXT NOT NULL,
    currency TEXT NOT NULL CHECK (currency = 'USD'),
    list_price_units BIGINT NOT NULL CHECK (list_price_units > 0),
    paid_price_units BIGINT NOT NULL CHECK (paid_price_units BETWEEN 1 AND list_price_units),
    list_price DECIMAL(20,8) GENERATED ALWAYS AS (list_price_units * 0.00000001) STORED,
    paid_price DECIMAL(20,8) GENERATED ALWAYS AS (paid_price_units * 0.00000001) STORED,
    seller_share_bps INTEGER NOT NULL,
    root_author_share_bps INTEGER NOT NULL,
    platform_fee_bps INTEGER NOT NULL CHECK (platform_fee_bps = 1000),
    rounding_mode TEXT NOT NULL,
    seller_net_units BIGINT NOT NULL CHECK (seller_net_units >= 0),
    root_author_net_units BIGINT NOT NULL CHECK (root_author_net_units >= 0),
    platform_fee_units BIGINT NOT NULL CHECK (platform_fee_units >= 0),
    buyer_ledger_id BIGINT,
    seller_ledger_id BIGINT,
    root_author_ledger_id BIGINT,
    platform_ledger_id BIGINT,
    lineage_snapshot JSONB NOT NULL,
    multi_root_authors JSONB NOT NULL DEFAULT '[]',
    royalty_split_pending_confirmation BOOLEAN NOT NULL DEFAULT FALSE CHECK (NOT royalty_split_pending_confirmation),
    status TEXT NOT NULL DEFAULT 'completed' CHECK (status IN ('completed','refunded')),
    refund_idempotency_key TEXT UNIQUE,
    refund_reason TEXT,
    refunded_at TIMESTAMPTZ,
    refund_by BIGINT REFERENCES users(id),
    force_clawback BOOLEAN NOT NULL DEFAULT FALSE,
    seller_clawback_deficit_units BIGINT NOT NULL DEFAULT 0 CHECK (seller_clawback_deficit_units >= 0),
    root_author_clawback_deficit_units BIGINT NOT NULL DEFAULT 0 CHECK (root_author_clawback_deficit_units >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (buyer_user_id <> seller_user_id),
    CHECK (NOT is_derivative OR root_author_user_id IS NOT NULL),
    CHECK (same_actor_as_root_author = (is_derivative AND seller_user_id = root_author_user_id)),
    CHECK (seller_share_bps + root_author_share_bps + platform_fee_bps = 10000),
    CHECK (seller_net_units + root_author_net_units + platform_fee_units = paid_price_units),
    CHECK (jsonb_array_length(multi_root_authors) <= 1),
    CHECK ((status = 'refunded') = (refunded_at IS NOT NULL AND refund_by IS NOT NULL AND refund_idempotency_key IS NOT NULL AND refund_reason IS NOT NULL))
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_mc_market_orders_active_buyer_work ON mc_market_orders (buyer_user_id, work_id) WHERE status = 'completed';
CREATE INDEX IF NOT EXISTS idx_mc_market_seller ON mc_market_orders (seller_user_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_mc_market_root ON mc_market_orders (root_author_user_id, id DESC) WHERE root_author_share_bps > 0;
CREATE INDEX IF NOT EXISTS idx_mc_market_buyer ON mc_market_orders (buyer_user_id, id DESC);

CREATE TABLE IF NOT EXISTS mc_balance_ledger (
    id BIGSERIAL PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES mc_market_orders(id),
    user_id BIGINT REFERENCES users(id),
    entry_type TEXT NOT NULL CHECK (entry_type IN (
        'model_purchase_debit','model_sale_income','model_royalty_income','model_platform_fee',
        'model_purchase_refund','model_sale_refund_reversal','model_royalty_refund_reversal','model_platform_fee_reversal'
    )),
    source_bucket TEXT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'USD' CHECK (currency = 'USD'),
    amount_units BIGINT NOT NULL,
    amount DECIMAL(20,8) GENERATED ALWAYS AS (amount_units * 0.00000001) STORED,
    balance_before DECIMAL(20,8),
    balance_after DECIMAL(20,8),
    reversed_ledger_id BIGINT UNIQUE REFERENCES mc_balance_ledger(id),
    reference_order_no TEXT NOT NULL,
    note TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (order_id, entry_type),
    CHECK ((user_id IS NULL) = (entry_type IN ('model_platform_fee','model_platform_fee_reversal'))),
    CHECK ((reversed_ledger_id IS NOT NULL) = (entry_type IN ('model_purchase_refund','model_sale_refund_reversal','model_royalty_refund_reversal','model_platform_fee_reversal'))),
    CHECK (user_id IS NULL OR (balance_before IS NOT NULL AND balance_after IS NOT NULL AND balance_after = balance_before + amount))
);
CREATE INDEX IF NOT EXISTS idx_mc_balance_history ON mc_balance_ledger(user_id, created_at DESC, id DESC);

-- 冲销必须追加独立流水，禁止覆盖原始凭证。
CREATE OR REPLACE FUNCTION mc_balance_ledger_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '模型广场流水只允许追加';
END;
$$;
DROP TRIGGER IF EXISTS mc_balance_ledger_immutable ON mc_balance_ledger;
CREATE TRIGGER mc_balance_ledger_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON mc_balance_ledger
    FOR EACH STATEMENT EXECUTE FUNCTION mc_balance_ledger_immutable();
