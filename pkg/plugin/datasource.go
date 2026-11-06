// Package plugin implements the Grafana data source backend for Matomo.
package plugin

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/httpclient"
	"github.com/grafana/grafana-plugin-sdk-go/backend/instancemgmt"
	"github.com/nluecke/grafana-matomo-datasource/pkg/matomo"
	"github.com/nluecke/grafana-matomo-datasource/pkg/models"
)

var (
	_ backend.QueryDataHandler      = (*Datasource)(nil)
	_ backend.CheckHealthHandler    = (*Datasource)(nil)
	_ instancemgmt.InstanceDisposer = (*Datasource)(nil)
)

// NewDatasource creates a datasource instance for one configured Matomo connection.
// Invalid settings do not fail instance creation so that CheckHealth can report them.
func NewDatasource(ctx context.Context, s backend.DataSourceInstanceSettings) (instancemgmt.Instance, error) {
	settings, err := models.LoadPluginSettings(s)
	if err != nil {
		return nil, err
	}
	ds := &Datasource{settings: settings, uid: s.UID}
	if ds.settingsErr = settings.Validate(); ds.settingsErr != nil {
		return ds, nil
	}

	opts, err := s.HTTPClientOptions(ctx)
	if err != nil {
		return nil, fmt.Errorf("http client options: %w", err)
	}
	timeout := time.Duration(settings.TimeoutSeconds) * time.Second
	if opts.Timeouts == nil {
		t := httpclient.DefaultTimeoutOptions
		opts.Timeouts = &t
	}
	opts.Timeouts.Timeout = timeout
	httpClient, err := httpclient.New(opts)
	if err != nil {
		return nil, fmt.Errorf("http client: %w", err)
	}
	ds.httpClient = httpClient
	ds.client = matomo.NewClient(settings.RootURL, settings.Secrets.TokenAuth, httpClient, matomo.Options{MaxRetries: 3})
	return ds, nil
}

// Datasource serves queries and health checks for one Matomo instance.
type Datasource struct {
	settings    *models.PluginSettings
	uid         string
	settingsErr error
	httpClient  *http.Client
	client      *matomo.Client
}

// Dispose releases resources when the datasource settings change.
func (d *Datasource) Dispose() {
	if d.httpClient != nil {
		d.httpClient.CloseIdleConnections()
	}
}

// QueryData handles multiple queries and returns multiple responses.
// Query types are implemented in the next development phase.
func (d *Datasource) QueryData(_ context.Context, req *backend.QueryDataRequest) (*backend.QueryDataResponse, error) {
	response := backend.NewQueryDataResponse()
	for _, q := range req.Queries {
		if d.settingsErr != nil {
			response.Responses[q.RefID] = backend.ErrDataResponse(backend.StatusBadRequest, sentence(d.settingsErr.Error()))
			continue
		}
		response.Responses[q.RefID] = backend.ErrDataResponse(backend.StatusNotImplemented, "Queries are not implemented yet.")
	}
	return response, nil
}
