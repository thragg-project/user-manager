package server

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/thragg-project/user-manager/internal/server/gen"
	"github.com/thragg-project/user-manager/internal/server/gen/internalapi"
	"github.com/thragg-project/user-manager/internal/services"
)

func TestContracts(t *testing.T) {
	public, err := gen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	if err = public.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	internal, err := internalapi.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	if err = internal.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if public.Servers[0].URL != "/api/v1" || internal.Servers[0].URL != "/internal/v1" {
		t.Fatal("wrong API prefix")
	}
	data, err := os.ReadFile("../../api/permissions.json")
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	if err = json.Unmarshal(data, &codes); err != nil {
		t.Fatal(err)
	}
	for op, perm := range map[string]string{"search": services.SearchUsers, "batch": services.ReadMembers} {
		path := public.Paths.Value("/organizations/{organizationId}/users/" + op)
		if !slices.Contains(codes, perm) || path == nil ||
			path.Post.Extensions["x-permission"] != perm {
			t.Fatalf("missing declaration for %s", op)
		}
	}
}
