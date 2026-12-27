-- 460 的匿名约束由 PostgreSQL 自动命名，按表达式定位，保留金额守恒和其他约束。
DO $$
DECLARE
    old_check RECORD;
BEGIN
    FOR old_check IN
        SELECT conname FROM pg_constraint
        WHERE conrelid = 'mc_market_orders'::regclass AND contype = 'c'
          AND (pg_get_expr(conbin, conrelid) LIKE '%jsonb_array_length(multi_root_authors) <= 1%'
            OR pg_get_expr(conbin, conrelid) LIKE '%same_actor_as_root_author = (is_derivative AND (seller_user_id = root_author_user_id)%'
            OR pg_get_expr(conbin, conrelid) LIKE '%(NOT is_derivative) OR (root_author_user_id IS NOT NULL)%')
    LOOP
        EXECUTE format('ALTER TABLE mc_market_orders DROP CONSTRAINT %I', old_check.conname);
    END LOOP;
END $$;

ALTER TABLE mc_market_orders
    ADD COLUMN IF NOT EXISTS root_author_count INT NOT NULL DEFAULT 0 CHECK (root_author_count >= 0),
    ADD COLUMN IF NOT EXISTS same_actor_royalty_merged_units BIGINT NOT NULL DEFAULT 0 CHECK (same_actor_royalty_merged_units >= 0),
    ADD COLUMN IF NOT EXISTS rounding_remainder_units BIGINT NOT NULL DEFAULT 0 CHECK (rounding_remainder_units >= 0);

-- 每单每个外部原作者各有一笔收入和一笔冲正，其他角色仍然每单唯一。
CREATE UNIQUE INDEX IF NOT EXISTS uq_mc_ledger_single_role ON mc_balance_ledger(order_id, entry_type)
    WHERE entry_type NOT IN ('model_royalty_income', 'model_royalty_refund_reversal');
CREATE UNIQUE INDEX IF NOT EXISTS uq_mc_ledger_royalty_role ON mc_balance_ledger(order_id, entry_type, user_id)
    WHERE entry_type IN ('model_royalty_income', 'model_royalty_refund_reversal');
ALTER TABLE mc_balance_ledger DROP CONSTRAINT IF EXISTS mc_balance_ledger_order_id_entry_type_key;

CREATE TABLE IF NOT EXISTS mc_market_order_royalties (
    id BIGSERIAL PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES mc_market_orders(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id),
    share_numerator INT NOT NULL DEFAULT 1 CHECK (share_numerator = 1),
    share_denominator INT NOT NULL DEFAULT 1 CHECK (share_denominator > 0),
    share_units BIGINT NOT NULL CHECK (share_units >= 0),
    share_amount DECIMAL(20,8) NOT NULL CHECK (share_amount = share_units * 0.00000001),
    merged_into_seller BOOLEAN NOT NULL DEFAULT FALSE,
    ledger_id BIGINT REFERENCES mc_balance_ledger(id),
    refund_ledger_id BIGINT REFERENCES mc_balance_ledger(id),
    clawback_deficit_units BIGINT NOT NULL DEFAULT 0 CHECK (clawback_deficit_units BETWEEN 0 AND share_units),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (order_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_mc_royalties_user_order ON mc_market_order_royalties(user_id, order_id DESC);

-- 历史单以已入账的单一原作者为准，不重算、不改写流水。同人份额关联原售模凭证。
UPDATE mc_market_orders
SET root_author_count = 1,
    same_actor_royalty_merged_units = CASE WHEN same_actor_as_root_author
        THEN least(platform_fee_units, paid_price_units - platform_fee_units) ELSE 0 END
WHERE is_derivative AND root_author_user_id IS NOT NULL AND root_author_count = 0;

INSERT INTO mc_market_order_royalties
    (order_id,user_id,share_units,share_amount,merged_into_seller,ledger_id,refund_ledger_id,clawback_deficit_units,created_at)
SELECT o.id, o.root_author_user_id, o.root_author_net_units + o.same_actor_royalty_merged_units,
       (o.root_author_net_units + o.same_actor_royalty_merged_units) * 0.00000001,
       o.same_actor_as_root_author, CASE WHEN o.same_actor_as_root_author THEN o.seller_ledger_id ELSE o.root_author_ledger_id END,
       reversal.id, o.root_author_clawback_deficit_units, o.created_at
FROM mc_market_orders o
LEFT JOIN mc_balance_ledger reversal ON reversal.reversed_ledger_id = CASE WHEN o.same_actor_as_root_author THEN o.seller_ledger_id ELSE o.root_author_ledger_id END
WHERE o.root_author_count = 1 AND o.is_derivative
  AND NOT EXISTS (SELECT 1 FROM mc_market_order_royalties r WHERE r.order_id = o.id)
ON CONFLICT (order_id, user_id) DO NOTHING;

ALTER TABLE mc_market_orders DROP CONSTRAINT IF EXISTS mc_market_orders_root_roles;
ALTER TABLE mc_market_orders ADD CONSTRAINT mc_market_orders_root_roles CHECK (
    jsonb_typeof(multi_root_authors) = 'array'
    AND ((root_author_count > 0) = (is_derivative AND root_author_user_id IS NOT NULL))
    AND (root_author_count > 0 OR (NOT same_actor_as_root_author AND root_author_net_units = 0))
    AND (root_author_count <> 1 OR same_actor_as_root_author = (seller_user_id = root_author_user_id))
    AND (same_actor_as_root_author OR same_actor_royalty_merged_units = 0)
    AND rounding_remainder_units < greatest(1, root_author_count)
);
