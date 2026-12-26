package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestRuntimeReport(t *testing.T) {
	good := "123, " + item + ",456\n[WCS2] Skills ready=True open=0 clicks=0\n[WCS2] Requests=0 frames=0 failed=False\n[WCS2] Custom player models enabled=True ready=True models=6/6 requested=6 verifiedModels=6\n[WCS2] Skill HUD ready=True, layout=panorama/layout/custom_game/wcs2_hud.xml\n"
	for _, tc := range []struct {
		input, want string
		success     bool
	}{
		{good, "NEXT: Join your server and type !wcs.", true},
		{strings.Replace(good, "enabled=True ready=True", "enabled=False ready=False", 1), "SUCCESS!", true},
		{"missing", "meta list", false},
		{item + "\n", "not confirmed", false},
		{strings.Replace(good, item, item+"1", 1), "mm_extra_addons", false},
		{strings.ReplaceAll(good, "ready=True", "ready=False"), "not confirmed", false},
		{strings.Replace(good, "enabled=True ready=True", "enabled=True ready=False", 1), "not confirmed", false},
		{strings.Replace(good, "HUD ready=True", "HUD ready=False", 1), "not confirmed", false},
		{strings.Replace(good, "failed=False", "failed=True", 1), "not confirmed", false},
		{good + "[WCS2] Models missed precache. Change map and recheck wcs_hud_status.", "Change map", false},
		{good + "[WCS2] CS2 could not resolve models despite verified files.", "Restart CS2", false},
	} {
		var out strings.Builder
		ok := finishStatus(tc.input, func(args ...any) { fmt.Fprintln(&out, args...) })
		if ok != tc.success || strings.Contains(out.String(), "SUCCESS!") != tc.success || !strings.Contains(out.String(), tc.want) {
			t.Errorf("%q => %s", tc.input, out.String())
		}
	}
}
