//go:build unit

package service

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
)

// probeRouterStub records every capacity probe and can fail chosen groups.
// It stands in for the gateway probe (an I/O boundary).
type probeRouterStub struct {
	availability map[int64]APIKeyGroupAvailability
	fail         map[int64]error
	calls        []int64
}

func (s *probeRouterStub) ProbeAPIKeyGroup(_ context.Context, group *Group, _, _ string) (APIKeyGroupAvailability, error) {
	s.calls = append(s.calls, group.ID)
	if err := s.fail[group.ID]; err != nil {
		return APIKeyGroupAvailability{}, err
	}
	return s.availability[group.ID], nil
}

// One logical request keeps a single APIKeyGroupFailover across the coordinator's
// re-admissions. The supplementary probe behind SelectRequestGroup reuses what an
// earlier attempt of the same request learned for the same model, prefers fresh
// information, and never turns an erroring probe into "no alternative".
func TestSelectRequestGroupCheckAlternativesReusesProbePerRequest(t *testing.T) {
	const body = `{"model":"gpt-5","input":"hello"}`
	newKey := func(primary int64) *APIKey {
		return &APIKey{ID: 11, UserID: 7, GroupID: &primary, GroupIDs: []int64{1, 2, 3}, User: &User{ID: 7, Balance: 10}}
	}
	groups := map[int64]*Group{
		1: {ID: 1, Platform: PlatformOpenAI, Status: StatusActive, RateMultiplier: 0.1},
		2: {ID: 2, Platform: PlatformOpenAI, Status: StatusActive, RateMultiplier: 0.2},
		3: {ID: 3, Platform: PlatformOpenAI, Status: StatusActive, RateMultiplier: 0.3},
	}
	for _, tc := range []struct {
		name        string
		firstFail   map[int64]error
		first       map[int64]APIKeyGroupAvailability
		second      map[int64]APIKeyGroupAvailability
		secondBusy2 bool
		secondFail  map[int64]error
		model       string
		wantFirst   []int64
		wantReplay  bool // a certified miss hands the body to a next attempt
		wantSecond  []int64
		wantAlt     bool
	}{
		// The first attempt probes group 1 for selection, then the supplementary
		// probe consults 2 and 3 until one keeps an alternative. An erroring or
		// timed-out probe is unknown: it keeps the alternative possible and is
		// not repeated within this request.
		{name: "failure is unknown, not no-alternative", firstFail: map[int64]error{2: errors.New("probe timeout")},
			wantFirst: []int64{1, 2}, wantReplay: true, wantSecond: []int64{1, 2, 3}, wantAlt: false},
		{name: "earlier failure is not re-probed, other candidates are", firstFail: map[int64]error{2: errors.New("probe timeout")},
			second:    map[int64]APIKeyGroupAvailability{3: {Available: true}},
			wantFirst: []int64{1, 2}, wantReplay: true, wantSecond: []int64{1, 2, 3}, wantAlt: true},
		{name: "conclusive unavailable is reused without a new probe", first: map[int64]APIKeyGroupAvailability{2: {}, 3: {}},
			wantFirst: []int64{1, 2, 3}, wantReplay: false},
		{name: "conclusive available is reused without a new probe", first: map[int64]APIKeyGroupAvailability{3: {Available: true}},
			wantFirst: []int64{1, 2, 3}, wantReplay: true, wantSecond: []int64{1, 2}, wantAlt: true},
		{name: "model change probes again", first: map[int64]APIKeyGroupAvailability{3: {Available: true}},
			second: map[int64]APIKeyGroupAvailability{3: {}}, model: "gpt-5.1",
			wantFirst: []int64{1, 2, 3}, wantReplay: true, wantSecond: []int64{1, 2, 3}, wantAlt: false},
		{name: "this attempt's own failed probe is not hidden by an older cache", first: map[int64]APIKeyGroupAvailability{2: {}, 3: {Available: true}},
			secondBusy2: true, second: map[int64]APIKeyGroupAvailability{3: {Available: true}}, secondFail: map[int64]error{3: errors.New("probe timeout")},
			wantFirst: []int64{1, 2, 3}, wantReplay: true, wantSecond: []int64{1, 2, 3}, wantAlt: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := &probeRouterStub{availability: map[int64]APIKeyGroupAvailability{1: {Available: true}}, fail: tc.firstFail}
			for id, availability := range tc.first {
				router.availability[id] = availability
			}
			svc := &APIKeyService{groupRepo: multiGroupRepoStub{groups: groups}, groupRouter: router}
			state := NewAPIKeyGroupFailover()
			defer state.Close()
			ctx := WithAPIKeyGroupFailover(context.Background(), state)
			key := newKey(1)
			require.True(t, state.ActivateForPath(ctx, key, []byte(body), true, "/v1/responses"))
			// The first attempt always asks for gpt-5; a row may change the model
			// for the second attempt to prove the cache is keyed by model.
			selected, err := svc.SelectRequestGroup(ctx, key, []string{"gpt-5"}, "token", nil, nil, true)
			require.NoError(t, err)
			require.Equal(t, int64(1), *selected.GroupID)
			state.Select(selected) // the auth middleware binds the selected group
			require.Equal(t, tc.wantFirst, router.calls)

			// Group 1 then fails upstream: the coordinator certifies the miss and
			// hands the body to the next attempt, which re-enters admission.
			state.beginUpstreamAttempt()
			state.observeUpstreamResult(ctx, nil, io.EOF)
			require.True(t, state.ForwardFailure(ctx))
			replay := state.Next(ctx)
			if !tc.wantReplay {
				require.Nil(t, replay, "no alternative: the last group keeps its own retries")
				return
			}
			require.Equal(t, []byte(body), replay)

			// Group 1 now probes unavailable; group 2 is selected.
			router.availability[1] = APIKeyGroupAvailability{}
			router.availability[2] = APIKeyGroupAvailability{Available: true, Busy: tc.secondBusy2}
			for id, availability := range tc.second {
				router.availability[id] = availability
			}
			router.fail, router.calls = tc.secondFail, nil
			key = newKey(2)
			require.True(t, state.ActivateForPath(ctx, key, []byte(body), true, "/v1/responses"))
			model := tc.model
			if model == "" {
				model = "gpt-5"
			}
			selected, err = svc.SelectRequestGroup(ctx, key, []string{model}, "token", nil, nil, true)
			require.NoError(t, err)
			require.Equal(t, int64(2), *selected.GroupID)
			state.Select(selected)
			require.Equal(t, tc.wantSecond, router.calls)
			require.Equal(t, tc.wantAlt, state.HasAlternative())
		})
	}
}
