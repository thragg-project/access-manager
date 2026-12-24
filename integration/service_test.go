package integration

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/thragg-project/access-manager/internal/core"
	apperrors "github.com/thragg-project/access-manager/internal/errors"
	"github.com/thragg-project/access-manager/internal/services"
)

func TestProvisioning(t *testing.T) {
	s, db := setup(t)
	ctx := t.Context()
	user := core.Identity{IdentitySource: "test", ExternalSubject: "first", Kind: "human"}
	const N = 32
	var wg sync.WaitGroup
	var subjects [N]core.Principal
	for i := range N {
		wg.Go(func() {
			p, err := s.Resolve(ctx, user)
			if err != nil {
				t.Error(err)
			}
			subjects[i] = p
		})
	}
	wg.Wait()
	p := subjects[0]
	for _, v := range subjects {
		if v.ID != p.ID || !v.Enabled {
			t.Fatalf("inconsistent concurrent JIT: %+v", v)
		}
	}
	var n, events int
	must(t, db.QueryRow(ctx, `SELECT (SELECT count(*) FROM principals), count(*) FROM outbox
 WHERE aggregate_type='principal' AND event_type='created' AND aggregate_id=$1
 AND (payload #>> '{}')::jsonb->>'principal_id'=$1 AND published_at IS NULL`, p.ID.String()).Scan(&n, &events))
	if n != 1 || events != 1 {
		t.Fatalf("principals=%d events=%d", n, events)
	}
	if _, err := s.CreateOrganization(ctx, p.ID, "no"); !errors.Is(err, apperrors.ErrDenied) {
		t.Fatal(err)
	}
	admin, err := s.Resolve(ctx, adminIdentity)
	must(t, err)
	machine := core.Identity{IdentitySource: "test", ExternalSubject: "robot", Kind: "machine"}
	if _, err = s.Register(ctx, p.ID, machine); !errors.Is(err, apperrors.ErrDenied) {
		t.Fatal(err)
	}
	bot, err := s.Register(ctx, admin.ID, machine)
	must(t, err)
	got, err := s.Resolve(ctx, machine)
	must(t, err)
	if bot.ID != got.ID {
		t.Fatal("JIT did not reuse pre-registered principal")
	}
	must(t, db.QueryRow(ctx, "SELECT count(*) FROM outbox").Scan(&events))
	if events != 2 {
		t.Fatalf("got %d events, expected only two humans", events)
	}
	machine.Kind = "human"
	if _, err = s.Resolve(ctx, machine); !errors.Is(err, apperrors.ErrDenied) {
		t.Fatal("kind change accepted")
	}
	_, err = s.SetPrincipal(ctx, admin.ID, p.ID, false)
	must(t, err)
	if _, err = s.Resolve(ctx, user); !errors.Is(err, apperrors.ErrDenied) {
		t.Fatal("JIT re-enabled principal")
	}
	user.IdentitySource = "second"
	other, err := s.Resolve(ctx, user)
	must(t, err)
	if other.ID == p.ID {
		t.Fatal("identity sources mixed")
	}
	_, err = db.Exec(ctx, "DROP TABLE outbox")
	must(t, err)
	user.ExternalSubject = "rollback"
	if _, err = s.Resolve(ctx, user); err == nil {
		t.Fatal("outbox failure ignored")
	}
	must(
		t,
		db.QueryRow(ctx, "SELECT count(*) FROM principals WHERE external_subject='rollback'").
			Scan(&n),
	)
	if n != 0 {
		t.Fatal("principal committed without event")
	}
}

func TestAuthorization(t *testing.T) {
	s, db := setup(t)
	ctx := t.Context()
	admin, err := s.Resolve(ctx, adminIdentity)
	must(t, err)
	bot, err := s.Resolve(
		ctx,
		core.Identity{IdentitySource: "test", ExternalSubject: "robot", Kind: "machine"},
	)
	must(t, err)
	a, u := admin.ID, bot.ID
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
	if _, err = s.Members(ctx, u, org, "", 10, 0); !errors.Is(err, apperrors.ErrDenied) {
		t.Fatal(err)
	}
	found, err := s.Members(ctx, a, org, "rob", 1, 0)
	must(t, err)
	if len(found) != 1 || found[0].ID != u {
		t.Fatal(found)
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
	_, err = s.SetPrincipal(ctx, a, u, false)
	must(t, err)
	expect(c, false)
	_, err = s.SetPrincipal(ctx, a, u, true)
	must(t, err)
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
	admin, err := s.Resolve(ctx, adminIdentity)
	must(t, err)
	user, err := s.Resolve(
		ctx,
		core.Identity{IdentitySource: "test", ExternalSubject: "limited", Kind: "human"},
	)
	must(t, err)
	org, err := s.CreateOrganization(ctx, admin.ID, "example")
	must(t, err)
	_, err = s.AddMember(ctx, admin.ID, org.ID, user.ID)
	must(t, err)
	definition := core.Role{
		OrganizationID: org.ID,
		Name:           "designer",
		Permissions:    []string{core.RolesManage, core.OrgRead},
	}
	role, err := s.SaveRole(ctx, admin.ID, definition, true)
	must(t, err)
	_, err = s.CreateBinding(
		ctx,
		services.BindingActor{ID: admin.ID},
		core.Binding{
			OrganizationID: org.ID,
			RoleID:         role.ID,
			PrincipalID:    user.ID,
			ResourceType:   core.Org,
			ResourceID:     org.ID.String(),
		},
	)
	must(t, err)
	role.Permissions = []string{core.OrgRead}
	if _, err = s.SaveRole(ctx, user.ID, role, false); !errors.Is(err, apperrors.ErrDenied) {
		t.Fatal("designer changed an assigned role", err)
	}
	_, err = s.SaveRole(ctx, admin.ID, role, false)
	must(t, err)
	result, err := s.Check(
		ctx,
		core.Check{
			OrganizationID: org.ID,
			PrincipalID:    user.ID,
			Resource:       core.OrgResource(org.ID),
			Permission:     core.RolesManage,
		},
	)
	must(t, err)
	if result {
		t.Fatal("obsolete role permissions still active")
	}
}
