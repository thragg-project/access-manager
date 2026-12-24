package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/thragg-project/access-manager/internal/app"
	"github.com/thragg-project/access-manager/internal/core"
	"github.com/thragg-project/access-manager/internal/server"
)

func TestHTTP(t *testing.T) {
	cfg := app.AccessConfig{
		Sources:       []string{"test"},
		AdminSource:   "test",
		AdminSubject:  "admin",
		ResourceTypes: []string{"asset", "folder"},
	}
	c, err := app.NewContainer(
		t.Context(),
		app.Config{Database: app.PostgresConfig{URL: databaseURL(t)}, Access: cfg},
	)
	must(t, err)
	defer c.Close()
	start := func(surface server.Surface) *httptest.Server {
		api, err := server.NewAPI(c.Service, surface, slog.New(slog.DiscardHandler))
		must(t, err)
		host := httptest.NewServer(api)
		t.Cleanup(host.Close)
		return host
	}
	gateway, service := start(server.GatewayAPI), start(server.InternalAPI)
	call := func(peer *httptest.Server, method, path, subject, body string, want int, dst any) {
		t.Helper()
		req, err := http.NewRequestWithContext(
			t.Context(),
			method,
			peer.URL+path,
			bytes.NewBufferString(body),
		)
		must(t, err)
		req.Header.Set("Content-Type", "application/json")
		if subject != "" && peer == service {
			req.Header.Set("X-Actor-Id", subject)
		} else if subject != "" {
			req.Header.Set("X-Identity-Source", "test")
			req.Header.Set("X-External-Subject", subject)
			req.Header.Set("X-Principal-Kind", "human")
		}
		if subject == "spoof" {
			req.Header.Add("X-External-Subject", "admin")
		}
		res, err := peer.Client().Do(req)
		must(t, err)
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		must(t, err)
		if res.StatusCode != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, res.StatusCode, want, raw)
		}
		if dst != nil {
			must(t, json.Unmarshal(raw, dst))
		}
	}
	const me = "/api/v1/me"
	const resolve = "/internal/v1/principals/resolve"
	const check = "/internal/v1/permissions/check"
	const orgs = "/api/v1/organizations"

	call(service, "GET", me, "admin", "", 404, nil)
	call(service, "POST", resolve, "admin", "", 404, nil)
	call(gateway, "GET", me, "", "", 401, nil)
	call(gateway, "GET", me, "spoof", "", 401, nil)
	call(gateway, "POST", check, "admin", "{}", 404, nil)
	call(gateway, "POST", orgs, "first", `{"name":"first"}`, 403, nil)
	var p core.Principal
	call(gateway, "POST", resolve, "admin", "", 200, &p)
	if p.ID == uuid.Nil {
		t.Fatal("missing principal")
	}
	call(gateway, "POST", orgs, "admin", `{"name":"test","principal_id":"spoof"}`, 400, nil)
	var o core.Organization
	call(gateway, "POST", orgs, "admin", `{"name":"test"}`, 200, &o)
	item := orgs + "/" + o.ID.String()
	var grants []core.Grant
	call(
		service,
		"GET",
		"/internal/v1/organizations/"+o.ID.String()+"/members/"+p.ID.String()+"/grants",
		"",
		"",
		200,
		&grants,
	)
	if len(grants) != 1 {
		t.Fatalf("owner assignments: %v", grants)
	}
	call(gateway, "GET", item+"/members?limit=1", "first", "", 403, nil)
	call(gateway, "GET", item+"/members?limit=0", "admin", "", 400, nil)
	call(gateway, "GET", item+"/members?limit=1", "admin", "", 200, nil)
	var roles []core.Role
	call(gateway, "GET", item+"/roles", "admin", "", 200, &roles)
	ids := map[string]uuid.UUID{}
	for _, r := range roles {
		ids[r.Name] = r.ID
	}
	request := fmt.Sprintf(
		`{"organization_id":"%s","principal_id":"%s","resource_type":"organization","resource_id":"%s","permission":"organization.read"}`,
		o.ID,
		p.ID,
		o.ID,
	)
	var result struct{ Allowed bool }
	call(service, "POST", check, "", request, 200, &result)
	if !result.Allowed {
		t.Fatal("owner denied")
	}
	owner := fmt.Sprintf(
		`{"organization_id":"%s","principal_id":"%s","resource_type":"organization","resource_id":"%s","permission":"organization.owner"}`,
		o.ID,
		p.ID,
		o.ID,
	)
	asset := fmt.Sprintf(
		`{"organization_id":"%s","principal_id":"%s","resource_type":"asset","resource_id":"doc-1","permission":"asset.read"}`,
		o.ID,
		p.ID,
	)
	batch := `{"checks":[` + owner + "," + asset + `]}`
	var decisions struct{ Allowed []bool }
	call(service, "POST", "/internal/v1/permissions/batch", "", batch, 200, &decisions)
	if len(decisions.Allowed) != 2 || !decisions.Allowed[0] || decisions.Allowed[1] {
		t.Fatal(decisions)
	}
	bindings := "/internal/v1/organizations/" + o.ID.String() + "/resources/asset/bindings"
	body := fmt.Sprintf(
		`{"principal_id":"%s","role_id":"%s","resource_type":"asset","resource_id":"doc-1"}`,
		p.ID,
		ids["asset.reader"],
	)
	call(gateway, "POST", item+"/bindings", "admin", body, 403, nil)
	call(gateway, "POST", bindings, "admin", body, 404, nil)
	call(service, "POST", bindings, "", body, 400, nil)
	call(
		service,
		"POST",
		"/internal/v1/organizations/"+o.ID.String()+"/resources/folder/bindings",
		p.ID.String(),
		body,
		403,
		nil,
	)
	var saved core.Binding
	call(service, "POST", bindings, p.ID.String(), body, 200, &saved)
	call(service, "POST", "/internal/v1/permissions/batch", "", batch, 200, &decisions)
	if len(decisions.Allowed) != 2 || !decisions.Allowed[0] || !decisions.Allowed[1] {
		t.Fatal(decisions)
	}
	grant := bindings + "/" + saved.ID.String()
	call(
		service,
		"PUT",
		grant,
		p.ID.String(),
		fmt.Sprintf(`{"role_id":"%s"}`, ids["asset.editor"]),
		200,
		nil,
	)
	call(service, "DELETE", grant, p.ID.String(), "", 204, nil)
	call(service, "POST", check, "", asset, 200, &result)
	if result.Allowed {
		t.Fatal("revoked binding allowed")
	}
	call(gateway, "DELETE", item, "admin", "", 204, nil)
	call(service, "POST", check, "", request, 200, &result)
	if result.Allowed {
		t.Fatal("permission survived deletion")
	}
}
