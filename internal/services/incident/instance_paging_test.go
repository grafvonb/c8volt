// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package incident_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"testing"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/incident"
	"github.com/grafvonb/c8volt/testx"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/stretchr/testify/require"
)

// TestSearchProcessInstanceIncidentPaging exercises actual generated requests and
// wire metadata for every adapter, including a failure after a matching row.
func TestSearchProcessInstanceIncidentPaging(t *testing.T) {
	const (
		match = `{"incidentKey":"1","processInstanceKey":"12","tenantId":"tenant-a","state":"ACTIVE","errorType":"JOB_NO_RETRIES","errorMessage":"blocked"}`
		other = `{"incidentKey":"2","processInstanceKey":"12","tenantId":"tenant-a","state":"ACTIVE","errorType":"JOB_NO_RETRIES","errorMessage":"another failure"}`
	)
	type page struct {
		from   int
		after  string
		result string
		status int
	}
	for _, version := range []toolx.CamundaVersion{toolx.V88, toolx.V89, toolx.V810} {
		t.Run(string(version), func(t *testing.T) {
			for _, tt := range []struct {
				name        string
				pages       []page
				err         error
				empty       bool
				wantPartial bool
			}{
				{name: "explicit empty result", empty: true, pages: []page{
					{result: `{"items":[],"page":{"totalItems":0}}`},
				}},
				{name: "sparse cursor then short filtered page", pages: []page{
					{result: `{"items":[],"page":{"totalItems":2,"endCursor":"first"}}`},
					{after: "first", result: `{"items":[` + other + `],"page":{"totalItems":2,"endCursor":"second"}}`},
					{after: "second", result: `{"items":[` + match + `],"page":{"totalItems":2}}`},
				}},
				{name: "short capped offset page", pages: []page{
					{result: `{"items":[` + other + `],"page":{"totalItems":1,"hasMoreTotalItems":true}}`},
					{from: 1, result: `{"items":[` + match + `],"page":{"totalItems":2}}`},
				}},
				{name: "capped traversal covers more than the cap", pages: []page{
					{result: `{"items":[` + other + `],"page":{"totalItems":1,"hasMoreTotalItems":true,"endCursor":"first"}}`},
					{after: "first", result: `{"items":[` + match + `],"page":{"totalItems":1,"hasMoreTotalItems":true,"endCursor":"second"}}`},
					{after: "second", result: `{"items":[],"page":{"totalItems":1,"hasMoreTotalItems":true}}`},
				}},
				{name: "empty without progress", pages: []page{
					{result: `{"items":[],"page":{"totalItems":1}}`},
				}, err: d.ErrMalformedResponse},
				{name: "missing total", pages: []page{
					{result: `{"items":[],"page":{}}`},
				}, err: d.ErrMalformedResponse},
				{name: "contradictory total", pages: []page{
					{result: `{"items":[` + match + `],"page":{"totalItems":0}}`},
				}, err: d.ErrMalformedResponse},
				{name: "later exact total drops to the observations so far", wantPartial: true, pages: []page{
					{result: `{"items":[` + match + `],"page":{"totalItems":2,"endCursor":"first"}}`},
					{after: "first", result: `{"items":[],"page":{"totalItems":1}}`},
				}, err: d.ErrMalformedResponse},
				{name: "duplicate cursor rows cannot satisfy exact total", wantPartial: true, pages: []page{
					{result: `{"items":[` + match + `],"page":{"totalItems":2,"endCursor":"first"}}`},
					{after: "first", result: `{"items":[` + match + `],"page":{"totalItems":2}}`},
				}, err: d.ErrMalformedResponse},
				{name: "negative total", pages: []page{
					{result: `{"items":[],"page":{"totalItems":-1}}`},
				}, err: d.ErrMalformedResponse},
				{name: "missing cursor after cursor request", pages: []page{
					{result: `{"items":[],"page":{"totalItems":2,"endCursor":"first"}}`},
					{after: "first", result: `{"items":[` + other + `],"page":{"totalItems":2}}`},
				}, err: d.ErrMalformedResponse},
				{name: "repeated cursor", pages: []page{
					{result: `{"items":[],"page":{"totalItems":1,"endCursor":"first"}}`},
					{after: "first", result: `{"items":[],"page":{"totalItems":1,"endCursor":"first"}}`},
				}, err: d.ErrMalformedResponse},
				{name: "repeated offset page", wantPartial: true, pages: []page{
					{result: `{"items":[` + match + `],"page":{"totalItems":2}}`},
					{from: 1, result: `{"items":[` + match + `],"page":{"totalItems":2}}`},
				}, err: d.ErrMalformedResponse},
				{name: "capped empty page after matching evidence", wantPartial: true, pages: []page{
					{result: `{"items":[` + match + `],"page":{"totalItems":1,"hasMoreTotalItems":true}}`},
					{from: 1, result: `{"items":[],"page":{"totalItems":1,"hasMoreTotalItems":true}}`},
				}, err: d.ErrMalformedResponse},
				{name: "late unavailable after matching evidence", wantPartial: true, pages: []page{
					{result: `{"items":[` + match + `],"page":{"totalItems":2,"endCursor":"first"}}`},
					{after: "first", result: `{"title":"Service Unavailable"}`, status: http.StatusServiceUnavailable},
				}, err: d.ErrUnavailable},
			} {
				t.Run(tt.name, func(t *testing.T) {
					calls := &testx.AtomicCounter{}
					server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						index := int(calls.Inc()) - 1
						if r.Method != http.MethodPost || r.URL.Path != "/v2/process-instances/12/incidents/search" || index >= len(tt.pages) {
							t.Errorf("unexpected incident request %d: %s %s", index, r.Method, r.URL.Path)
							w.WriteHeader(http.StatusBadRequest)
							return
						}
						want := tt.pages[index]
						var body struct {
							Page struct {
								After string
								From  *int
								Limit int
							}
							Filter map[string]any
						}
						if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
							t.Errorf("decode incident request: %v", err)
							w.WriteHeader(http.StatusBadRequest)
							return
						}
						if body.Page.After != want.after || body.Page.Limit != 1000 ||
							(want.after == "" && (body.Page.From == nil || *body.Page.From != want.from)) ||
							(want.after != "" && body.Page.From != nil) {
							t.Errorf("page %d: got %+v, want offset %d and cursor %q", index, body.Page, want.from, want.after)
						}
						if version == toolx.V88 && body.Filter != nil {
							t.Errorf("8.8 query sent an incident filter: %v", body.Filter)
						}
						if version != toolx.V88 && (body.Filter["tenantId"] != "tenant-a" || body.Filter["state"] != "ACTIVE" || body.Filter["errorType"] != "JOB_NO_RETRIES") {
							t.Errorf("%s query lost a server filter: %v", version, body.Filter)
						}
						w.Header().Set("Content-Type", "application/json")
						if want.status != 0 {
							w.WriteHeader(want.status)
						}
						io.WriteString(w, want.result)
					}))
					t.Cleanup(server.Close)

					cfg := testConfig()
					cfg.App.CamundaVersion, cfg.App.Tenant = version, "tenant-a"
					cfg.APIs.Camunda.BaseURL = server.URL + "/v2"
					svc, err := incident.New(cfg, server.Client(), slog.New(slog.DiscardHandler))
					require.NoError(t, err)
					items, err := svc.SearchProcessInstanceIncidents(t.Context(), "12", services.WithIncidentErrorType("job_no_retries"), services.WithIncidentErrorMessage("blocked"))
					if tt.err != nil {
						require.ErrorIs(t, err, tt.err)
						if version == toolx.V810 && tt.wantPartial {
							require.Len(t, items, 1, "preserve prior incident evidence for existing consumers")
							require.Equal(t, "1", items[0].IncidentKey)
						} else {
							require.Empty(t, items)
						}
					} else {
						require.NoError(t, err)
						if tt.empty {
							require.Empty(t, items)
						} else {
							require.Len(t, items, 1)
							require.Equal(t, "1", items[0].IncidentKey)
						}
					}
					require.EqualValues(t, len(tt.pages), calls.Load())
				})
			}
		})
	}
}

// TestSearchProcessInstanceIncidentWireTotals preserves real zero totals and
// rejects missing or null metadata, including after a valid direct match.
func TestSearchProcessInstanceIncidentWireTotals(t *testing.T) {
	const match = `{"items":[{"incidentKey":"1","processInstanceKey":"12","tenantId":"tenant-a","state":"ACTIVE"}],"page":{"totalItems":1,"hasMoreTotalItems":true,"endCursor":"more"}}`
	for _, tt := range []struct {
		name, response string
		valid          bool
	}{
		{name: "explicit zero", response: `{"items":[],"page":{"totalItems":0}}`, valid: true},
		{name: "omitted page", response: `{"items":[]}`},
		{name: "null page", response: `{"items":[],"page":null}`},
		{name: "omitted total", response: `{"items":[],"page":{}}`},
		{name: "null total", response: `{"items":[],"page":{"totalItems":null}}`},
	} {
		for _, late := range []bool{false, true} {
			name := tt.name
			if late {
				if tt.valid {
					continue
				}
				name = "later " + name
			}
			t.Run(name, func(t *testing.T) {
				calls := &testx.AtomicCounter{}
				server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					index := calls.Inc()
					if r.Method != http.MethodPost || r.URL.Path != "/v2/process-instances/12/incidents/search" || index > 2 {
						t.Errorf("unexpected incident request %d: %s %s", index, r.Method, r.URL.Path)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					if index == 1 && late {
						io.WriteString(w, match)
						return
					}
					io.WriteString(w, tt.response)
				}))
				t.Cleanup(server.Close)
				cfg := testConfig()
				cfg.App.CamundaVersion, cfg.App.Tenant = toolx.V810, "tenant-a"
				cfg.APIs.Camunda.BaseURL = server.URL + "/v2"
				svc, err := incident.New(cfg, server.Client(), slog.New(slog.DiscardHandler))
				require.NoError(t, err)
				items, err := svc.SearchProcessInstanceIncidents(t.Context(), "12")
				if tt.valid {
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, d.ErrMalformedResponse)
				}
				if late {
					require.Len(t, items, 1, "preserve prior incident evidence for existing consumers")
					require.Equal(t, "1", items[0].IncidentKey)
					require.EqualValues(t, 2, calls.Load())
				} else {
					require.Empty(t, items)
					require.EqualValues(t, 1, calls.Load())
				}
			})
		}
	}
}
