//go:build integration

package integration

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/thragg-project/access-manager/internal/core"
	apperrors "github.com/thragg-project/access-manager/internal/errors"
	"github.com/thragg-project/access-manager/internal/services"
)

func TestAuthorization(t *testing.T) {
	s, db := setup(t)
	ctx := t.Context()
	a, u := adminID, uuid.New()
	first, err := s.CreateOrganization(ctx, a, "first")
	must(t, err)
	org := first.ID
	other, err := s.CreateOrganization(ctx, a, "other")
	must(t, err)
	adminActor := services.BindingActor{ID: a}
	external := services.BindingActor{ID: a, ResourceType: "asset"}
	actor := services.BindingActor{ID: u}
	delegate := services.BindingActor{ID: u, ResourceType: "asset"}
	roles, err := s.Roles(ctx, a, org)
	must(t, err)
	ids := map[string]uuid.UUID{}
	for _, r := range roles {
		ids[r.Name] = r.ID
	}
	c := core.Check{
		PrincipalID:    u,
		OrganizationID: org,
		Resource:       core.Resource{Type: "asset", ID: "1"},
		Permission:     "asset.read",
	}
	expect := func(q core.Check, want bool) {
		t.Helper()
		got, err := s.Check(ctx, q)
		must(t, err)
		if got != want {
			t.Fatalf("check %+v = %v", q, got)
		}
	}
	deny := func(err error) {
		t.Helper()
		if !errors.Is(err, apperrors.ErrDenied) {
			t.Fatalf("expected denial, got %v", err)
		}
	}
	expect(c, false)
	_, err = s.AddMember(ctx, a, org, u)
	must(t, err)
	_, err = s.AddMember(ctx, a, other.ID, u)
	must(t, err)
	expect(c, false)
	if _, err = s.Members(ctx, u, org, 10, 0); !errors.Is(err, apperrors.ErrDenied) {
		t.Fatal(err)
	}
	found, err := s.Members(ctx, a, org, 10, 0)
	must(t, err)
	if len(found) != 2 {
		t.Fatal(found)
	}
	filtered, err := s.FilterMembers(
		ctx,
		a,
		org,
		"organization.directory.query",
		[]uuid.UUID{u, uuid.New()},
	)
	must(t, err)
	if !slices.Equal(filtered, []uuid.UUID{u}) {
		t.Fatal(filtered)
	}
	if _, err = s.FilterMembers(
		ctx,
		u,
		org,
		"organization.directory.query",
		[]uuid.UUID{a},
	); !errors.Is(
		err,
		apperrors.ErrDenied,
	) {
		t.Fatal(err)
	}
	b := core.Binding{
		OrganizationID: org,
		PrincipalID:    u,
		RoleID:         ids["asset.reader"],
		ResourceType:   "asset",
		ResourceID:     "3",
	}
	_, err = s.CreateBinding(ctx, adminActor, b)
	deny(err)
	b.ResourceID = "1"
	_, err = s.CreateBinding(ctx, services.BindingActor{ID: a, ResourceType: "folder"}, b)
	deny(err)
	saved, err := s.CreateBinding(ctx, external, b)
	must(t, err)
	expect(c, true)
	edit := c
	edit.Permission = "asset.update"
	expect(edit, false)
	_, err = s.UpdateBinding(ctx, external, org, saved.ID, ids["asset.editor"])
	must(t, err)
	expect(edit, true)
	for _, id := range []string{"2", "3", "4", "01"} {
		q := c
		q.Resource.ID = id
		expect(q, false)
	}
	q := c
	q.OrganizationID = other.ID
	expect(q, false)
	q = c
	q.Permission = "asset.unknown"
	expect(q, false)
	q = c
	q.PrincipalID = uuid.New()
	expect(q, false)
	orgCheck := core.Check{
		PrincipalID:    a,
		OrganizationID: org,
		Resource:       core.OrgResource(org),
		Permission:     core.OrgOwner,
	}
	ownerCheck := c
	ownerCheck.PrincipalID = a
	batch, err := s.Batch(ctx, []core.Check{orgCheck, ownerCheck, c})
	must(t, err)
	if !slices.Equal(batch, []bool{true, false, true}) {
		t.Fatal(batch)
	}
	_, err = s.SetMember(ctx, a, org, u, false)
	must(t, err)
	expect(c, false)
	_, err = s.SetMember(ctx, a, org, u, true)
	must(t, err)
	expect(c, true)
	must(t, s.DeleteBinding(ctx, external, org, saved.ID))
	expect(c, false)
	_, err = s.CreateBinding(ctx, external, b)
	must(t, err)
	b.ResourceID = "doc/alpha"
	_, err = s.CreateBinding(ctx, external, b)
	must(t, err)
	b.RoleID = ids["asset.editor"]
	_, err = s.CreateBinding(ctx, external, b)
	must(t, err)
	b.ResourceType = core.Org
	b.ResourceID = org.String()
	_, err = s.CreateBinding(ctx, adminActor, b)
	deny(err)
	b.RoleID = ids["member"]
	_, err = s.CreateBinding(ctx, adminActor, b)
	must(t, err)
	access, err := s.Accessible(ctx, u, org, "asset", "asset.read")
	must(t, err)
	if !slices.Equal(access, []string{"1", "doc/alpha"}) {
		t.Fatal(access)
	}
	allowed, err := s.Batch(ctx, []core.Check{c, edit, q})
	must(t, err)
	if !slices.Equal(allowed, []bool{true, false, false}) {
		t.Fatal(allowed)
	}
	b.OrganizationID = other.ID
	b.ResourceID = other.ID.String()
	if _, err = s.CreateBinding(ctx, adminActor, b); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatal("cross-tenant role", err)
	}
	must(t, s.RemoveMember(ctx, a, org, u))
	expect(c, false)
	_, err = s.AddMember(ctx, a, org, u)
	must(t, err)
	expect(c, false)
	var count int
	must(
		t,
		db.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE actor_id=$1 AND organization_id=$2 AND principal_id=$3 AND entity='bindings' AND operation='DELETE' AND before_state->>'resource_type'='organization'`, a, org, u).
			Scan(&count),
	)
	if count != 1 {
		t.Fatal("missing cascade audit")
	}
	if err = s.RemoveMember(ctx, a, org, a); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatal("last owner", err)
	}
	role := core.Role{
		OrganizationID: org,
		Name:           "delegator",
		Permissions:    []string{core.RolesManage, core.BindingsManage},
	}
	role, err = s.SaveRole(ctx, a, role, true)
	must(t, err)
	b.OrganizationID = org
	b.ResourceID = org.String()
	b.RoleID = role.ID
	_, err = s.CreateBinding(ctx, adminActor, b)
	must(t, err)
	b.RoleID = ids["owner"]
	_, err = s.CreateBinding(ctx, actor, b)
	deny(err)
	role.Permissions = append(role.Permissions, core.OrgDelete)
	_, err = s.SaveRole(ctx, u, role, false)
	deny(err)
	_, err = s.SaveRole(ctx, u, role, true)
	deny(err)
	b.RoleID = ids["asset.editor"]
	b.ResourceType = "asset"
	b.ResourceID = "1"
	_, err = s.CreateBinding(ctx, delegate, b)
	deny(err)
	manager, err := s.SaveRole(
		ctx,
		a,
		core.Role{
			OrganizationID: org,
			Name:           "asset-manager",
			Permissions:    []string{"asset.read", "asset.members.manage"},
		},
		true,
	)
	must(t, err)
	b.RoleID = manager.ID
	_, err = s.CreateBinding(ctx, external, b)
	must(t, err)
	b.RoleID = ids["asset.editor"]
	_, err = s.CreateBinding(ctx, delegate, b)
	deny(err)
	b.RoleID = ids["asset.reader"]
	_, err = s.CreateBinding(ctx, delegate, b)
	must(t, err)
	b.ResourceID = "other"
	_, err = s.CreateBinding(ctx, delegate, b)
	deny(err)
	deny(s.DeleteRole(ctx, a, org, ids["owner"]))
	must(t, s.DeleteRole(ctx, a, org, role.ID))
	expect(c, true)
	must(t, s.DeleteOrganization(ctx, a, org))
	expect(c, false)
}

func TestRoleChangesCannotBypassBindingAuthority(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	admin, user := adminID, uuid.New()
	org, err := s.CreateOrganization(ctx, admin, "example")
	must(t, err)
	_, err = s.AddMember(ctx, admin, org.ID, user)
	must(t, err)
	definition := core.Role{
		OrganizationID: org.ID,
		Name:           "designer",
		Permissions:    []string{core.RolesManage, core.OrgRead},
	}
	role, err := s.SaveRole(ctx, admin, definition, true)
	must(t, err)
	_, err = s.CreateBinding(
		ctx,
		services.BindingActor{ID: admin},
		core.Binding{
			OrganizationID: org.ID,
			RoleID:         role.ID,
			PrincipalID:    user,
			ResourceType:   core.Org,
			ResourceID:     org.ID.String(),
		},
	)
	must(t, err)
	role.Permissions = []string{core.OrgRead}
	if _, err = s.SaveRole(ctx, user, role, false); !errors.Is(err, apperrors.ErrDenied) {
		t.Fatal("designer changed an assigned role", err)
	}
	_, err = s.SaveRole(ctx, admin, role, false)
	must(t, err)
	result, err := s.Check(
		ctx,
		core.Check{
			OrganizationID: org.ID,
			PrincipalID:    user,
			Resource:       core.OrgResource(org.ID),
			Permission:     core.RolesManage,
		},
	)
	must(t, err)
	if result {
		t.Fatal("obsolete role permissions still active")
	}
}

func TestDirectoryFilterTracksMembership(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	org, err := s.CreateOrganization(ctx, adminID, "Directory")
	must(t, err)
	who := uuid.New()
	_, err = s.AddMember(ctx, adminID, org.ID, who)
	must(t, err)
	check := func(want int) {
		t.Helper()
		got, err := s.FilterMembers(
			ctx,
			adminID,
			org.ID,
			"organization.directory.query",
			[]uuid.UUID{who, who, uuid.New()},
		)
		must(t, err)
		if len(got) != want {
			t.Fatalf("filtered %v; expected %d", got, want)
		}
	}
	check(1)
	_, err = s.SetMember(ctx, adminID, org.ID, who, false)
	must(t, err)
	check(0)
	must(t, s.RemoveMember(ctx, adminID, org.ID, who))
	check(0)
}
