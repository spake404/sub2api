package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/upstreamstats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/redis/go-redis/v9"
)

// How many samples of one user may count towards a model's averages.
const modelPerformanceUserSamples = 20

type accountPerformanceRepository struct {
	poolGuard *accountPoolErrorGuard
	db        *sql.DB
	display   *accountPerformanceDisplayCache
}

func NewAccountPerformanceRepository(db *sql.DB, rdb *redis.Client, cfg *config.Config) service.AccountPerformanceRepository {
	r := &accountPerformanceRepository{db: db}
	r.display = newAccountPerformanceDisplayCache(rdb, cfg.Database.DBName, func(ctx context.Context, ids []int64, minutes int, now time.Time) (map[int64]service.AccountPerformance, error) {
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		if _, err = tx.ExecContext(ctx, `SET LOCAL statement_timeout='4500ms'; SET LOCAL lock_timeout='500ms'; SET LOCAL work_mem='8MB'; SET LOCAL max_parallel_workers_per_gather=0`); err != nil {
			return nil, err
		}
		metrics, err := readAccountPerformanceWindow(ctx, tx, ids, minutes, now, performanceMetricsSQL)
		if err != nil {
			return nil, err
		}
		if err = tx.Commit(); err != nil {
			return nil, err
		}
		return metrics, nil
	})
	return r
}

func (r *accountPerformanceRepository) Stop() {
	if r.display != nil {
		r.display.stop()
	}
}

func readAccountPerformanceWindowMinutes(ctx context.Context, db sqlExecutor) (int, error) {
	rows, err := db.QueryContext(ctx, `SELECT value FROM settings WHERE key=$1`, service.SettingKeyAccountPerformanceWindowMinutes)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	var value string
	if rows.Next() {
		if err := rows.Scan(&value); err != nil {
			return 0, err
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return service.ParseAccountPerformanceWindowMinutes(value)
}

func readAccountPerformance(ctx context.Context, db sqlExecutor, ids []int64, now time.Time) (map[int64]service.AccountPerformance, error) {
	return readAccountPerformanceWithSQL(ctx, db, ids, now, performanceMetricsSQL)
}

func readAccountPerformanceWithSQL(ctx context.Context, db sqlExecutor, ids []int64, now time.Time, query string) (map[int64]service.AccountPerformance, error) {
	out := make(map[int64]service.AccountPerformance, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	minutes, err := readAccountPerformanceWindowMinutes(ctx, db)
	if err != nil {
		return nil, err
	}
	return readAccountPerformanceWindow(ctx, db, ids, minutes, now, query)
}

// readModelPerformance reads the same metrics for one public model across all
// groups. Quality probes stay per account; errors use their own, shorter window.
func readModelPerformance(ctx context.Context, db sqlExecutor, ids []int64, model string, errorMinutes int, now time.Time) (map[int64]service.AccountPerformance, error) {
	return readModelPerformanceWithSQL(ctx, db, ids, model, errorMinutes, now, modelPerformanceMetricsSQL)
}

func readModelPerformanceWithSQL(ctx context.Context, db sqlExecutor, ids []int64, model string, errorMinutes int, now time.Time, query string) (map[int64]service.AccountPerformance, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	minutes, err := readAccountPerformanceWindowMinutes(ctx, db)
	if err != nil {
		return nil, err
	}
	since := now.Add(-time.Duration(minutes) * time.Minute)
	out, err := scanAccountPerformance(ctx, db, since, now, len(ids), query, pq.Array(ids), since, now, model, modelPerformanceUserSamples)
	if err != nil {
		return nil, err
	}
	if errorMinutes <= 0 {
		errorMinutes = minutes
	}
	errorStart := now.Add(-time.Duration(errorMinutes) * time.Minute)
	evidence := upstreamstats.Default.SnapshotModel(ids, model, errorStart, now)
	for id, m := range out {
		m.UpstreamError = evidence[id]
		if m.StatisticsSince != nil && m.StatisticsSince.After(errorStart) {
			m.UpstreamError = upstreamstats.Default.SnapshotModel([]int64{id}, model, *m.StatisticsSince, now)[id]
		}
		out[id] = m
	}
	return out, nil
}

func readAccountPerformanceWindow(ctx context.Context, db sqlExecutor, ids []int64, minutes int, now time.Time, query string) (map[int64]service.AccountPerformance, error) {
	since := now.Add(-time.Duration(minutes) * time.Minute)
	out, err := scanAccountPerformance(ctx, db, since, now, len(ids), query, pq.Array(ids), since, now)
	if err != nil {
		return nil, err
	}
	// Read and the transactional evaluator share the exact process-local
	// response store and configured window, including incomplete windows.
	evidence := performanceUpstreamEvidence(ids, since, now, out)
	for id, m := range out {
		m.UpstreamError = evidence[id]
		out[id] = m
	}
	return out, nil
}

// 410 恢复边界同时约束账号与模型的判停、展示四种模板。
// 仅适配固定 SQL 片段，模板变化时拒绝执行未截断的查询。
func performanceCycleSQL(query string, display bool) (string, error) {
	suffix := ",m.resume_at,m.statistics_since"
	end := ",NULL,NULL,NULL,0,NULL,0,NULL,0"
	if display {
		end = ",u.cache_p95_percent"
	}
	suffix += end
	for _, part := range [][2]string{
		{"FROM usage_logs", `FROM usage_logs
 LEFT JOIN (SELECT account_id AS reset_id,statistics_since FROM account_performance_monitors) reset ON reset.reset_id=usage_logs.account_id`},
		{"AND created_at <= $3", `AND created_at <= $3
 AND (reset.statistics_since IS NULL OR created_at - GREATEST(COALESCE(duration_ms,0),0) * INTERVAL '1 millisecond' >= reset.statistics_since)`},
		{"ON r.plan_id=p.id", `ON r.plan_id=p.id
 LEFT JOIN account_performance_monitors reset ON reset.account_id=p.account_id`},
		{"AND MAX(r.finished_at)<=$3", `AND (MAX(reset.statistics_since) IS NULL OR MIN(r.started_at)>=MAX(reset.statistics_since)) AND MAX(r.finished_at)<=$3`},
		{end, suffix},
	} {
		if strings.Count(query, part[0]) != 1 {
			return "", errors.New("account performance SQL template mismatch")
		}
		query = strings.Replace(query, part[0], part[1], 1)
	}
	return query, nil
}

func scanAccountPerformance(ctx context.Context, db sqlExecutor, since, now time.Time, size int, query string, args ...any) (map[int64]service.AccountPerformance, error) {
	out := make(map[int64]service.AccountPerformance, size)
	display := query == performanceMetricsSQL || query == modelPerformanceMetricsSQL
	query, err := performanceCycleSQL(query, display)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	// 判停只依赖前 17 列。展示必须具备全部 8 个附加列。
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var m service.AccountPerformance
		var config []byte
		columns := []any{&m.AccountID, &m.AvgTPS, &m.TPSSamples, &m.AvgTTFTMs, &m.TTFTSamples, &m.DegradationPercent, &m.QualitySamples, &config, &m.Revision, &m.Paused, &m.PauseGeneration, &m.PausedAt, &m.Reason, &m.AvgCachePercent, &m.CacheSamples, &m.ResumeAt, &m.StatisticsSince}
		if display || len(names) == 25 {
			columns = append(columns, &m.CacheP95Percent, &m.P25TTFTMs, &m.DegradationPercent30m, &m.QualitySamples30m, &m.DegradationPercent60m, &m.QualitySamples60m, &m.DegradationPercent180m, &m.QualitySamples180m)
		}
		if err := rows.Scan(columns...); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(config, &m.Config); err != nil {
			return nil, err
		}
		m.WindowStart, m.WindowEnd = since, now
		out[m.AccountID] = m
	}
	return out, rows.Err()
}

func performanceUpstreamEvidence(ids []int64, since, now time.Time, metrics map[int64]service.AccountPerformance) map[int64]upstreamstats.Evidence {
	starts := make(map[int64]time.Time)
	for id, metric := range metrics {
		if metric.StatisticsSince != nil {
			starts[id] = *metric.StatisticsSince
		}
	}
	return upstreamstats.Default.SnapshotWithStarts(ids, since, now, starts)
}
func (r *accountPerformanceRepository) Read(ctx context.Context, ids []int64, now time.Time) (map[int64]service.AccountPerformance, error) {
	if r.display == nil {
		return readAccountPerformance(ctx, r.db, ids, now)
	}
	return r.readDisplay(ctx, ids, now)
}
func (r *accountPerformanceRepository) EnabledIDs(ctx context.Context) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT m.account_id FROM account_performance_monitors m JOIN accounts a ON a.id=m.account_id WHERE ((m.config->>'enabled'='true' AND NOT m.paused) OR (m.paused AND m.resume_at<=NOW())) AND a.deleted_at IS NULL ORDER BY m.account_id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
func performancePaused(ctx context.Context, db sqlExecutor, ids []int64) (map[int64]bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out := map[int64]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT account_id FROM account_performance_monitors WHERE paused AND account_id=ANY($1)
UNION SELECT account_id FROM ai_ops_controls WHERE ai_paused AND account_id=ANY($1)`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
func (r *accountPerformanceRepository) Paused(ctx context.Context, ids []int64) (map[int64]bool, error) {
	return performancePaused(ctx, r.db, ids)
}
func (r *accountRepository) PerformancePaused(ctx context.Context, ids []int64) (map[int64]bool, error) {
	return performancePaused(ctx, r.sql, ids)
}
func (r *accountPerformanceRepository) Save(ctx context.Context, id int64, c service.PerformanceConfig, revision, actor int64) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := c.Validate(); err != nil {
		return err
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = lockPerformanceAccount(ctx, tx, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO account_performance_monitors(account_id) VALUES($1) ON CONFLICT DO NOTHING`, id)
	if err != nil {
		return err
	}
	var gen int64
	err = tx.QueryRowContext(ctx, `UPDATE account_performance_monitors SET config=$2,revision=revision+1,updated_at=NOW(),resume_at=CASE WHEN paused AND $4::int>0 THEN CASE WHEN resume_at IS NOT NULL AND COALESCE((config->>'pause_minutes')::int,0)=$4 THEN resume_at ELSE NOW()+$4::int*INTERVAL '1 minute' END ELSE NULL END WHERE account_id=$1 AND revision=$3 RETURNING pause_generation`, id, string(raw), revision, c.PauseMinutes).Scan(&gen)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrPerformanceConflict
	}
	if err != nil {
		return err
	}
	if err = performanceAudit(ctx, tx, id, "configure", actor, revision+1, gen, raw); err != nil {
		return err
	}
	return tx.Commit()
}
func performanceAudit(ctx context.Context, tx *sql.Tx, id int64, action string, actor, revision, gen int64, evidence []byte) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO account_performance_events(account_id,action,actor_id,revision,pause_generation,evidence) VALUES($1,$2,NULLIF($3::bigint,0),$4,$5,$6)`, id, action, actor, revision, gen, string(evidence))
	return err
}

// Soft deletion changes a non-key column: KEY SHARE would allow it through.
// All monitor mutations lock account -> monitor, holding the account active
// until the state change and audit commit together.
func lockPerformanceAccount(ctx context.Context, tx *sql.Tx, id int64) error {
	var existing int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE id=$1 AND deleted_at IS NULL FOR SHARE`, id).Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrPerformanceConflict
	}
	return err
}

func (r *accountPerformanceRepository) Release(ctx context.Context, id, revision, generation, actor int64) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = lockPerformanceAccount(ctx, tx, id); err != nil {
		return err
	}
	// Explicit release disables evaluation atomically; no old evaluator can re-pause.
	res, err := tx.ExecContext(ctx, `UPDATE account_performance_monitors SET paused=false,paused_at=NULL,resume_at=NULL,statistics_since=NOW(),reason='',config=jsonb_set(config,'{enabled}','false'),revision=revision+1,updated_at=NOW() WHERE account_id=$1 AND revision=$2 AND pause_generation=$3 AND paused`, id, revision, generation)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.ErrPerformanceConflict
	}
	if err = performanceAudit(ctx, tx, id, "release", actor, revision+1, generation, []byte(`{"enabled":false}`)); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *accountPerformanceRepository) sharedEvidence(ctx context.Context, metrics *service.AccountPerformance) {
	if !metrics.Config.UsesSharedGuard() || r.poolGuard == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	version := performanceGuardVersion(metrics.Revision, metrics.PauseGeneration)
	evidence, err := r.poolGuard.store.CompletedSnapshot(ctx, metrics.AccountID, version, metrics.Config.SharedGuard.WindowMinutes)
	if err == nil {
		// 共享证据只有整窗汇总，跨重置窗口不得用于判停。
		if metrics.StatisticsSince != nil && time.UnixMilli(evidence.StartMS).Before(*metrics.StatisticsSince) {
			return
		}
		metrics.SharedError = &evidence
	}
}

func (r *accountPerformanceRepository) Evaluate(ctx context.Context, id int64, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = lockPerformanceAccount(ctx, tx, id); err != nil {
		if errors.Is(err, service.ErrPerformanceConflict) {
			return nil // Deleted after EnabledIDs was captured.
		}
		return err
	}
	var raw []byte
	var revision, gen int64
	var paused bool
	var resumeAt *time.Time
	// Multiple instances skip claimed rows. Configuration and release use the same lock.
	err = tx.QueryRowContext(ctx, `SELECT config,revision,paused,pause_generation,resume_at FROM account_performance_monitors WHERE account_id=$1 FOR UPDATE SKIP LOCKED`, id).Scan(&raw, &revision, &paused, &gen, &resumeAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var cfg service.PerformanceConfig
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	if paused {
		if resumeAt == nil || now.Before(*resumeAt) {
			return nil
		}
		_, err = tx.ExecContext(ctx, `UPDATE account_performance_monitors SET paused=false,paused_at=NULL,resume_at=NULL,statistics_since=$2,reason='',revision=revision+1,updated_at=NOW() WHERE account_id=$1`, id, now)
		if err != nil {
			return err
		}
		evidence, err := json.Marshal(map[string]any{"statistics_since": now, "scheduled_resume_at": resumeAt})
		if err != nil {
			return err
		}
		if err = performanceAudit(ctx, tx, id, "resume", 0, revision+1, gen, evidence); err != nil {
			return err
		}
		return tx.Commit()
	}
	if !cfg.Enabled {
		return nil
	}
	if err = cfg.Validate(); err != nil {
		return err
	}
	metrics, err := readAccountPerformanceWithSQL(ctx, tx, []int64{id}, now, accountDecisionSQL)
	if err != nil {
		return err
	}
	m := metrics[id]
	r.sharedEvidence(ctx, &m)
	if cfg.UsesSharedGuard() && cfg.SharedGuard.Mode == "observe" && m.SharedError != nil {
		slog.Info("performance guard comparison", "account_id", id, "local_total", m.UpstreamError.Total, "local_failed", m.UpstreamError.Failures, "shared_total", m.SharedError.Total, "shared_failed", m.SharedError.Failures, "excluded", m.SharedError.Excluded, "ready", m.SharedError.Ready)
	}
	reasons := m.Breaches()
	if len(reasons) == 0 {
		if err = tx.Rollback(); err != nil {
			return err
		}
		r.display.publishSnapshot(ctx, performanceDisplayJob{id, int(m.WindowEnd.Sub(m.WindowStart) / time.Minute)}, m.WindowEnd, m, "")
		return nil
	}
	_, err = tx.ExecContext(ctx, `UPDATE account_performance_monitors SET paused=true,pause_generation=pause_generation+1,paused_at=$2,reason=$3,updated_at=NOW(),resume_at=CASE WHEN $4::int>0 THEN $2::timestamptz+$4::int*INTERVAL '1 minute' ELSE NULL END WHERE account_id=$1`, id, now, strings.Join(reasons, ","), cfg.PauseMinutes)
	if err != nil {
		return err
	}
	evidence, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err = performanceAudit(ctx, tx, id, "pause", 0, revision, gen+1, evidence); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	r.display.publishSnapshot(ctx, performanceDisplayJob{id, int(m.WindowEnd.Sub(m.WindowStart) / time.Minute)}, m.WindowEnd, m, "")
	return nil
}

func (r *accountPerformanceRepository) Events(ctx context.Context, id int64) ([]service.PerformanceEvent, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,action,actor_id,revision,pause_generation,evidence,created_at FROM account_performance_events WHERE account_id=$1 ORDER BY id DESC LIMIT 50`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.PerformanceEvent, 0)
	for rows.Next() {
		var e service.PerformanceEvent
		if err := rows.Scan(&e.ID, &e.Action, &e.ActorID, &e.Revision, &e.PauseGeneration, &e.Evidence, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func ProvideAccountPerformanceRepository(db *sql.DB, rdb *redis.Client, cfg *config.Config, accounts service.AccountRepository) service.AccountPerformanceRepository {
	repository := NewAccountPerformanceRepository(db, rdb, cfg)
	if r, ok := repository.(*accountPerformanceRepository); ok {
		r.poolGuard = newAccountPoolErrorGuard(db, rdb, cfg.Database.DBName, accounts)
	}
	return repository
}
