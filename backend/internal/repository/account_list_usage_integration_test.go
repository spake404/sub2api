//go:build integration

package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestAccountListStatsRollupAndBoundaries(t *testing.T) {
	f := newChannelOperationsFixture(t)
	ctx := context.Background()
	from := time.Date(2001, 1, 2, 0, 0, 0, 0, time.UTC)
	until := from.Add(6 * time.Minute)
	for _, v := range []struct {
		id string
		at time.Time
	}{{"list-closed", from.Add(time.Minute)}, {"list-tail", from.Add(5 * time.Minute)}, {"list-excluded", until}} {
		_, err := integrationDB.Exec(`INSERT INTO usage_logs(user_id,api_key_id,account_id,request_id,model,input_tokens,total_cost,actual_cost,account_stats_cost,account_rate_multiplier,created_at) VALUES($1,$2,$3,$4,'fixture',100,50,10,4,0.5,$5)`, f.user, f.key, f.account, v.id, v.at)
		require.NoError(t, err)
	}
	repo := newUsageLogRepositoryWithSQL(nil, integrationDB)
	_, err := repo.GetAccountListStatsBatch(ctx, []int64{f.account}, from, until)
	require.ErrorIs(t, err, service.ErrAccountUsageBuilding)
	// Only the complete old bucket is summarized; the last minute stays raw.
	_, err = integrationDB.Exec(`INSERT INTO account_usage_financial_rollups(bucket,account_id,model,public_model,requests,tokens,standard_charge,user_charge,account_charge,duration_sum,duration_count) VALUES($1,$2,'fixture','fixture',1,100,50,10,2,0,0)`, from, f.account)
	require.NoError(t, err)
	_, err = integrationDB.Exec(`DELETE FROM account_usage_financial_pending WHERE bucket=$1`, from)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = integrationDB.Exec(`DELETE FROM account_usage_financial_rollups WHERE account_id=$1`, f.account)
	})
	got, err := repo.GetAccountListStatsBatch(ctx, []int64{f.account, f.outsider}, from, until)
	require.NoError(t, err)
	require.Equal(t, int64(2), got[f.account].Requests)
	require.Equal(t, int64(200), got[f.account].Tokens)
	require.InDelta(t, 4, got[f.account].Cost, 1e-9)
	require.InDelta(t, 20, got[f.account].UserCost, 1e-9)
	require.Zero(t, got[f.outsider].Requests)
	_, err = integrationDB.Exec(`INSERT INTO account_profit_legacy_buckets(bucket) VALUES($1)`, from)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = integrationDB.Exec(`DELETE FROM account_profit_legacy_buckets WHERE bucket=$1`, from) })
	_, err = repo.GetAccountListStatsBatch(ctx, []int64{f.account}, from, until)
	require.ErrorIs(t, err, service.ErrAccountUsageBuilding)
	_, err = integrationDB.Exec(`DELETE FROM account_profit_legacy_buckets WHERE bucket=$1`, from)
	require.NoError(t, err)
	// Late edits dirty the old bucket. Never return the old aggregate or scan
	// all raw history while the aggregation worker catches up.
	_, err = integrationDB.Exec(`UPDATE usage_logs SET actual_cost=12 WHERE account_id=$1 AND request_id='list-closed'`, f.account)
	require.NoError(t, err)
	_, err = repo.GetAccountListStatsBatch(ctx, []int64{f.account}, from, until)
	require.ErrorIs(t, err, service.ErrAccountUsageBuilding)
}

// Compare the list against the original financial window, including partial
// buckets on both sides of midnight and the free-tier cost fallback.
func TestAccountListStatsFinancialParity(t *testing.T) {
	ctx := context.Background()
	midnight := time.Date(1985, 2, 10, 0, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	start, end := midnight.Add(-5*time.Minute), midnight.Add(10*time.Minute)
	t.Cleanup(func() {
		_, _ = integrationDB.Exec(`DELETE FROM account_usage_financial_pending WHERE bucket >= $1 AND bucket < $2`, start, end)
	})
	f := newChannelOperationsFixture(t)
	_, err := integrationDB.Exec(`INSERT INTO usage_logs(user_id,api_key_id,account_id,request_id,model,input_tokens,output_tokens,cache_creation_tokens,cache_read_tokens,total_cost,actual_cost,account_stats_cost,account_rate_multiplier,rate_multiplier,customer_cost_details,created_at)
 SELECT $1,$2,$3,'parity-'||i,'fixture',10,5,3,2,10,7,CASE WHEN i%2=0 THEN 4 END,0.5,1,'{"free_fast":true,"total_cost":6,"multiplier":1}'::jsonb,$4::timestamptz + i*interval '1 minute' FROM generate_series(0,14) i`, f.user, f.key, f.account, start)
	require.NoError(t, err)
	_, err = integrationDB.Exec(`INSERT INTO account_usage_financial_rollups(bucket,account_id,model,public_model,requests,tokens,standard_charge,user_charge,account_charge,duration_sum,duration_count)
 SELECT account_usage_bucket(created_at),account_id,model,public_model,sum(requests),sum(tokens),sum(standard_charge),sum(user_charge),sum(account_charge),0,0 FROM account_usage_financial_events WHERE account_id=$1 GROUP BY 1,2,3,4`, f.account)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = integrationDB.Exec(`DELETE FROM account_usage_financial_rollups WHERE account_id=$1`, f.account)
	})
	_, err = integrationDB.Exec(`DELETE FROM account_usage_financial_pending WHERE bucket >= $1 AND bucket < $2`, start, end)
	require.NoError(t, err)
	repo := newUsageLogRepositoryWithSQL(nil, integrationDB)
	old := strings.ReplaceAll(accountUsageWindow, "($3::bigint=0 OR account_id=$3)", "account_id=ANY($3::bigint[])") + ` SELECT sum(requests),sum(tokens),sum(account_charge),sum(standard_charge),sum(user_charge) FROM facts GROUP BY account_id`
	for _, tc := range []struct {
		name        string
		from, until time.Time
		count       int64
	}{
		{"cross_midnight", start.Add(time.Minute), end.Add(-time.Minute), 13},
		{"aligned", midnight, midnight.Add(5 * time.Minute), 5},
		{"one_partial_bucket", midnight.Add(time.Minute), midnight.Add(3 * time.Minute), 2},
		{"lifetime", time.Unix(0, 0).UTC(), end, 15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests, tokens int64
			var cost, standard, user float64
			ids := []int64{f.account, f.outsider}
			require.NoError(t, integrationDB.QueryRowContext(ctx, old, tc.from, tc.until, pq.Array(ids)).Scan(&requests, &tokens, &cost, &standard, &user))
			got, err := repo.GetAccountListStatsBatch(ctx, ids, tc.from, tc.until)
			require.NoError(t, err)
			a := got[f.account]
			require.Equal(t, tc.count, requests)
			require.Equal(t, tc.count*20, tokens)
			require.Equal(t, requests, a.Requests)
			require.Equal(t, tokens, a.Tokens)
			require.Equal(t, cost, a.Cost)
			require.Equal(t, standard, a.StandardCost)
			require.Equal(t, user, a.UserCost)
			if tc.name == "lifetime" {
				require.Equal(t, 37.0, a.Cost)
			}
			require.Zero(t, got[f.outsider].Requests)
		})
	}
}
