package matomo

import (
	"errors"
	"net/url"
	"testing"
)

func TestIsAllowedMethod(t *testing.T) {
	allowed := []string{
		"VisitsSummary.get", "Actions.getPageUrls", "Referrers.getReferrerType", "Goals.get",
		"UserCountry.getCountry", "DevicesDetection.getType", "API.getReportMetadata",
		"API.getProcessedReport", "API.getRowEvolution", "API.getSuggestedValuesForSegment",
		"API.getMatomoVersion", "SitesManager.getSitesWithAtLeastViewAccess", "Live.getCounters",
		"Live.getLastVisitsDetails", "Annotations.getAll", "SegmentEditor.getAll",
		"Funnels.getFunnelFlow", "MediaAnalytics.get", "MultiChannelConversionAttribution.getChannelAttribution",
		BulkMethod,
	}
	for _, m := range allowed {
		if !IsAllowedMethod(m) {
			t.Errorf("%s should be allowed", m)
		}
	}
	denied := []string{
		// writes
		"Annotations.add", "Annotations.delete", "Annotations.save", "SitesManager.addSite",
		"SitesManager.updateSite", "SitesManager.deleteSite", "UsersManager.addUser",
		"UsersManager.setUserAccess", "UsersManager.createAppSpecificTokenAuth", "Goals.addGoal",
		"Goals.deleteGoal", "SegmentEditor.add", "CoreAdminHome.invalidateArchivedReports",
		"CoreAdminHome.runScheduledTasks", "ScheduledReports.sendReport",
		"MultiChannelConversionAttribution.setGoalAttribution",
		// reads outside the allowlist (sensitive, external calls or expensive)
		"UsersManager.getUsers", "UsersManager.getTokenAuth", "API.getSettings",
		"SitesManager.getAllSites", "SitesManager.getSitesWithAdminAccess", "Live.getVisitorProfile",
		"SEO.getRank", "ImageGraph.get", "CorePluginsAdmin.getNumberOfPluginUpdates",
		"HeatmapSessionRecording.getRecordedSessions", "Nope.get",
		// shape tricks
		"", "VisitsSummary", "VisitsSummary.", ".get", "VisitsSummary.GET", "VisitsSummary.Get",
		"visitsSummary.get.x", "VisitsSummary.get&method=Annotations.add", "VisitsSummary.get ",
		"Visits_Summary.get", "VisitsSummary.get\nAnnotations.add", "VisitsSummary.get1",
	}
	for _, m := range denied {
		if IsAllowedMethod(m) {
			t.Errorf("%q should be denied", m)
		}
	}
}

func bulk(items ...string) url.Values {
	v := url.Values{}
	for i, it := range items {
		v.Set("urls["+string(rune('0'+i))+"]", it)
	}
	return v
}

func TestCheckCallBulk(t *testing.T) {
	ok := bulk("method=VisitsSummary.get&idSite=1&period=day&date=last7",
		"method=Goals.get&idSite=1&period=range&date=last30")
	if err := CheckCall(BulkMethod, ok); err != nil {
		t.Fatalf("valid bulk rejected: %v", err)
	}

	cases := map[string]url.Values{
		"inner write":            bulk("method=VisitsSummary.get&idSite=1", "method=Annotations.add&idSite=1&note=x"),
		"inner write url-escape": bulk("method=Annotations%2Eadd&idSite=1"),
		"nested bulk":            bulk("method=API.getBulkRequest&urls[0]=method%3DAnnotations.add"),
		"nested urls only":       bulk("method=VisitsSummary.get&urls[0]=method%3DAnnotations.add"),
		"inner token_auth":       bulk("method=VisitsSummary.get&token_auth=abc"),
		"inner module":           bulk("method=VisitsSummary.get&module=CoreAdminHome"),
		"inner format":           bulk("method=VisitsSummary.get&format=xml"),
		"two methods":            bulk("method=VisitsSummary.get&method=Annotations.add"),
		"no method":              bulk("idSite=1"),
		"denied read":            bulk("method=UsersManager.getUsers"),
		"empty":                  {},
		"unparsable":             bulk("method=VisitsSummary.get&%zz"),
		"plain urls key":         {"urls": {"method=VisitsSummary.get"}},
		"urls[] key":             {"urls[]": {"method=VisitsSummary.get"}},
		"nested urls key":        {"urls[0][x]": {"method=VisitsSummary.get"}},
		"uppercase URLS key":     {"URLS[0]": {"method=Annotations.add"}},
		"duplicate item key":     {"urls[0]": {"method=VisitsSummary.get", "method=Annotations.add"}},
		"inner nested urls key":  bulk("method=VisitsSummary.get&urls=x"),
	}
	for name, params := range cases {
		if err := CheckCall(BulkMethod, params); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%s: want ErrNotAllowed, got %v", name, err)
		}
	}
}

func TestCheckCallReservedParams(t *testing.T) {
	for _, k := range []string{"token_auth", "module", "method", "format", "force_api_session"} {
		p := url.Values{"idSite": {"1"}, k: {"x"}}
		if err := CheckCall("VisitsSummary.get", p); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%s: want ErrNotAllowed, got %v", k, err)
		}
	}
	if err := CheckCall("VisitsSummary.get", bulk("method=Annotations.add")); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("urls[] on non-bulk method: want ErrNotAllowed, got %v", err)
	}
	if err := CheckCall("VisitsSummary.get", url.Values{"idSite": {"1"}, "period": {"day"}}); err != nil {
		t.Errorf("plain read rejected: %v", err)
	}
}
