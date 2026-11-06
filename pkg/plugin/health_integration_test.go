//go:build integration

package plugin

import (
	"context"
	"os"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// Run with `make test-integration` (loads .env). Each target is skipped when its URL or
// token is not set. MATOMO6_URL/MATOMO6_VIEW_TOKEN point at the optional 6.x dev stack.
func TestIntegrationHealth(t *testing.T) {
	targets := []struct{ name, url, token, json string }{
		{"local view token", os.Getenv("MATOMO_URL"), os.Getenv("MATOMO_VIEW_TOKEN"), `{"defaultSiteId":1}`},
		{"local superuser token", os.Getenv("MATOMO_URL"), os.Getenv("MATOMO_SUPERUSER_TOKEN"), `{}`},
		{"local wrong token", os.Getenv("MATOMO_URL"), "ffffffffffffffffffffffffffffffff", `{}`},
		{"local view token, site 3 as default", os.Getenv("MATOMO_URL"), os.Getenv("MATOMO_VIEW_TOKEN"), `{"defaultSiteId":3}`},
		{"local wrong path", os.Getenv("MATOMO_URL") + "nope/", os.Getenv("MATOMO_VIEW_TOKEN"), `{}`},
		{"matomo6 view token", os.Getenv("MATOMO6_URL"), os.Getenv("MATOMO6_VIEW_TOKEN"), `{}`},
		{"matomo6 view-scoped superuser token", os.Getenv("MATOMO6_URL"), os.Getenv("MATOMO6_SCOPED_TOKEN"), `{}`},
		{"cloud", os.Getenv("MATOMO_CLOUD_URL"), os.Getenv("MATOMO_CLOUD_TOKEN"), `{}`},
	}
	for _, tg := range targets {
		t.Run(tg.name, func(t *testing.T) {
			if tg.url == "" || tg.token == "" {
				t.Skip("not configured")
			}
			inst, err := NewDatasource(context.Background(), backend.DataSourceInstanceSettings{
				URL: tg.url, JSONData: []byte(tg.json),
				DecryptedSecureJSONData: map[string]string{"tokenAuth": tg.token},
			})
			if err != nil {
				t.Fatal(err)
			}
			res, err := inst.(*Datasource).CheckHealth(context.Background(), &backend.CheckHealthRequest{})
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s: %s", res.Status, res.Message)
		})
	}
}
