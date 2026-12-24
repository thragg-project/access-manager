package core

import (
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
	types := ResourceTypes{"folder": true, "asset": true}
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
