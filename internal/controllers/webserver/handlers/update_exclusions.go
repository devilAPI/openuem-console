package handlers

import (
	"strconv"

	"github.com/invopop/ctxi18n/i18n"
	"github.com/labstack/echo/v4"
	"github.com/open-uem/ent"
	"github.com/open-uem/openuem-console/internal/models"
	"github.com/open-uem/openuem-console/internal/views/deploy_views"
	"github.com/open-uem/openuem-console/internal/views/partials"
)

// ComputerIgnoreUpdate ignores the updates of a package on a computer, on every
// computer of its organization, or on every computer
func (h *Handler) ComputerIgnoreUpdate(c echo.Context) error {
	commonInfo, err := h.GetCommonInfo(c)
	if err != nil {
		return err
	}

	agentID := c.Param("uuid")
	if agentID == "" {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "agents.no_empty_id"), false))
	}

	// The agent must belong to the current organization and site
	if _, err := h.Model.GetAgentById(agentID, commonInfo); err != nil {
		return RenderError(c, partials.ErrorMessage(err.Error(), false))
	}

	packageID := c.FormValue("packageId")
	if packageID == "" {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "package_updates.no_empty_id"), false))
	}

	scope := c.FormValue("scope")
	switch scope {
	case models.UpdateExclusionScopeComputer, models.UpdateExclusionScopeOrganization, models.UpdateExclusionScopeEveryone:
	default:
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "package_updates.invalid_scope"), false))
	}

	if err := h.Model.CreateUpdateExclusion(agentID, packageID, c.FormValue("packageName"), c.FormValue("source"), c.FormValue("reason"), scope); err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "package_updates.could_not_ignore", err.Error()), true))
	}

	return h.renderComputerAvailableUpdates(c, i18n.T(c.Request().Context(), "package_updates.ignored", c.FormValue("packageName")))
}

// ComputerUnignoreUpdate stops ignoring the updates of a package on a computer.
// Every rule that applies to it is removed: its own, its organization's and
// everyone's
func (h *Handler) ComputerUnignoreUpdate(c echo.Context) error {
	commonInfo, err := h.GetCommonInfo(c)
	if err != nil {
		return err
	}

	agentID := c.Param("uuid")
	if agentID == "" {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "agents.no_empty_id"), false))
	}

	// The agent must belong to the current organization and site
	if _, err := h.Model.GetAgentById(agentID, commonInfo); err != nil {
		return RenderError(c, partials.ErrorMessage(err.Error(), false))
	}

	packageID := c.FormValue("packageId")
	if packageID == "" {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "package_updates.no_empty_id"), false))
	}

	if err := h.Model.DeleteUpdateExclusionsForAgent(agentID, packageID); err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "package_updates.could_not_unignore", err.Error()), true))
	}

	return h.renderComputerAvailableUpdates(c, i18n.T(c.Request().Context(), "package_updates.unignored", c.FormValue("packageName")))
}

// DeployUpdateExclusions shows the updates that are ignored on the computers of
// the current organization, or by every organization in the console's global view
func (h *Handler) DeployUpdateExclusions(c echo.Context) error {
	commonInfo, err := h.GetCommonInfo(c)
	if err != nil {
		return err
	}

	tenantID, err := strconv.Atoi(commonInfo.TenantID)
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "tenants.could_not_convert_to_int", err.Error()), true))
	}

	exclusions, err := h.Model.GetUpdateExclusions(tenantID)
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.could_not_list", err.Error()), true))
	}

	return RenderView(c, deploy_views.DeployIndex("| Deploy", deploy_views.UpdateExclusions(c, exclusions, commonInfo), commonInfo))
}

// DeployUpdateExclusionDelete removes an ignored update rule
func (h *Handler) DeployUpdateExclusionDelete(c echo.Context) error {
	commonInfo, err := h.GetCommonInfo(c)
	if err != nil {
		return err
	}

	tenantID, err := strconv.Atoi(commonInfo.TenantID)
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "tenants.could_not_convert_to_int", err.Error()), true))
	}

	// The exclusion must belong to the current organization: its own rules,
	// everyone's rules and the rules of its computers
	exclusions, err := h.Model.GetUpdateExclusions(tenantID)
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.could_not_list", err.Error()), true))
	}

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "tenants.could_not_convert_to_int", err.Error()), false))
	}

	found := false
	for _, e := range exclusions {
		if e.ID == id {
			found = true
			break
		}
	}
	if !found {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.not_found"), false))
	}

	if err := h.Model.DeleteUpdateExclusion(id); err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.could_not_delete", err.Error()), true))
	}

	return h.DeployUpdateExclusions(c)
}
