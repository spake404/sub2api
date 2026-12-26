-- Separate legacy cashier orders from native WeChat orders. Do not store card contents.
ALTER TABLE liandong_tasks ADD COLUMN channel VARCHAR(24) NOT NULL DEFAULT 'AlipayPc';
ALTER TABLE liandong_tasks ADD COLUMN native_qr VARCHAR(256);
