package core

import (
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestExactScope(t *testing.T) {
	org := uuid.New()
	g := Grants{
		{
			OrganizationID: org,
			ResourceType:   Org,
			ResourceID:     org.String(),
			Permissions:    []string{OrgOwner},
		},
		{
			OrganizationID: org,
			ResourceType:   "asset",
			ResourceID:     "01",
			Permissions:    []string{"asset.read"},
		},
	}
	for _, tc := range []struct {
		resource Resource
		code     string
		want     bool
	}{
		{OrgResource(org), OrgOwner, true},
		{Resource{"asset", "01"}, "asset.read", true},
		{Resource{"asset", "1"}, "asset.read", false},
		{Resource{"asset", "01"}, OrgOwner, false},
		{Resource{"folder", "01"}, "asset.read", false},
		{OrgResource(uuid.New()), OrgOwner, false},
		{Resource{"asset", "02"}, "asset.read", false},
	} {
		if g.Allows(org, tc.resource, tc.code) != tc.want {
			t.Errorf("wrong result for %+v", tc)
		}
	}
}

func TestCatalog(t *testing.T) {
	types := NewCatalog()
	if err := types.Load(
		[]byte(`["asset.read","asset.update","folder.read","folder.update"]`),
	); err != nil {
		t.Fatal(err)
	}
	if types.RoleType([]string{"folder.read", "asset.read"}) != "" ||
		types.RoleType([]string{"asset.read", OrgOwner}) != "" ||
		types.Known(
			"folder",
			"asset.read",
		) || types.Known("asset", "asset.unknown") || types.Known("undefined", "undefined.read") {
		t.Fatal("unrecognized or mixed scope accepted")
	}
	if types.RoleType([]string{"folder.read", "folder.update"}) != "folder" {
		t.Fatal("valid role rejected")
	}
}

func TestServiceDeclarations(t *testing.T) {
	catalog := NewCatalog()
	if catalog.Known(Org, "organization.users.search") {
		t.Fatal("foreign declaration present by default")
	}
	if err := catalog.Load(
		[]byte(`["organization.users.search","project.read","project.archive"]`),
	); err != nil {
		t.Fatal(err)
	}
	if !catalog.Known(Org, "organization.users.search") ||
		catalog.Known("project", "project.update") {
		t.Fatal("catalog does not reflect the verbatim declarations")
	}
	roles := catalog.SystemRoles(uuid.New())
	if err := catalog.Load([]byte(`["project.start","project.start"]`)); err == nil ||
		catalog.Known("project", "project.start") {
		t.Fatal("invalid declaration partially applied")
	}
	if !slices.Contains(roles[0].Permissions, "organization.users.search") {
		t.Fatal("owner lacks declared permission")
	}
	for _, input := range []string{`[]`, `["organization.owner"]`, `["project.*"]`, `["project.read"]`, `["unknown"]`} {
		if catalog.Load([]byte(input)) == nil {
			t.Fatalf("accepted %s", input)
		}
	}
}
