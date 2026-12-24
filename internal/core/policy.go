package core

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	Org            = "organization"
	OrgOwner       = "organization.owner"
	OrgRead        = "organization.read"
	OrgUpdate      = "organization.update"
	OrgDelete      = "organization.delete"
	MembersRead    = "organization.members.read"
	MembersManage  = "organization.members.manage"
	RolesRead      = "organization.roles.read"
	RolesManage    = "organization.roles.manage"
	BindingsManage = "organization.bindings.manage"
	Owner          = "owner"
)

type Permission struct {
	Code         string `json:"code"`
	ResourceType string `json:"resource_type"`
}

// ResourceTypes is the configured catalog of external permission namespaces.
type ResourceTypes map[string]bool

var typeName = regexp.MustCompile("^[a-z][a-z0-9_-]{0,63}$")

func ValidExternalType(kind string) bool {
	return kind != Org && typeName.MatchString(kind)
}

var (
	orgCodes = []string{
		OrgOwner,
		OrgRead,
		OrgUpdate,
		OrgDelete,
		MembersRead,
		MembersManage,
		RolesRead,
		RolesManage,
		BindingsManage,
	}
	actions = []string{"read", "update", "delete", "members.manage"}
)

func (types ResourceTypes) Catalog() []Permission {
	result := make([]Permission, 0, len(orgCodes)+len(types)*len(actions))
	for _, code := range orgCodes {
		result = append(result, Permission{code, Org})
	}
	for _, kind := range slices.Sorted(maps.Keys(types)) {
		for _, action := range actions {
			result = append(result, Permission{kind + "." + action, kind})
		}
	}
	return result
}

func (types ResourceTypes) Known(kind, code string) bool {
	if kind == Org {
		return slices.Contains(orgCodes, code)
	}
	prefix, action, ok := strings.Cut(code, ".")
	return ok && types[kind] && prefix == kind && slices.Contains(actions, action)
}

// A role has a single scope type, so editing its permissions cannot turn a
// binding on one type into a grant for an unrelated type.
func (types ResourceTypes) RoleType(codes []string) string {
	if len(codes) == 0 {
		return ""
	}
	kind, _, _ := strings.Cut(codes[0], ".")
	for _, code := range codes {
		if !types.Known(kind, code) {
			return ""
		}
	}
	return kind
}

func (types ResourceTypes) SystemRoles(org uuid.UUID) []Role {
	roles := []Role{
		{OrganizationID: org, Name: Owner, Permissions: slices.Clone(orgCodes), SystemRole: true},
		{OrganizationID: org, Name: "member", Permissions: []string{OrgRead}, SystemRole: true},
	}
	for _, kind := range slices.Sorted(maps.Keys(types)) {
		roles = append(
			roles,
			Role{
				OrganizationID: org,
				Name:           kind + ".reader",
				Permissions:    []string{kind + ".read"},
				SystemRole:     true,
			},
			Role{
				OrganizationID: org,
				Name:           kind + ".editor",
				Permissions:    []string{kind + ".read", kind + ".update"},
				SystemRole:     true,
			},
		)
	}
	return roles
}

func OrgResource(org uuid.UUID) Resource { return Resource{Type: Org, ID: org.String()} }

func (r Resource) Valid(org uuid.UUID) bool {
	if org == uuid.Nil {
		return false
	}
	if r.Type == Org {
		return r == OrgResource(org)
	}
	return ValidExternalType(r.Type) && r.ID != "" && strings.TrimSpace(r.ID) == r.ID &&
		utf8.RuneCountInString(r.ID) <= 128 && !strings.ContainsRune(r.ID, 0)
}

type Grants []Grant

func (g Grants) Allows(org uuid.UUID, r Resource, code string) bool {
	if !r.Valid(org) {
		return false
	}
	for _, b := range g {
		if b.OrganizationID == org && b.ResourceType == r.Type && b.ResourceID == r.ID &&
			slices.Contains(b.Permissions, code) {
			return true
		}
	}
	return false
}

// Organization owners can administer external grants. Ownership never implies
// an affirmative permission decision on an external resource.
func (g Grants) CanGrant(org uuid.UUID, r Resource, codes []string) bool {
	if len(codes) == 0 || !r.Valid(org) {
		return false
	}
	if g.Allows(org, OrgResource(org), OrgOwner) {
		return true
	}
	for _, code := range codes {
		if !g.Allows(org, r, code) {
			return false
		}
	}
	return true
}
