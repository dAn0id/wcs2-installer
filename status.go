package main

import (
	"slices"
	"strings"
)

// The native plugin passes the live addon IDs and one synchronous HUD report.
// Only called after all required files and the saved Workshop config passed.
func finishStatus(report string, emit func(...any)) bool {
	ids, replies, ok := strings.Cut(report, "\n")
	if !ok {
		emit("NOT READY. Check meta list, css_plugins list and startup errors. After installation, restart CS2 and run wcs_install_status.")
		return false
	}
	if !slices.ContainsFunc(strings.Split(ids, ","), func(s string) bool { return strings.TrimSpace(s) == item }) {
		emit("NOT READY. Check mm_extra_addons for", item, "then run wcs_install_status.")
		return false
	}
	var skills, hud, models, healthy bool
	for _, raw := range strings.Split(replies, "\n") {
		line, found := strings.CutPrefix(strings.TrimSpace(raw), "[WCS2] ")
		if !found {
			continue
		}
		switch {
		case strings.HasPrefix(line, "Skills ready="):
			skills = strings.HasPrefix(line, "Skills ready=True ")
		case strings.HasPrefix(line, "Requests="):
			healthy = strings.HasSuffix(line, " failed=False")
		case strings.HasPrefix(line, "Skill HUD ready="):
			hud = strings.HasPrefix(line, "Skill HUD ready=True,")
		case strings.HasPrefix(line, "Custom player models enabled="):
			models = strings.HasPrefix(line, "Custom player models enabled=False ") || strings.HasPrefix(line, "Custom player models enabled=True ready=True ")
		case strings.HasPrefix(line, "Models missed precache."):
			emit("NOT READY. Change map and run wcs_install_status again.")
			return false
		case strings.HasPrefix(line, "CS2 could not resolve models"):
			emit("NOT READY. Restart CS2, load a map and run wcs_install_status again.")
			return false
		}
	}
	if !healthy || !skills || !hud || !models {
		emit("Readiness not confirmed. Check wcs_hud_status and the Workshop download. Wait 90 seconds and retry wcs_install_status.")
		return false
	}
	emit("========================================")
	emit("SUCCESS! WCS2 is installed and ready.")
	emit("NEXT: Join your server and type !wcs.")
	emit("Optional: Run wcs_install_admin to select a connected player.")
	emit("Choose wcs (@wcs/admin) or root (@css/root). Verify the SteamID64 before confirming.")
	emit("========================================")
	return true
}
