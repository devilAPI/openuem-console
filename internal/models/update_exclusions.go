package models

import (
	"context"
	"errors"
	"fmt"

	ent "github.com/open-uem/ent"
	"github.com/open-uem/ent/agent"
	"github.com/open-uem/ent/predicate"
	"github.com/open-uem/ent/site"
	"github.com/open-uem/ent/tenant"
	"github.com/open-uem/ent/updateexclusion"
)

// Scopes of an update exclusion: the updates of a package are ignored on one
// computer, on every computer of an organization, or on every computer
const (
	UpdateExclusionScopeComputer     = "computer"
	UpdateExclusionScopeOrganization = "organization"
	UpdateExclusionScopeEveryone     = "everyone"
)

// agentTenantID returns the tenant the agent's site belongs to
func (m *Model) agentTenantID(agentID string) (int, error) {
	s, err := m.Client.Site.Query().WithTenant().Where(site.HasAgentsWith(agent.ID(agentID))).Only(context.Background())
	if err != nil {
		return 0, fmt.Errorf("could not get the organization of the computer: %w", err)
	}
	if s.Edges.Tenant == nil {
		return 0, errors.New("the site of the computer has no organization")
	}
	return s.Edges.Tenant.ID, nil
}

// updateExclusionScopePredicate matches the exclusions of a package in one scope
func updateExclusionScopePredicate(agentID string, tenantID int, scope string) predicate.UpdateExclusion {
	switch scope {
	case UpdateExclusionScopeComputer:
		return updateexclusion.HasOwnerWith(agent.ID(agentID))
	case UpdateExclusionScopeOrganization:
		return updateexclusion.HasTenantWith(tenant.ID(tenantID))
	case UpdateExclusionScopeEveryone:
		return updateexclusion.And(updateexclusion.Not(updateexclusion.HasOwner()), updateexclusion.Not(updateexclusion.HasTenant()))
	}
	return nil
}

// updateExclusionAppliesToAgent matches the exclusions that apply to a computer:
// its own rules, the rules of its organization and everyone's rules
func updateExclusionAppliesToAgent(agentID string, tenantID int) predicate.UpdateExclusion {
	return updateexclusion.Or(
		updateexclusion.HasOwnerWith(agent.ID(agentID)),
		updateexclusion.HasTenantWith(tenant.ID(tenantID)),
		updateexclusion.And(updateexclusion.Not(updateexclusion.HasOwner()), updateexclusion.Not(updateexclusion.HasTenant())),
	)
}

// GetUpdateExclusionsForAgent returns the update exclusions that apply to a computer
func (m *Model) GetUpdateExclusionsForAgent(agentID string) ([]*ent.UpdateExclusion, error) {
	tenantID, err := m.agentTenantID(agentID)
	if err != nil {
		return nil, err
	}

	return m.Client.UpdateExclusion.Query().
		WithOwner().
		WithTenant().
		Where(updateExclusionAppliesToAgent(agentID, tenantID)).
		Order(ent.Asc(updateexclusion.FieldCreatedAt)).
		All(context.Background())
}

// GetIgnoredPackageIDsForAgent returns the package ids whose updates are ignored
// for a computer, considering its own rules, its organization's and everyone's
func (m *Model) GetIgnoredPackageIDsForAgent(agentID string) ([]string, error) {
	tenantID, err := m.agentTenantID(agentID)
	if err != nil {
		return nil, err
	}

	return m.Client.UpdateExclusion.Query().
		Where(updateExclusionAppliesToAgent(agentID, tenantID)).
		Select(updateexclusion.FieldPackageID).
		Strings(context.Background())
}

// CreateUpdateExclusion ignores the updates of a package on a computer, on every
// computer of its organization, or on every computer
func (m *Model) CreateUpdateExclusion(agentID, packageID, packageName, source, reason, scope string) error {
	tenantID, err := m.agentTenantID(agentID)
	if err != nil {
		return err
	}

	scopePredicate := updateExclusionScopePredicate(agentID, tenantID, scope)
	if scopePredicate == nil {
		return fmt.Errorf("unknown update exclusion scope: %s", scope)
	}

	exists, err := m.Client.UpdateExclusion.Query().
		Where(updateexclusion.PackageID(packageID), scopePredicate).
		Exist(context.Background())
	if err != nil {
		return err
	}

	if exists {
		query := m.Client.UpdateExclusion.Update().
			Where(updateexclusion.PackageID(packageID), scopePredicate).
			SetPackageName(packageName).
			SetSource(source)
		if reason != "" {
			query = query.SetReason(reason)
		}
		return query.Exec(context.Background())
	}

	query := m.Client.UpdateExclusion.Create().
		SetPackageID(packageID).
		SetPackageName(packageName).
		SetSource(source)
	if reason != "" {
		query = query.SetReason(reason)
	}
	switch scope {
	case UpdateExclusionScopeComputer:
		query = query.SetOwnerID(agentID)
	case UpdateExclusionScopeOrganization:
		query = query.SetTenantID(tenantID)
	case UpdateExclusionScopeEveryone:
		// No edge: the rule applies to every organization, like the global settings
	}

	return query.Exec(context.Background())
}

// DeleteUpdateExclusionsForAgent stops ignoring the updates of a package on a
// computer. The computer's own rules and its organization's are always removed.
// Rules that apply to every organization are only removed from the console's
// global view (allowGlobal), so an organization can't erase a rule another one
// relies on. It returns how many rules were removed
func (m *Model) DeleteUpdateExclusionsForAgent(agentID, packageID string, allowGlobal bool) (int, error) {
	tenantID, err := m.agentTenantID(agentID)
	if err != nil {
		return 0, err
	}

	predicates := []predicate.UpdateExclusion{
		updateexclusion.HasOwnerWith(agent.ID(agentID)),
		updateexclusion.HasTenantWith(tenant.ID(tenantID)),
	}
	if allowGlobal {
		predicates = append(predicates, updateexclusion.And(
			updateexclusion.Not(updateexclusion.HasOwner()),
			updateexclusion.Not(updateexclusion.HasTenant()),
		))
	}

	n, err := m.Client.UpdateExclusion.Delete().
		Where(updateexclusion.PackageID(packageID), updateexclusion.Or(predicates...)).
		Exec(context.Background())
	return n, err
}

// GetUpdateExclusions returns the update exclusions an organization can manage:
// its own rules, everyone's rules and the rules of its computers. The global
// view of the console (tenantID -1) only shows everyone's rules
func (m *Model) GetUpdateExclusions(tenantID int) ([]*ent.UpdateExclusion, error) {
	query := m.Client.UpdateExclusion.Query().WithOwner().WithTenant()

	if tenantID == -1 {
		return query.Where(
			updateexclusion.Not(updateexclusion.HasOwner()),
			updateexclusion.Not(updateexclusion.HasTenant()),
		).Order(ent.Asc(updateexclusion.FieldCreatedAt)).All(context.Background())
	}

	return query.Where(
		updateexclusion.Or(
			updateexclusion.HasTenantWith(tenant.ID(tenantID)),
			updateexclusion.HasOwnerWith(agent.HasSiteWith(site.HasTenantWith(tenant.ID(tenantID)))),
			updateexclusion.And(updateexclusion.Not(updateexclusion.HasOwner()), updateexclusion.Not(updateexclusion.HasTenant())),
		),
	).Order(ent.Asc(updateexclusion.FieldCreatedAt)).All(context.Background())
}

// UpdateUpdateExclusion edits an update exclusion by id: an empty reason
// clears the note of the rule
func (m *Model) UpdateUpdateExclusion(id int, reason string) error {
	query := m.Client.UpdateExclusion.UpdateOneID(id)
	if reason != "" {
		query = query.SetReason(reason)
	} else {
		query = query.ClearReason()
	}
	return query.Exec(context.Background())
}

// AddUpdateExclusionToAgents adds the rule of an update exclusion to more
// computers: it ignores the updates of the same package on each of them, with
// the same reason as the edited rule
func (m *Model) AddUpdateExclusionToAgents(e *ent.UpdateExclusion, agentIDs []string, reason string) error {
	for _, agentID := range agentIDs {
		if err := m.CreateUpdateExclusion(agentID, e.PackageID, e.PackageName, e.Source, reason, UpdateExclusionScopeComputer); err != nil {
			return err
		}
	}
	return nil
}

// DeleteUpdateExclusion removes an update exclusion by id
func (m *Model) DeleteUpdateExclusion(id int) error {
	return m.Client.UpdateExclusion.DeleteOneID(id).Exec(context.Background())
}
