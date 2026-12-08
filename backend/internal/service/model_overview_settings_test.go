package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeModelOverviewConfig(t *testing.T) {
	want := ModelOverviewConfig{
		RateDescription: strings.Repeat("费", 1000),
		Cards: []ModelOverviewCardConfig{
			{
				GroupID: 7, Title: strings.Repeat("模", 200), Description: strings.Repeat("型", 500),
				Tag: strings.Repeat("签", 80), SortOrder: -3, Hidden: true,
			},
			{GroupID: 2, Title: "第二张", SortOrder: -9},
		},
	}
	first := want.Cards[0]
	first.Title = " " + first.Title + "超 "
	first.Description = "\n" + first.Description + "超\n"
	first.Tag = "\t" + first.Tag + "超\t"
	input := ModelOverviewConfig{
		RateDescription: "　" + want.RateDescription + "超　",
		Cards: []ModelOverviewCardConfig{
			{GroupID: 0}, first, {GroupID: 7, Title: "duplicate"}, {GroupID: -3},
			{GroupID: 2, Title: "　第二张\n", SortOrder: -9},
		},
	}
	require.Equal(t, want, NormalizeModelOverviewConfig(input))
	require.Equal(t, first, input.Cards[1])
	require.Equal(t, want, NormalizeModelOverviewConfig(want))

	raw, err := json.Marshal(input)
	require.NoError(t, err)
	require.Equal(t, want, ParseModelOverviewConfig(string(raw)))
}

func TestParseModelOverviewConfigEmptyOrInvalid(t *testing.T) {
	for _, raw := range []string{"", "null", "{}", `{"rate_description":"partial","cards":false}`, `{"cards":[{"group_id":-1},{}]}`} {
		require.Equal(t, ModelOverviewConfig{}, ParseModelOverviewConfig(raw), "input %q", raw)
	}
}
