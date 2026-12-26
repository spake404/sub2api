-- Allow a user to request cancellation of an unpaid WeChat order; worker verifies non-payment before closing.
ALTER TABLE liandong_tasks ADD COLUMN cancel_req BOOLEAN NOT NULL DEFAULT FALSE;
