package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/thragg-project/access-manager/internal/core"
	apperrors "github.com/thragg-project/access-manager/internal/errors"
	"github.com/thragg-project/access-manager/internal/server/gen"
	"github.com/thragg-project/access-manager/internal/server/gen/internalapi"
	"github.com/thragg-project/access-manager/internal/services"
)

type Handler struct{ Service *services.Service }

const PrincipalKey = "authenticated-principal"

func principal(c echo.Context) core.Principal {
	p, _ := c.Get(PrincipalKey).(core.Principal)
	return p
}

func decode(c echo.Context, dst any) error {
	dec := json.NewDecoder(c.Request().Body)
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || !errors.Is(dec.Decode(new(any)), io.EOF) {
		return apperrors.ErrInvalidArgument
	}
	return nil
}

func reply(c echo.Context, value any, err error) error {
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, value)
}

func deleted(c echo.Context, err error) error {
	if err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (h Handler) GetMe(
	c echo.Context,
) error {
	return c.JSON(http.StatusOK, principal(c))
}
func (h Handler) ResolvePrincipal(c echo.Context) error { return h.GetMe(c) }

func (h Handler) ListPermissions(
	c echo.Context,
) error {
	return c.JSON(http.StatusOK, h.Service.Catalog())
}

func (h Handler) ListMembers(c echo.Context, org uuid.UUID, p gen.ListMembersParams) error {
	var q string
	limit, offset := int32(50), int32(0)
	if p.Q != nil {
		q = *p.Q
	}
	if p.Limit != nil {
		limit = *p.Limit
	}
	if p.Offset != nil {
		offset = *p.Offset
	}
	result, err := h.Service.Members(c.Request().Context(), principal(c).ID, org, q, limit, offset)
	return reply(c, result, err)
}

func check(v internalapi.Check) core.Check {
	return core.Check{
		PrincipalID:    v.PrincipalId,
		OrganizationID: v.OrganizationId,
		Permission:     v.Permission,
		Resource:       core.Resource{Type: v.ResourceType, ID: v.ResourceId},
	}
}

func (h Handler) CheckPermission(c echo.Context) error {
	var v internalapi.Check
	if err := decode(c, &v); err != nil {
		return err
	}
	ok, err := h.Service.Check(c.Request().Context(), check(v))
	return reply(c, internalapi.Decision{Allowed: ok}, err)
}

func (h Handler) BatchCheckPermissions(c echo.Context) error {
	var v internalapi.Batch
	if err := decode(c, &v); err != nil {
		return err
	}
	checks := make([]core.Check, len(v.Checks))
	for i, item := range v.Checks {
		checks[i] = check(item)
	}
	allowed, err := h.Service.Batch(c.Request().Context(), checks)
	return reply(c, internalapi.Decisions{Allowed: allowed}, err)
}

func (h Handler) ListAccessibleResources(c echo.Context) error {
	var v internalapi.Lookup
	if err := decode(c, &v); err != nil {
		return err
	}
	ids, err := h.Service.Accessible(
		c.Request().Context(),
		v.PrincipalId,
		v.OrganizationId,
		v.ResourceType,
		v.Permission,
	)
	return reply(c, internalapi.Resources{ResourceIds: ids}, err)
}

func (h Handler) RegisterPrincipal(c echo.Context) error {
	var v gen.Identity
	if err := decode(c, &v); err != nil {
		return err
	}
	result, err := h.Service.Register(
		c.Request().Context(),
		principal(c).ID,
		core.Identity{
			IdentitySource:  v.IdentitySource,
			ExternalSubject: v.ExternalSubject,
			Kind:            string(v.Kind),
		},
	)
	return reply(c, result, err)
}

func (h Handler) SetPrincipal(c echo.Context, id uuid.UUID) error {
	var v gen.StatusChange
	if err := decode(c, &v); err != nil {
		return err
	}
	result, err := h.Service.SetPrincipal(c.Request().Context(), principal(c).ID, id, v.Enabled)
	return reply(c, result, err)
}

func (h Handler) ListOrganizations(c echo.Context) error {
	result, err := h.Service.Organizations(c.Request().Context(), principal(c).ID)
	return reply(c, result, err)
}

func (h Handler) GetOrganization(c echo.Context, org uuid.UUID) error {
	result, err := h.Service.Organization(c.Request().Context(), principal(c).ID, org)
	return reply(c, result, err)
}

func (h Handler) CreateOrganization(c echo.Context) error {
	var v gen.Name
	if err := decode(c, &v); err != nil {
		return err
	}
	result, err := h.Service.CreateOrganization(c.Request().Context(), principal(c).ID, v.Name)
	return reply(c, result, err)
}

func (h Handler) UpdateOrganization(c echo.Context, org uuid.UUID) error {
	var v gen.Name
	if err := decode(c, &v); err != nil {
		return err
	}
	result, err := h.Service.UpdateOrganization(c.Request().Context(), principal(c).ID, org, v.Name)
	return reply(c, result, err)
}

func (h Handler) DeleteOrganization(c echo.Context, org uuid.UUID) error {
	return deleted(c, h.Service.DeleteOrganization(c.Request().Context(), principal(c).ID, org))
}

func (h Handler) AddMember(c echo.Context, org uuid.UUID) error {
	var v gen.MemberInput
	if err := decode(c, &v); err != nil {
		return err
	}
	result, err := h.Service.AddMember(c.Request().Context(), principal(c).ID, org, v.PrincipalId)
	return reply(c, result, err)
}

func (h Handler) SetMember(c echo.Context, org, id uuid.UUID) error {
	var v gen.StatusChange
	if err := decode(c, &v); err != nil {
		return err
	}
	result, err := h.Service.SetMember(c.Request().Context(), principal(c).ID, org, id, v.Enabled)
	return reply(c, result, err)
}

func (h Handler) RemoveMember(c echo.Context, org, id uuid.UUID) error {
	return deleted(c, h.Service.RemoveMember(c.Request().Context(), principal(c).ID, org, id))
}

func (h Handler) GetMember(c echo.Context, org, id uuid.UUID) error {
	result, err := h.Service.Member(c.Request().Context(), principal(c).ID, org, id)
	return reply(c, result, err)
}

func (h Handler) ListGrants(c echo.Context, org, id uuid.UUID) error {
	result, err := h.Service.Assignments(c.Request().Context(), principal(c).ID, org, id)
	return reply(c, result, err)
}

func (h Handler) ListRoles(c echo.Context, org uuid.UUID) error {
	result, err := h.Service.Roles(c.Request().Context(), principal(c).ID, org)
	return reply(c, result, err)
}

func (h Handler) GetRole(c echo.Context, org, id uuid.UUID) error {
	result, err := h.Service.Role(c.Request().Context(), principal(c).ID, org, id)
	return reply(c, result, err)
}

func (h Handler) CreateRole(c echo.Context, org uuid.UUID) error {
	var v gen.RoleInput
	if err := decode(c, &v); err != nil {
		return err
	}
	result, err := h.Service.SaveRole(
		c.Request().Context(),
		principal(c).ID,
		core.Role{OrganizationID: org, Name: v.Name, Permissions: v.Permissions},
		true,
	)
	return reply(c, result, err)
}

func (h Handler) UpdateRole(c echo.Context, org, id uuid.UUID) error {
	var v gen.RoleInput
	if err := decode(c, &v); err != nil {
		return err
	}
	result, err := h.Service.SaveRole(
		c.Request().Context(),
		principal(c).ID,
		core.Role{OrganizationID: org, ID: id, Name: v.Name, Permissions: v.Permissions},
		false,
	)
	return reply(c, result, err)
}

func (h Handler) DeleteRole(c echo.Context, org, id uuid.UUID) error {
	return deleted(c, h.Service.DeleteRole(c.Request().Context(), principal(c).ID, org, id))
}

func (h Handler) ListBindings(c echo.Context, org uuid.UUID) error {
	result, err := h.Service.Bindings(c.Request().Context(), principal(c).ID, org)
	return reply(c, result, err)
}

func (h Handler) GetBinding(c echo.Context, org, id uuid.UUID) error {
	result, err := h.Service.Binding(c.Request().Context(), principal(c).ID, org, id)
	return reply(c, result, err)
}

func (h Handler) CreateBinding(c echo.Context, org uuid.UUID) error {
	return h.createBinding(c, org, services.BindingActor{ID: principal(c).ID})
}

func (h Handler) CreateResourceBinding(
	c echo.Context,
	org uuid.UUID,
	resourceType string,
	params internalapi.CreateResourceBindingParams,
) error {
	return h.createBinding(
		c,
		org,
		services.BindingActor{
			ID:           params.XActorId,
			ResourceType: resourceType,
		},
	)
}

func (h Handler) createBinding(c echo.Context, org uuid.UUID, actor services.BindingActor) error {
	var v gen.BindingInput
	if err := decode(c, &v); err != nil {
		return err
	}
	result, err := h.Service.CreateBinding(
		c.Request().Context(),
		actor,
		core.Binding{
			OrganizationID: org,
			PrincipalID:    v.PrincipalId,
			RoleID:         v.RoleId,
			ResourceType:   v.ResourceType,
			ResourceID:     v.ResourceId,
		},
	)
	return reply(c, result, err)
}

func (h Handler) UpdateBinding(c echo.Context, org, id uuid.UUID) error {
	return h.updateBinding(c, org, id, services.BindingActor{ID: principal(c).ID})
}

func (h Handler) UpdateResourceBinding(
	c echo.Context,
	org uuid.UUID,
	resourceType string,
	id uuid.UUID,
	params internalapi.UpdateResourceBindingParams,
) error {
	return h.updateBinding(
		c,
		org,
		id,
		services.BindingActor{
			ID:           params.XActorId,
			ResourceType: resourceType,
		},
	)
}

func (h Handler) updateBinding(
	c echo.Context,
	org, id uuid.UUID,
	actor services.BindingActor,
) error {
	var v gen.RoleChange
	if err := decode(c, &v); err != nil {
		return err
	}
	result, err := h.Service.UpdateBinding(
		c.Request().Context(),
		actor,
		org,
		id,
		v.RoleId,
	)
	return reply(c, result, err)
}

func (h Handler) DeleteBinding(c echo.Context, org, id uuid.UUID) error {
	return h.deleteBinding(c, org, id, services.BindingActor{ID: principal(c).ID})
}

func (h Handler) DeleteResourceBinding(
	c echo.Context,
	org uuid.UUID,
	resourceType string,
	id uuid.UUID,
	params internalapi.DeleteResourceBindingParams,
) error {
	return h.deleteBinding(
		c,
		org,
		id,
		services.BindingActor{
			ID:           params.XActorId,
			ResourceType: resourceType,
		},
	)
}

func (h Handler) deleteBinding(
	c echo.Context,
	org, id uuid.UUID,
	actor services.BindingActor,
) error {
	return deleted(c, h.Service.DeleteBinding(c.Request().Context(), actor, org, id))
}

func (h Handler) ListActiveGrants(c echo.Context, org, id uuid.UUID) error {
	result, err := h.Service.ActiveGrants(c.Request().Context(), org, id)
	return reply(c, result, err)
}
