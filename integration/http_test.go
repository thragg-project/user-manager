//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/thragg-project/user-manager/internal/app"
	"github.com/thragg-project/user-manager/internal/core"
	"github.com/thragg-project/user-manager/internal/server"
	"github.com/thragg-project/user-manager/internal/services"
)

func TestHTTP(t *testing.T) {
	org := uuid.New()
	admin := uuid.New()
	var member uuid.UUID
	acl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Actor        uuid.UUID   `json:"actor_id"`
			Principal    uuid.UUID   `json:"principal_id"`
			Organization uuid.UUID   `json:"organization_id"`
			IDs          []uuid.UUID `json:"principal_ids"`
			Permission   string      `json:"permission"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			w.WriteHeader(400)
			return
		}
		switch r.URL.Path {
		case "/internal/v1/permissions/check":
			allowed := req.Principal == admin && req.Organization == org &&
				req.Permission == services.SearchUsers
			_ = json.NewEncoder(w).Encode(map[string]bool{"allowed": allowed})
		case "/internal/v1/organizations/" + org.String() + "/members/filter":
			if req.Actor != admin ||
				(req.Permission != services.SearchUsers && req.Permission != services.ReadMembers) {
				w.WriteHeader(403)
				return
			}
			ids := []uuid.UUID{}
			if slices.Contains(req.IDs, member) {
				ids = append(ids, member)
			}
			_ = json.NewEncoder(w).Encode(ids)
		default:
			w.WriteHeader(404)
		}
	}))
	defer acl.Close()
	cfg := app.Config{Database: app.PostgresConfig{URL: databaseURL(t)}, Access: app.AccessConfig{
		Sources: []string{
			"test",
		},
		AdminSource:  "test",
		AdminSubject: "admin",
		AdminID:      admin.String(),
		URL:          acl.URL,
	}}
	c, err := app.NewContainer(t.Context(), cfg)
	must(t, err)
	defer c.Close()
	logs := slog.New(slog.DiscardHandler)
	gateway, err := server.NewAPI(c.Service, server.GatewayAPI, logs)
	must(t, err)
	internal, err := server.NewAPI(c.Service, server.InternalAPI, logs)
	must(t, err)
	call := func(s http.Handler, method, path, subject, body string, want int, dst any) {
		t.Helper()
		req := httptest.NewRequestWithContext(
			t.Context(),
			method,
			path,
			bytes.NewBufferString(body),
		)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if subject != "" {
			req.Header.Set("X-Identity-Source", "test")
			req.Header.Set("X-External-Subject", subject)
			req.Header.Set("X-Principal-Kind", "human")
		}
		if subject == "spoof" {
			req.Header.Set("X-Principal-Id", admin.String())
		}
		if subject == "duplicate" {
			req.Header.Add("X-External-Subject", "admin")
		}
		res := httptest.NewRecorder()
		s.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: got %d expected %d: %s", method, path, res.Code, want, res.Body)
		}
		if dst != nil {
			must(t, json.Unmarshal(res.Body.Bytes(), dst))
		}
	}
	const resolve = "/internal/v1/principals/resolve"
	const me = "/api/v1/users/me"
	const prefs = me + "/preferences"
	const query = `{"email":"ada@example.org"}`
	const attrs = `{"name":"Ada","email":"ADA@example.org","email_verified":true}`
	const register = "/api/v1/principals"
	const newUser = `{"identity_source":"test","external_subject":"person","kind":"human"}`
	path := "/api/v1/organizations/" + org.String() + "/users/"
	call(gateway, "POST", resolve, "admin", attrs, 404, nil)
	call(internal, "GET", me, "admin", "", 404, nil)
	for _, who := range []string{"", "duplicate", "spoof"} {
		call(
			gateway,
			"GET",
			me,
			who,
			"",
			map[string]int{"": 401, "duplicate": 401, "spoof": 400}[who],
			nil,
		)
	}
	call(internal, "POST", resolve, "admin", "", 200, nil)
	call(gateway, "POST", register, "outsider", newUser, 403, nil)
	var p core.Principal
	call(gateway, "POST", register, "admin", newUser, 200, &p)
	member = p.ID
	call(internal, "POST", resolve, "person", attrs, 200, nil)
	call(internal, "POST", resolve, "unrelated", attrs, 200, nil)
	call(internal, "POST", resolve, "unverified", `{"email":"ada@example.org"}`, 200, nil)
	var own core.Me
	call(gateway, "GET", me, "person", "", 200, &own)
	if own.PrincipalID != member || own.Profile.VerifiedEmail != "ADA@example.org" {
		t.Fatal(own)
	}
	call(gateway, "PATCH", prefs, "person", `{"display_name":"edited"}`, 400, nil)
	call(gateway, "PATCH", prefs, "person", `{"theme":"dark","timezone":"Bad/Zone"}`, 400, nil)
	call(gateway, "PATCH", prefs, "person", `{"theme":"dark","timezone":"Europe/Moscow"}`, 200, nil)
	call(gateway, "POST", path+"search", "person", query, 403, nil)
	call(gateway, "POST", path+"search", "admin", `{"email":"ada"}`, 400, nil)
	call(
		gateway,
		"POST",
		path+"search",
		"admin",
		`{"email":"ada@example.org","principal_id":"another"}`,
		400,
		nil,
	)
	var results []map[string]any
	call(gateway, "POST", path+"search", "admin", query, 200, &results)
	if len(results) != 1 || results[0]["principal_id"] != member.String() || len(results[0]) != 2 {
		t.Fatal(results)
	}
	call(
		gateway,
		"POST",
		path+"batch",
		"admin",
		`{"principal_ids":["`+member.String()+`"]}`,
		200,
		&results,
	)
	if len(results) != 1 || results[0]["display_name"] != "Ada" {
		t.Fatal(results)
	}
	call(gateway, "PATCH", register+"/"+member.String(), "admin", `{"enabled":false}`, 200, nil)
	call(gateway, "GET", me, "person", "", 403, nil)
	call(gateway, "POST", path+"search", "admin", query, 200, &results)
	if len(results) != 0 {
		t.Fatal("disabled profile returned")
	}
	acl.Close()
	call(gateway, "POST", path+"search", "admin", query, 503, nil)
	call(gateway, "GET", me, "admin", "", 200, nil)
}
