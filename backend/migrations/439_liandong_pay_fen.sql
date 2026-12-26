-- Lock the verified CNY amount in cents at order creation so discounted activity prices remain immutable across polls.
ALTER TABLE liandong_tasks ADD COLUMN pay_fen INTEGER NOT NULL DEFAULT 0;
