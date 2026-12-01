package handlers

import (
	"encoding/json"
	"errors"
	"strconv"

	"github.com/invopop/ctxi18n/i18n"
	"github.com/labstack/echo/v4"
	"github.com/open-uem/ent"
	openuem_nats "github.com/open-uem/nats"
	"github.com/open-uem/openuem-console/internal/models"
	"github.com/open-uem/openuem-console/internal/views/computers_views"
	"github.com/open-uem/openuem-console/internal/views/deploy_views"
	"github.com/open-uem/openuem-console/internal/views/filters"
	"github.com/open-uem/openuem-console/internal/views/partials"
)

// Server-side limits of the exclusion fields. The form suggests the same ones,
// but the values are stored and shown to every console user, so they can't be
// sent unbounded. The text limits match the varchar(255) columns of the ent
// schema, so a value that passes can't fail the insert
const (
	maxExclusionPackageIDLength = 255
	maxExclusionTextLength      = 255
	maxExclusionSourceLength    = 64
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
	if len(packageID) > maxExclusionPackageIDLength {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "package_updates.input_too_long"), false))
	}

	// The free-text fields are stored and shown to every console user, so they are bounded
	// (the form suggests the same limits) and can't grow without one
	packageName := c.FormValue("packageName")
	source := c.FormValue("source")
	reason := c.FormValue("reason")
	if len(packageName) > maxExclusionTextLength || len(source) > maxExclusionSourceLength || len(reason) > maxExclusionTextLength {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "package_updates.input_too_long"), false))
	}

	scope := c.FormValue("scope")
	switch scope {
	case models.UpdateExclusionScopeComputer, models.UpdateExclusionScopeOrganization, models.UpdateExclusionScopeEveryone:
	default:
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "package_updates.invalid_scope"), false))
	}

	if err := h.Model.CreateUpdateExclusion(agentID, packageID, packageName, source, reason, scope); err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "package_updates.could_not_ignore", err.Error()), true))
	}

	// The answer swaps only the row of the package: asking the agent for its
	// updates again, like a re-render of the list does, would take as long as
	// the page took to show them (the agent runs the package manager)
	message := i18n.T(c.Request().Context(), "package_updates.ignored", packageName)
	if row, index, err := rowFromRequest(c); err == nil {
		exclusion, err := h.exclusionForPackage(agentID, packageID)
		if err != nil {
			return RenderError(c, partials.ErrorMessage(err.Error(), true))
		}
		return RenderView(c, computers_views.UpdateExclusionResult(message, agentID, index, *row, exclusion, commonInfo))
	}
	return h.renderComputerAvailableUpdates(c, message)
}

// rowFromRequest returns the update of the row the request was sent from. The
// form posts it as JSON with its index in the list, so the row can be swapped
// in the answer without asking the agent for its updates again
func rowFromRequest(c echo.Context) (*openuem_nats.AvailableUpdate, int, error) {
	data := c.FormValue("update")
	if data == "" {
		return nil, 0, errors.New("no update in the request")
	}
	row := openuem_nats.AvailableUpdate{}
	if err := json.Unmarshal([]byte(data), &row); err != nil {
		return nil, 0, err
	}
	index, err := strconv.Atoi(c.FormValue("index"))
	if err != nil || index < 0 {
		return nil, 0, errors.New("invalid row index")
	}
	return &row, index, nil
}

// exclusionForPackage returns the exclusion that ignores the package on the
// computer, if any. The most specific one wins: the computer's own rule over
// its organization's over everyone's
func (h *Handler) exclusionForPackage(agentID, packageID string) (*ent.UpdateExclusion, error) {
	exclusions, err := h.Model.GetUpdateExclusionsForAgent(agentID)
	if err != nil {
		return nil, err
	}
	return ignoredByPackage(exclusions)[packageID], nil
}

// ComputerUnignoreUpdate stops ignoring the updates of a package on a computer.
// The computer's own rules and its organization's are removed. Rules that apply
// to every organization are only removed from the console's global view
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

	removed, err := h.Model.DeleteUpdateExclusionsForAgent(agentID, packageID, commonInfo.TenantID == "-1")
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "package_updates.could_not_unignore", err.Error()), true))
	}

	// The answer swaps only the row of the package, like the ignore request
	message := i18n.T(c.Request().Context(), "package_updates.unignored", c.FormValue("packageName"))
	if removed == 0 {
		// Only a rule that applies to every organization is left: it isn't
		// removed outside the console's global view
		message = i18n.T(c.Request().Context(), "package_updates.unignored_global", c.FormValue("packageName"))
	}
	if row, index, err := rowFromRequest(c); err == nil {
		exclusion, err := h.exclusionForPackage(agentID, packageID)
		if err != nil {
			return RenderError(c, partials.ErrorMessage(err.Error(), true))
		}
		return RenderView(c, computers_views.UpdateExclusionResult(message, agentID, index, *row, exclusion, commonInfo))
	}
	return h.renderComputerAvailableUpdates(c, message)
}

// DeployUpdateExclusions shows the updates that are ignored on the computers of
// the current organization, or by every organization in the console's global view
func (h *Handler) DeployUpdateExclusions(c echo.Context, successMessage string) error {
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

	return RenderView(c, deploy_views.DeployIndex("| Deploy", deploy_views.UpdateExclusions(c, exclusions, successMessage, commonInfo), commonInfo))
}

// DeployUpdateExclusionEditForm renders the edit dialog of a rule on demand:
// the page has one slot, and the dialog is fetched when a rule's edit button is
// used, so the page doesn't grow with the rules times the computers of the
// organization
func (h *Handler) DeployUpdateExclusionEditForm(c echo.Context) error {
	commonInfo, err := h.GetCommonInfo(c)
	if err != nil {
		return err
	}

	tenantID, err := strconv.Atoi(commonInfo.TenantID)
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "tenants.could_not_convert_to_int", err.Error()), true))
	}

	// The exclusion must be one this organization can manage, like the edit
	// action: its own rules, its computers' rules and the rules that apply to
	// every organization (which only the console's global view may edit)
	exclusions, err := h.Model.GetUpdateExclusions(tenantID)
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.could_not_list", err.Error()), true))
	}

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "tenants.could_not_convert_to_int", err.Error()), false))
	}

	var exclusion *ent.UpdateExclusion
	for _, e := range exclusions {
		if e.ID != id {
			continue
		}
		if tenantID != -1 && e.Edges.Owner == nil && e.Edges.Tenant == nil {
			break
		}
		exclusion = e
		break
	}
	if exclusion == nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.not_found"), false))
	}

	// The computers the rule could be added to, only for a computer's rule in an
	// organization view: an organization or everyone rule covers every computer
	// already, and the console's global view manages the everyone rules only
	var agents []*ent.Agent
	if exclusion.Edges.Owner != nil && tenantID != -1 {
		agents, err = h.Model.GetAllAgents(filters.AgentFilter{}, commonInfo)
		if err != nil {
			return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.could_not_list", err.Error()), true))
		}
	}

	return RenderView(c, deploy_views.UpdateExclusionEditForm(exclusion, deploy_views.ExclusionCandidates(exclusion, agents, exclusions), commonInfo))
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

	// The exclusion must be one this organization can manage: its own rules, its
	// computers' rules and the rules that apply to every organization (which only
	// the console's global view may delete)
	exclusions, err := h.Model.GetUpdateExclusions(tenantID)
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.could_not_list", err.Error()), true))
	}

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "tenants.could_not_convert_to_int", err.Error()), false))
	}

	found := false
	packageName := ""
	for _, e := range exclusions {
		if e.ID != id {
			continue
		}
		found = true
		packageName = e.PackageName
		// Rules that apply to every organization are only managed in the console's
		// global view, so an organization can't erase a rule another one relies on
		if tenantID != -1 && e.Edges.Owner == nil && e.Edges.Tenant == nil {
			found = false
		}
		break
	}
	if !found {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.not_found"), false))
	}

	if err := h.Model.DeleteUpdateExclusion(id); err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.could_not_delete", err.Error()), true))
	}

	return h.DeployUpdateExclusions(c, i18n.T(c.Request().Context(), "package_updates.unignored", packageName))
}

// DeployUpdateExclusionEdit edits an ignored update rule: it changes its reason
// and can add the rule to more computers
func (h *Handler) DeployUpdateExclusionEdit(c echo.Context) error {
	commonInfo, err := h.GetCommonInfo(c)
	if err != nil {
		return err
	}

	tenantID, err := strconv.Atoi(commonInfo.TenantID)
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "tenants.could_not_convert_to_int", err.Error()), true))
	}

	// The exclusion must be one this organization can manage, like the remove
	// action: its own rules, its computers' rules and the rules that apply to
	// every organization (which only the console's global view may edit)
	exclusions, err := h.Model.GetUpdateExclusions(tenantID)
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.could_not_list", err.Error()), true))
	}

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "tenants.could_not_convert_to_int", err.Error()), false))
	}

	var exclusion *ent.UpdateExclusion
	for _, e := range exclusions {
		if e.ID != id {
			continue
		}
		if tenantID != -1 && e.Edges.Owner == nil && e.Edges.Tenant == nil {
			break
		}
		exclusion = e
		break
	}
	if exclusion == nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.not_found"), false))
	}

	// The free-text reason is stored and shown to every console user, so it is
	// bounded (the form suggests the same limit). An empty reason clears the note
	reason := c.FormValue("reason")
	if len(reason) > maxExclusionTextLength {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "package_updates.input_too_long"), false))
	}

	// The rule can be added to more computers, which must belong to the current
	// organization and site. Rules that apply to an organization or to everyone
	// cover every computer already, so only a computer's rule is extended. The
	// uk-select of the form submits the selected computers as agentIds[], and
	// the ids are deduplicated so a request can't repeat the work of one
	params, err := c.FormParams()
	if err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.could_not_edit", err.Error()), true))
	}
	agentIDs := []string{}
	seen := map[string]bool{}
	for _, agentID := range params["agentIds[]"] {
		if agentID != "" && !seen[agentID] {
			seen[agentID] = true
			agentIDs = append(agentIDs, agentID)
		}
	}
	if exclusion.Edges.Owner != nil {
		for _, agentID := range agentIDs {
			if _, err := h.Model.GetAgentById(agentID, commonInfo); err != nil {
				return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.computer_not_allowed"), false))
			}
		}
	}

	if err := h.Model.UpdateUpdateExclusion(id, reason); err != nil {
		return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.could_not_edit", err.Error()), true))
	}

	if exclusion.Edges.Owner != nil && len(agentIDs) > 0 {
		if err := h.Model.AddUpdateExclusionToAgents(exclusion, agentIDs, reason); err != nil {
			return RenderError(c, partials.ErrorMessage(i18n.T(c.Request().Context(), "updateexclusions.could_not_add", err.Error()), true))
		}
		return h.DeployUpdateExclusions(c, i18n.T(c.Request().Context(), "updateexclusions.edited_added", exclusion.PackageName, len(agentIDs)))
	}

	return h.DeployUpdateExclusions(c, i18n.T(c.Request().Context(), "updateexclusions.edited", exclusion.PackageName))
}
