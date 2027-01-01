package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/RealUptimeHQ/terraform-provider-realuptime/internal/client"
)

func TestCheckUpdateKeepsAssertionsTheDetailsPatchOmits(t *testing.T) {
	stored := map[string]any{
		"id": "chk", "account_id": "acct", "name": "API", "url": "https://a.example.com/", "type": "http",
		"interval_seconds": 60, "selected_regions": []string{"iad", "fra"},
		"assertion_body_op": "contains", "assertion_body_value": "ok", "assertion_body_case_sensitive": true,
		"assertion_status_min": 200, "assertion_status_max": 299,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /checks/chk", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"check": stored})
	})
	mux.HandleFunc("PATCH /checks/chk", func(w http.ResponseWriter, r *http.Request) {
		var patch struct {
			Name            *string  `json:"name"`
			URL             *string  `json:"url"`
			IntervalSeconds *int64   `json:"intervalSeconds"`
			Regions         []string `json:"regions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			t.Errorf("decode patch: %v", err)
		}
		if patch.Name != nil {
			stored["name"] = *patch.Name
		}
		if patch.URL != nil {
			stored["url"] = *patch.URL
		}
		if patch.IntervalSeconds != nil {
			stored["interval_seconds"] = *patch.IntervalSeconds
		}
		if patch.Regions != nil {
			stored["selected_regions"] = patch.Regions
		}
		answer := map[string]any{}
		for _, k := range []string{"id", "account_id", "name", "url", "type", "interval_seconds", "selected_regions"} {
			answer[k] = stored[k]
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"check": answer})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx := context.Background()
	r := &checkResource{client: client.New(srv.URL, "ru_live_test")}
	var s resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &s)

	before := checkModel{
		ID: types.StringValue("chk"), AccountID: types.StringValue("acct"), Type: types.StringValue("http"),
		Name: types.StringValue("API"), URL: types.StringValue("https://a.example.com/"),
		IntervalSeconds: types.Int64Value(60), Regions: stringSetValue([]string{"iad", "fra"}),
		AssertionBodyOp: types.StringValue("contains"), AssertionBodyValue: types.StringValue("ok"),
		AssertionBodyCaseSensitive: types.BoolValue(true),
		AssertionStatusMin:         types.Int64Value(200), AssertionStatusMax: types.Int64Value(299),
	}

	for _, tc := range []struct {
		name   string
		change func(*checkModel)
	}{
		{"url", func(m *checkModel) { m.URL = types.StringValue("https://b.example.com/") }},
		{"name", func(m *checkModel) { m.Name = types.StringValue("API 2") }},
		{"interval_seconds", func(m *checkModel) { m.IntervalSeconds = types.Int64Value(120) }},
		{"regions", func(m *checkModel) { m.Regions = stringSetValue([]string{"iad"}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := before
			tc.change(&want)
			req := resource.UpdateRequest{Plan: tfsdk.Plan{Schema: s.Schema}, State: tfsdk.State{Schema: s.Schema}}
			if d := req.Plan.Set(ctx, &want); d.HasError() {
				t.Fatal(d)
			}
			if d := req.State.Set(ctx, &before); d.HasError() {
				t.Fatal(d)
			}
			resp := resource.UpdateResponse{State: req.State}
			r.Update(ctx, req, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			if !resp.State.Raw.Equal(req.Plan.Raw) {
				t.Errorf("state after apply differs from the plan\n got %s\nwant %s", resp.State.Raw, req.Plan.Raw)
			}
			before = want
		})
	}
}
