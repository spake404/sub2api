-- Persist original shop price, synced coupon discount, bonus credit, and canonical payment_orders link.
ALTER TABLE liandong_tasks ADD COLUMN orig_fen INTEGER NOT NULL DEFAULT 0;
ALTER TABLE liandong_tasks ADD COLUMN discount_fen INTEGER NOT NULL DEFAULT 0;
ALTER TABLE liandong_tasks ADD COLUMN credited_cents INTEGER NOT NULL DEFAULT 0;
ALTER TABLE liandong_tasks ADD COLUMN bonus_cents INTEGER NOT NULL DEFAULT 0;
ALTER TABLE liandong_tasks ADD COLUMN coupon_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE liandong_tasks ADD COLUMN payment_order_id BIGINT NOT NULL DEFAULT 0;
