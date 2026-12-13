package admin

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestModelOverviewAnonymousSetting(t *testing.T) {
	handler, repo := newStepUpSwitchTestHandler(t, map[string]string{
		service.SettingKeyModelPlazaEnabled:     "true",
		service.SettingKeyModelPlazaRequireAuth: "true",
	})
	for _, step := range []struct {
		body map[string]any
		want bool
	}{
		{map[string]any{"site_name": "Legacy"}, false},
		{map[string]any{"model_overview_allow_anonymous": true, "model_plaza_require_auth": true}, true},
		{map[string]any{"site_name": "Public overview"}, true},
		{map[string]any{"model_overview_allow_anonymous": false, "model_plaza_require_auth": false}, false},
		{map[string]any{"site_name": "Public pricing"}, false},
	} {
		rec := doUpdateSettings(t, handler, step.body, nil)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Equal(t, step.want, gjson.Get(rec.Body.String(), "data.model_overview_allow_anonymous").Value())
		require.Equal(t, strconv.FormatBool(step.want), repo.values[service.SettingKeyModelOverviewAllowAnonymous])
		public, err := handler.settingService.GetPublicSettings(context.Background())
		require.NoError(t, err)
		require.Equal(t, step.want, public.ModelOverviewAllowAnonymous)
		injected, err := handler.settingService.GetPublicSettingsForInjection(context.Background())
		require.NoError(t, err)
		require.Equal(t, step.want, injected.(*service.PublicSettingsInjectionPayload).ModelOverviewAllowAnonymous)
	}
}
