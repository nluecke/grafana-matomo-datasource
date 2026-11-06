package plugin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/nluecke/grafana-matomo-datasource/pkg/matomo/matomotest"
)

const (
	sitesJSON = `[{"idsite":1,"name":"Demo Shop","timezone":"Europe/Berlin","currency":"EUR"},` +
		`{"idsite":2,"name":"Docs Portal","timezone":"America/New_York","currency":"USD"}]`
)

func newDS(t *testing.T, rawURL, jsonData, key string) *Datasource {
	t.Helper()
	inst, err := NewDatasource(context.Background(), backend.DataSourceInstanceSettings{
		UID:                     "test",
		URL:                     rawURL,
		JSONData:                []byte(jsonData),
		DecryptedSecureJSONData: map[string]string{"tokenAuth": key},
	})
	if err != nil {
		t.Fatal(err)
	}
	return inst.(*Datasource)
}

func health(t *testing.T, ds *Datasource) *backend.CheckHealthResult {
	t.Helper()
	res, err := ds.CheckHealth(context.Background(), &backend.CheckHealthRequest{})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// assertClean checks that a health message does not leak connection details or secrets.
func assertClean(t *testing.T, msg, serverURL string) {
	t.Helper()
	u, _ := url.Parse(serverURL)
	for _, s := range []string{u.Host, u.Hostname(), u.Port(), matomotest.Key, "127.0.0.1", "dial tcp", "connection refused"} {
		if s != "" && strings.Contains(msg, s) {
			t.Errorf("message %q contains %q", msg, s)
		}
	}
}

func TestHealthOK(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("API.getMatomoVersion", `{"value":"5.14.2"}`)
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", sitesJSON)
	s.OnJSON("SitesManager.getSitesIdWithAdminAccess", `[]`)

	res := health(t, newDS(t, s.URL+"/index.php", `{"defaultSiteId":2}`, matomotest.Key))
	if res.Status != backend.HealthStatusOk || res.Message != "Connected to Matomo 5.14.2. 2 sites visible." {
		t.Fatalf("got %v %q", res.Status, res.Message)
	}
	for _, r := range s.Requests() {
		if r.Method != http.MethodPost || r.RawQuery != "" {
			t.Errorf("health request %s ?%s must be a POST without query", r.Method, r.RawQuery)
		}
	}
}

func TestHealthAdminHint(t *testing.T) {
	for _, c := range []struct{ version, want string }{
		{"5.14.2", "a token of a user with view access only is enough"},
		{"6.1.0-alpha.20261104180410", `a token with access level "view" is enough`},
	} {
		s := matomotest.New()
		s.OnJSON("API.getMatomoVersion", `{"value":"`+c.version+`"}`)
		s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", `[{"idsite":1,"name":"x","timezone":"UTC"}]`)
		s.OnJSON("SitesManager.getSitesIdWithAdminAccess", `[1]`)
		res := health(t, newDS(t, s.URL, `{}`, matomotest.Key))
		s.Close()
		if res.Status != backend.HealthStatusOk || !strings.Contains(res.Message, "admin rights on 1 site") ||
			!strings.Contains(res.Message, c.want) || !strings.Contains(res.Message, "1 site visible") {
			t.Errorf("%s: got %v %q", c.version, res.Status, res.Message)
		}
	}
}

func TestHealthAdminLookupFailureIsIgnored(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("API.getMatomoVersion", `{"value":"5.14.2"}`)
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", sitesJSON)
	// SitesManager.getSitesIdWithAdminAccess not registered → 400 error
	if res := health(t, newDS(t, s.URL, `{}`, matomotest.Key)); res.Status != backend.HealthStatusOk {
		t.Fatalf("got %v %q", res.Status, res.Message)
	}
}

func TestHealthOldVersion(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("API.getMatomoVersion", `{"value":"4.16.1"}`)
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", sitesJSON)
	s.OnJSON("SitesManager.getSitesIdWithAdminAccess", `[]`)
	res := health(t, newDS(t, s.URL, `{}`, matomotest.Key))
	if res.Status != backend.HealthStatusOk || !strings.Contains(res.Message, "Matomo 4 is not tested") {
		t.Fatalf("got %v %q", res.Status, res.Message)
	}
}

func TestHealthErrors(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*matomotest.Server)
		path  string
		key   string
		json  string
		want  string
	}{
		{"wrong token", func(*matomotest.Server) {}, "/", "ffffffffffffffffffffffffffffffff", `{}`, "Matomo rejected the token (401)"},
		{"no site access", func(s *matomotest.Server) {
			s.On("API.getMatomoVersion", matomotest.Response{Status: 401,
				Body: `{"result":"error","message":"You can't access this resource as it requires view access for at least one website."}`})
		}, "/", matomotest.Key, `{}`, "no view access to any site"},
		{"empty site list", func(s *matomotest.Server) {
			s.OnJSON("API.getMatomoVersion", `{"value":"5.14.2"}`)
			s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", `[]`)
		}, "/", matomotest.Key, `{}`, "no view access to any site"},
		{"default site not visible", func(s *matomotest.Server) {
			s.OnJSON("API.getMatomoVersion", `{"value":"5.14.2"}`)
			s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", sitesJSON)
		}, "/", matomotest.Key, `{"defaultSiteId":3}`, "default site ID 3 does not exist"},
		{"installer", func(s *matomotest.Server) {
			s.On("API.getMatomoVersion", matomotest.Response{ContentType: "text/html",
				Body: "<script>window.piwik = {installation: true};</script>"})
		}, "/", matomotest.Key, `{}`, "not installed yet"},
		{"wrong sub path", func(*matomotest.Server) {}, "/matomo/", matomotest.Key, `{}`, "No Matomo found at this URL (404)"},
		{"login page", func(s *matomotest.Server) {
			s.On("API.getMatomoVersion", matomotest.Response{Status: 403, ContentType: "text/html", Body: "<html>Sign in</html>"})
		}, "/", matomotest.Key, `{}`, "asks for a login (HTTP 403)"},
		{"other web page", func(s *matomotest.Server) {
			s.On("API.getMatomoVersion", matomotest.Response{ContentType: "text/html", Body: "<html>Welcome</html>"})
		}, "/", matomotest.Key, `{}`, "did not answer like the Matomo API"},
		{"server error", func(s *matomotest.Server) {
			s.On("API.getMatomoVersion", matomotest.Response{Status: 500, Body: `{"result":"error","message":"SQLSTATE[HY000] mysql.internal:3306"}`})
		}, "/", matomotest.Key, `{}`, "server error (HTTP 500)"},
		{"bad JSON", func(s *matomotest.Server) {
			s.OnJSON("API.getMatomoVersion", `{"value":`)
		}, "/", matomotest.Key, `{}`, "could not read"},
		{"settings: missing token", func(*matomotest.Server) {}, "/", "", `{}`, "Token (token_auth) is missing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := matomotest.New()
			defer s.Close()
			c.setup(s)
			res := health(t, newDS(t, s.URL+c.path, c.json, c.key))
			if res.Status != backend.HealthStatusError || !strings.Contains(res.Message, c.want) {
				t.Fatalf("got %v %q, want %q", res.Status, res.Message, c.want)
			}
			assertClean(t, res.Message, s.URL)
			if strings.Contains(res.Message, "SQLSTATE") {
				t.Errorf("Matomo internals leaked: %q", res.Message)
			}
		})
	}
}

func TestHealthNetworkAndTLS(t *testing.T) {
	// connection refused
	s := httptest.NewServer(http.NotFoundHandler())
	addr := s.URL
	s.Close()
	res := health(t, newDS(t, addr, `{}`, matomotest.Key))
	if res.Status != backend.HealthStatusError || !strings.HasPrefix(res.Message, "Cannot reach Matomo.") {
		t.Fatalf("refused: got %q", res.Message)
	}
	assertClean(t, res.Message, addr)

	res = health(t, newDS(t, addr, `{"enableSecureSocksProxy":true}`, matomotest.Key))
	if !strings.Contains(res.Message, "Private Data Source Connect") {
		t.Fatalf("PDC: got %q", res.Message)
	}

	// self-signed certificate
	tlsSrv := httptest.NewTLSServer(http.NotFoundHandler())
	defer tlsSrv.Close()
	res = health(t, newDS(t, tlsSrv.URL, `{}`, matomotest.Key))
	if res.Status != backend.HealthStatusError || !strings.HasPrefix(res.Message, "TLS error") {
		t.Fatalf("TLS: got %q", res.Message)
	}
	assertClean(t, res.Message, tlsSrv.URL)
}

func TestQueryDataNotImplementedYet(t *testing.T) {
	ds := newDS(t, "https://example.org/", `{}`, matomotest.Key)
	resp, err := ds.QueryData(context.Background(), &backend.QueryDataRequest{Queries: []backend.DataQuery{{RefID: "A"}}})
	if err != nil || resp.Responses["A"].Error == nil {
		t.Fatalf("want error response, got %v %v", resp, err)
	}
}
