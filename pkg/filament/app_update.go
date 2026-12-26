package filament

import "github.com/hmmdlthf/golaravel/pkg/appupdate"

// appUpdateResult is what api/version answers: golaravel's CheckResult, and
// the names this route had before it.
type appUpdateResult struct {
	appupdate.CheckResult
	ForceReload    bool   `json:"force_reload"`
	Version        string `json:"version"`
	CurrentBuildID string `json:"current_build_id,omitempty"`
}

// webUpdateRule is the rule for the panel in a browser: the panel's own
// version and build, with the words and interval of its appupdate.Manager.
func (p *Panel) webUpdateRule() appupdate.WebRule {
	mgr := p.appUpdateManager
	if mgr == nil {
		mgr = appupdate.New()
	}
	rule := mgr.GetWeb()
	if p.version != "" {
		rule.Version = p.version
	}
	if p.buildID != "" {
		rule.BuildID = p.buildID
	}
	rule.ForceReload = rule.ForceReload || p.forceReloadOnUpdate
	return rule
}

// checkAppUpdate tells a client whether a newer version of it is out. A
// client that names no platform is a browser; installed apps are judged by
// the rules of Panel.AppUpdate.
func (p *Panel) checkAppUpdate(q appupdate.CheckQuery) appUpdateResult {
	if q.Platform == "" {
		q.Platform = string(appupdate.PlatformWeb)
	}
	var res appupdate.CheckResult
	switch {
	case q.Platform == string(appupdate.PlatformWeb):
		res = appupdate.New().SetWeb(p.webUpdateRule()).Check(q)
	case p.appUpdateManager != nil:
		res = p.appUpdateManager.Check(q)
	default:
		res = appupdate.CheckResult{CurrentVersion: q.Version, CurrentBuild: q.Build}
	}
	return appUpdateResult{CheckResult: res, ForceReload: res.ForceUpdate, Version: res.LatestVersion, CurrentBuildID: q.BuildID}
}
