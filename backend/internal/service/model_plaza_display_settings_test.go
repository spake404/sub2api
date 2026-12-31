package service

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestModelPlazaDisplayRules(t *testing.T) {
	for _, raw := range []string{
		"", "{", `null`, `{}`, `{"insert_after":[]}`, `{"insert_after":null}`,
		`{"insert_after":[{"group_id":1,"after_group_id":2},{"group_id":1,"after_group_id":3}]}`,
		`{"insert_after":[{"group_id":1,"after_group_id":2},{"group_id":3,"after_group_id":3}]}`,
		`{"insert_after":[{"group_id":-1,"after_group_id":2}]}`,
		`{"insert_after":[{"group_id":1}]}`,
	} {
		require.Equal(t, []PlazaGroupInsertAfter{}, parseModelPlazaDisplay(raw).InsertAfter, raw)
	}
	var cfg ModelPlazaDisplayConfig
	for id := int64(1); id <= 50; id++ {
		cfg.InsertAfter = append(cfg.InsertAfter, PlazaGroupInsertAfter{GroupID: id, AfterGroupID: id + 1})
	}
	raw, err := json.Marshal(cfg)
	require.NoError(t, err)
	require.Equal(t, cfg, parseModelPlazaDisplay(string(raw)))
	cfg.InsertAfter = append(cfg.InsertAfter, PlazaGroupInsertAfter{GroupID: 51, AfterGroupID: 52})
	require.Error(t, cfg.validate())
}
