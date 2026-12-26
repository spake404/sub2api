-- Store only order bindings. Never persist card contents, cashier links or agent credentials.
CREATE TABLE IF NOT EXISTS liandong_tasks (
    id VARCHAR(32) PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    goods_key VARCHAR(128) NOT NULL,
    trade_no VARCHAR(128) UNIQUE,
    phase TEXT NOT NULL CHECK (phase IN ('queued','creating','pending','paid','redeemed','closed')),
    created_sec BIGINT NOT NULL,
    due_sec BIGINT NOT NULL,
    lease VARCHAR(32) NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS liandong_active_user ON liandong_tasks(user_id)
    WHERE phase NOT IN ('redeemed','closed');
CREATE INDEX IF NOT EXISTS liandong_due ON liandong_tasks(due_sec,created_sec)
    WHERE phase NOT IN ('redeemed','closed');
