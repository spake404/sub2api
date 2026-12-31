package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/lotteryaccount"
	"github.com/Wei-Shaw/sub2api/ent/lotteryledger"
	"github.com/Wei-Shaw/sub2api/ent/lotterypool"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type LotteryMigrateInput struct {
	FromPoolID   int64  `json:"from_pool_id"`
	ToPoolID     int64  `json:"to_pool_id"`
	MigrationKey string `json:"migration_key"`
	DryRun       bool   `json:"dry_run"`
}

type LotteryMigrateRollbackInput struct {
	FromPoolID      int64  `json:"from_pool_id"`
	ToPoolID        int64  `json:"to_pool_id"`
	MigrationKey    string `json:"migration_key"`
	DryRun          bool   `json:"dry_run"`
	RestoreFromDraw bool   `json:"restore_from_draw"`
}

type LotteryTicketTransfer struct {
	UserID  int64 `json:"user_id"`
	Tickets int64 `json:"tickets"`
}

type LotteryMigrateResult struct {
	DryRun            bool                    `json:"dry_run"`
	AlreadyExecuted   bool                    `json:"already_executed"`
	AlreadyRolledBack bool                    `json:"already_rolled_back"`
	Users             int                     `json:"users"`
	Tickets           int64                   `json:"tickets"`
	Details           []LotteryTicketTransfer `json:"details"`
}
type LotteryMigrateRollbackResult = LotteryMigrateResult

func (s *LotteryService) MigrateRemainingTickets(ctx context.Context, in LotteryMigrateInput) (*LotteryMigrateResult, error) {
	return s.transferTickets(ctx, in, false, false)
}

func (s *LotteryService) RollbackMigratedTickets(ctx context.Context, in LotteryMigrateRollbackInput) (*LotteryMigrateRollbackResult, error) {
	return s.transferTickets(ctx, LotteryMigrateInput{FromPoolID: in.FromPoolID, ToPoolID: in.ToPoolID, MigrationKey: in.MigrationKey, DryRun: in.DryRun}, true, in.RestoreFromDraw)
}

func migrationConflict() error {
	return infraerrors.Conflict("LOTTERY_MIGRATION_CONFLICT", "迁移批次与奖池或历史流水不一致")
}

// 两池升序加锁后才读实时余额。此事务不查询或显式锁定用户和设置。
func (s *LotteryService) transferTickets(ctx context.Context, in LotteryMigrateInput, rollback, restore bool) (*LotteryMigrateResult, error) {
	from, to, key := in.FromPoolID, in.ToPoolID, strings.TrimSpace(in.MigrationKey)
	if from <= 0 || to <= 0 || from == to || key == "" || utf8.RuneCountInString(key) > 100 {
		return nil, infraerrors.BadRequest("LOTTERY_MIGRATION_INVALID", "请选择两个不同的奖池，批次号须为 1 至 100 个字符")
	}
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	c := tx.Client()
	pools, err := c.LotteryPool.Query().Where(lotterypool.IDIn(from, to), lotterypool.DeletedAtIsNil()).Order(dbent.Asc(lotterypool.FieldID)).ForUpdate().All(ctx)
	if err != nil {
		return nil, err
	}
	if len(pools) != 2 {
		return nil, infraerrors.NotFound("LOTTERY_POOL_NOT_FOUND", "奖池不存在")
	}
	if lotteryInviteMode(pools[0].Mode) || lotteryInviteMode(pools[1].Mode) {
		return nil, infraerrors.BadRequest("LOTTERY_MIGRATION_INVALID", "邀请奖池不参与迁移")
	}
	if !rollback {
		if err = c.LotteryPool.UpdateOneID(from).SetGrantEnabled(false).SetDrawEnabled(false).Exec(ctx); err != nil {
			return nil, err
		}
	}
	// 单独记录批次，保证可转余额为零时重试仍可识别。跨池并发复用由主键拒绝。
	rows, err := c.QueryContext(ctx, `SELECT from_pool_id,to_pool_id,rolled_back_at IS NOT NULL FROM lottery_ticket_migrations WHERE migration_key=$1`, key)
	if err != nil {
		return nil, err
	}
	var oldFrom, oldTo int64
	var reverted bool
	exists := rows.Next()
	if exists {
		err = rows.Scan(&oldFrom, &oldTo, &reverted)
	}
	rows.Close()
	if err != nil {
		return nil, err
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if exists && (oldFrom != from || oldTo != to) {
		return nil, migrationConflict()
	}
	result := &LotteryMigrateResult{DryRun: in.DryRun, Details: []LotteryTicketTransfer{}}
	history, err := c.LotteryLedger.Query().Where(lotteryledger.SourceTypeEQ("migration"), lotteryledger.SourceIDEQ(key)).Order(dbent.Asc(lotteryledger.FieldUserID), dbent.Asc(lotteryledger.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	if len(history) > 0 {
		// 每户必须有完整配对的转出与转入，且只能回退一次。
		received := map[int64]int64{}
		for _, row := range history {
			switch {
			case row.Action == "migrate_out" && row.PoolID == from && row.TicketDelta < 0:
				result.Details = append(result.Details, LotteryTicketTransfer{row.UserID, -row.TicketDelta})
			case row.Action == "migrate_in" && row.PoolID == to && row.TicketDelta > 0:
				received[row.UserID] += row.TicketDelta
			case row.Action == "migrate_rollback_in" && row.PoolID == from:
				reverted = true
			case row.Action == "migrate_rollback_out" && row.PoolID == to:
			default:
				return nil, migrationConflict()
			}
		}
		if len(received) != len(result.Details) {
			return nil, migrationConflict()
		}
		for _, d := range result.Details {
			if received[d.UserID] != d.Tickets {
				return nil, migrationConflict()
			}
		}
		exists = true
	}
	if rollback && !exists {
		return nil, infraerrors.NotFound("LOTTERY_MIGRATION_NOT_FOUND", "迁移批次不存在")
	}
	if !rollback && reverted {
		return nil, infraerrors.Conflict("LOTTERY_MIGRATION_ROLLED_BACK", "该批次已回退，请使用新批次号")
	}
	result.AlreadyExecuted = !rollback && exists
	result.AlreadyRolledBack = rollback && reverted
	if !exists {
		if _, err = c.ExecContext(ctx, `INSERT INTO lottery_ticket_migrations(migration_key,from_pool_id,to_pool_id) VALUES($1,$2,$3)`, key, from, to); err != nil {
			return nil, err
		}
		accounts, err := c.LotteryAccount.Query().Where(lotteryaccount.PoolIDEQ(from), func(q *sql.Selector) {
			q.Where(sql.ColumnsGT(q.C(lotteryaccount.FieldEarned), q.C(lotteryaccount.FieldUsed)))
		}).Order(dbent.Asc(lotteryaccount.FieldUserID)).ForUpdate().All(ctx)
		if err != nil {
			return nil, err
		}
		for _, a := range accounts {
			result.Details = append(result.Details, LotteryTicketTransfer{a.UserID, a.Earned - a.Used})
		}
	}
	result.Users = len(result.Details)
	for _, d := range result.Details {
		result.Tickets += d.Tickets
		if !result.AlreadyExecuted && !result.AlreadyRolledBack {
			if err = transferLotteryAccount(ctx, c, from, to, key, d, rollback); err != nil {
				return nil, err
			}
		}
	}
	if rollback && !reverted {
		if _, err = c.ExecContext(ctx, `UPDATE lottery_ticket_migrations SET rolled_back_at=NOW() WHERE migration_key=$1`, key); err != nil {
			return nil, err
		}
		if restore {
			if err = c.LotteryPool.UpdateOneID(from).SetDrawEnabled(true).Exec(ctx); err != nil {
				return nil, err
			}
		}
	}
	if !in.DryRun {
		if err = tx.Commit(); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func transferLotteryAccount(ctx context.Context, c *dbent.Client, from, to int64, key string, d LotteryTicketTransfer, rollback bool) error {
	src, err := lotteryAccountForUpdate(ctx, c, from, d.UserID)
	if err != nil {
		return err
	}
	dst, err := lotteryAccountForUpdate(ctx, c, to, d.UserID)
	if err != nil {
		return err
	}
	n, out, in := d.Tickets, "migrate_out", "migrate_in"
	if rollback {
		if dst.Earned-dst.Used < n {
			return infraerrors.Conflict("LOTTERY_MIGRATION_ALREADY_DRAWN", "已有迁入次数被使用，整批无法回退")
		}
		if src.Used < n {
			return migrationConflict()
		}
		n, out, in = -n, "migrate_rollback_in", "migrate_rollback_out"
	}
	if err = c.LotteryAccount.UpdateOneID(src.ID).AddUsed(n).Exec(ctx); err != nil {
		return err
	}
	if err = c.LotteryAccount.UpdateOneID(dst.ID).AddEarned(n).Exec(ctx); err != nil {
		return err
	}
	write := func(pid int64, action string, delta int64) error {
		return c.LotteryLedger.Create().SetPoolID(pid).SetUserID(d.UserID).SetAction(action).SetSourceType("migration").SetSourceID(key).SetAmountUnits(0).SetTicketDelta(delta).Exec(ctx)
	}
	if err = write(from, out, -n); err != nil {
		return err
	}
	return write(to, in, n)
}
