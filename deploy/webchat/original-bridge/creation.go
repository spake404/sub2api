package main

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Only used on a key miss. All replicas must point to the same primary DB.
// Serialize per owner so concurrent creation in different groups also observes
// the same key-count budget. No transaction or lock spans model forwarding.
func (b *Bridge) lockCreation(ctx context.Context, owner int64) (func(), error) {
	if b.catalog == nil || b.catalog.db == nil {
		return nil, fmt.Errorf("key creation requires shared catalog")
	}
	tx, err := b.catalog.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	wait, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err = tx.ExecContext(wait, "SELECT pg_advisory_xact_lock(hashtextextended($1::text,0))", fmt.Sprintf("sub2api/webchat/create/%d", owner))
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return func() { _ = tx.Rollback() }, nil
}
