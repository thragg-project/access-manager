package core

import "github.com/google/uuid"

type Binding struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	PrincipalID    uuid.UUID `json:"principal_id"`
	RoleID         uuid.UUID `json:"role_id"`
	ResourceType   string    `json:"resource_type"`
	ResourceID     string    `json:"resource_id"`
}

type Membership struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	PrincipalID    uuid.UUID `json:"principal_id"`
	Enabled        bool      `json:"enabled"`
}

type Organization struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type Role struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	Name           string    `json:"name"`
	Permissions    []string  `json:"permissions"`
	SystemRole     bool      `json:"system_role"`
}

type Grant struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	PrincipalID    uuid.UUID `json:"principal_id"`
	RoleID         uuid.UUID `json:"role_id"`
	ResourceType   string    `json:"resource_type"`
	ResourceID     string    `json:"resource_id"`
	Permissions    []string  `json:"permissions"`
}

type Resource struct {
	Type string
	ID   string
}

type Check struct {
	PrincipalID    uuid.UUID
	OrganizationID uuid.UUID
	Resource       Resource
	Permission     string
}
