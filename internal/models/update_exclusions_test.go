package models

import (
	"context"
	"fmt"
	"testing"

	"github.com/open-uem/ent/enttest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

type UpdateExclusionsTestSuite struct {
	suite.Suite
	t     enttest.TestingT
	model Model
}

func (suite *UpdateExclusionsTestSuite) SetupTest() {
	client := enttest.Open(suite.t, "sqlite3", "file:ent?mode=memory&_fk=1")
	suite.model = Model{Client: client}
}

func (suite *UpdateExclusionsTestSuite) agentID(i int) string {
	return fmt.Sprintf("00000000-0000-0000-0000-%012d", i)
}

// fixture creates a tenant with a site and n computers of that site
func (suite *UpdateExclusionsTestSuite) fixture(n int) (tenantID, siteID int, agentIDs []string) {
	ctx := context.Background()

	tenant, err := suite.model.Client.Tenant.Create().Save(ctx)
	assert.NoError(suite.T(), err)
	site, err := suite.model.Client.Site.Create().SetTenantID(tenant.ID).Save(ctx)
	assert.NoError(suite.T(), err)

	for i := 0; i < n; i++ {
		a, err := suite.model.Client.Agent.Create().
			SetID(suite.agentID(i)).
			SetOs("windows").
			SetHostname(fmt.Sprintf("pc-%d", i)).
			AddSiteIDs(site.ID).
			Save(ctx)
		assert.NoError(suite.T(), err)
		agentIDs = append(agentIDs, a.ID)
	}
	return tenant.ID, site.ID, agentIDs
}

func (suite *UpdateExclusionsTestSuite) TestCreateUpdateExclusionScopes() {
	tenantID, _, agentIDs := suite.fixture(2)
	agent, other := agentIDs[0], agentIDs[1]
	_ = tenantID

	// The computer scope ignores the updates on the computer
	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "Git.Git", "Git", "winget", "why not", UpdateExclusionScopeComputer))
	exclusions, err := suite.model.GetUpdateExclusionsForAgent(agent)
	assert.NoError(suite.T(), err, "should list the computer rule")
	assert.Len(suite.T(), exclusions, 1)
	assert.Equal(suite.T(), "Git.Git", exclusions[0].PackageID)
	assert.Equal(suite.T(), "why not", exclusions[0].Reason)
	assert.NotNil(suite.T(), exclusions[0].Edges.Owner, "the rule should have an owner")

	// The organization scope ignores the updates on every computer of the
	// organization, and the everyone scope on every computer
	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "7zip.7zip", "7-Zip", "winget", "", UpdateExclusionScopeOrganization))
	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "VideoLAN.VLC", "VLC", "winget", "", UpdateExclusionScopeEveryone))

	// The owner sees its own rule, the organization's and everyone's; the other
	// computer only the organization's and everyone's
	exclusions, err = suite.model.GetUpdateExclusionsForAgent(agent)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), exclusions, 3, "the owner should see three rules")
	exclusions, err = suite.model.GetUpdateExclusionsForAgent(other)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), exclusions, 2, "the other computer sees the organization's and everyone's rules")

	// The ignored ids of the other computer don't include the computer rule
	ids, err := suite.model.GetIgnoredPackageIDsForAgent(other)
	assert.NoError(suite.T(), err)
	assert.ElementsMatch(suite.T(), []string{"7zip.7zip", "VideoLAN.VLC"}, ids)

	// An unknown scope is refused
	assert.Error(suite.T(), suite.model.CreateUpdateExclusion(agent, "Some.Package", "Some", "winget", "", "galaxy"))
}

func (suite *UpdateExclusionsTestSuite) TestCreateUpdateExclusionIsIdempotent() {
	_, _, agentIDs := suite.fixture(1)
	agent := agentIDs[0]

	// A second ignore of the same package in the same scope updates the rule
	// instead of adding one
	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "Git.Git", "Git", "winget", "first", UpdateExclusionScopeComputer))
	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "Git.Git", "Git for Windows", "winget", "", UpdateExclusionScopeComputer))

	exclusions, err := suite.model.GetUpdateExclusionsForAgent(agent)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), exclusions, 1)
	assert.Equal(suite.T(), "Git for Windows", exclusions[0].PackageName, "the name should be updated")
	assert.Equal(suite.T(), "first", exclusions[0].Reason, "an empty reason keeps the previous one")
}

func (suite *UpdateExclusionsTestSuite) TestCreateUpdateExclusionWithoutTenant() {
	ctx := context.Background()

	// A computer whose site has no organization can't be ignored
	site, err := suite.model.Client.Site.Create().Save(ctx)
	assert.NoError(suite.T(), err)
	agent, err := suite.model.Client.Agent.Create().
		SetID(suite.agentID(0)).
		SetOs("windows").
		SetHostname("pc-0").
		AddSiteIDs(site.ID).
		Save(ctx)
	assert.NoError(suite.T(), err)

	assert.Error(suite.T(), suite.model.CreateUpdateExclusion(agent.ID, "Git.Git", "Git", "winget", "", UpdateExclusionScopeComputer))
}

func (suite *UpdateExclusionsTestSuite) TestDeleteUpdateExclusionsForAgent() {
	_, _, agentIDs := suite.fixture(2)
	agent, other := agentIDs[0], agentIDs[1]

	// The package is ignored by a rule of the computer, one of its organization
	// and one that applies to every organization
	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "Git.Git", "Git", "winget", "", UpdateExclusionScopeComputer))
	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "Git.Git", "Git", "winget", "", UpdateExclusionScopeOrganization))
	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "Git.Git", "Git", "winget", "", UpdateExclusionScopeEveryone))

	// Un-ignore outside the console's global view keeps the everyone rule
	removed, err := suite.model.DeleteUpdateExclusionsForAgent(agent, "Git.Git", false)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), 2, removed, "the computer's and its organization's rules are removed")
	ids, err := suite.model.GetIgnoredPackageIDsForAgent(agent)
	assert.NoError(suite.T(), err)
	assert.ElementsMatch(suite.T(), []string{"Git.Git"}, ids, "the package is still ignored by the everyone rule")

	// Un-ignore in the console's global view also removes the everyone rule
	removed, err = suite.model.DeleteUpdateExclusionsForAgent(agent, "Git.Git", true)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), 1, removed)
	ids, err = suite.model.GetIgnoredPackageIDsForAgent(agent)
	assert.NoError(suite.T(), err)
	assert.Empty(suite.T(), ids, "no rule applies anymore")

	// No rule of the package is left for the other computer either
	ids, err = suite.model.GetIgnoredPackageIDsForAgent(other)
	assert.NoError(suite.T(), err)
	assert.Empty(suite.T(), ids)
}

func (suite *UpdateExclusionsTestSuite) TestGetUpdateExclusionsByView() {
	ctx := context.Background()
	tenantID, _, agentIDs := suite.fixture(1)
	agent := agentIDs[0]

	otherTenant, err := suite.model.Client.Tenant.Create().Save(ctx)
	assert.NoError(suite.T(), err)
	otherSite, err := suite.model.Client.Site.Create().SetTenantID(otherTenant.ID).Save(ctx)
	assert.NoError(suite.T(), err)
	otherAgent, err := suite.model.Client.Agent.Create().
		SetID(suite.agentID(5)).
		SetOs("windows").
		SetHostname("other").
		AddSiteIDs(otherSite.ID).
		Save(ctx)
	assert.NoError(suite.T(), err)

	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "Git.Git", "Git", "winget", "", UpdateExclusionScopeComputer))
	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "7zip.7zip", "7-Zip", "winget", "", UpdateExclusionScopeOrganization))
	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "VideoLAN.VLC", "VLC", "winget", "", UpdateExclusionScopeEveryone))
	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(otherAgent.ID, "Some.Package", "Some", "winget", "", UpdateExclusionScopeComputer))
	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(otherAgent.ID, "Other.Package", "Other", "winget", "", UpdateExclusionScopeOrganization))

	// An organization manages its own rules, its computers' rules and the
	// rules that apply to every organization
	exclusions, err := suite.model.GetUpdateExclusions(tenantID)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), exclusions, 3)
	for _, e := range exclusions {
		if e.Edges.Tenant != nil {
			assert.NotEqual(suite.T(), otherTenant.ID, e.Edges.Tenant.ID, "another organization's rule is listed")
		}
	}

	// The console's global view manages the rules of every organization only
	exclusions, err = suite.model.GetUpdateExclusions(-1)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), exclusions, 1)
	assert.Equal(suite.T(), "VideoLAN.VLC", exclusions[0].PackageID)
}

func (suite *UpdateExclusionsTestSuite) TestUpdateUpdateExclusion() {
	_, _, agentIDs := suite.fixture(1)
	agent := agentIDs[0]

	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "Git.Git", "Git", "winget", "first reason", UpdateExclusionScopeComputer))
	exclusions, err := suite.model.GetUpdateExclusionsForAgent(agent)
	assert.NoError(suite.T(), err)

	// The reason can be changed
	assert.NoError(suite.T(), suite.model.UpdateUpdateExclusion(exclusions[0].ID, "second reason"))
	updated, err := suite.model.GetUpdateExclusionsForAgent(agent)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "second reason", updated[0].Reason)

	// An empty reason clears the note
	assert.NoError(suite.T(), suite.model.UpdateUpdateExclusion(exclusions[0].ID, ""))
	updated, err = suite.model.GetUpdateExclusionsForAgent(agent)
	assert.NoError(suite.T(), err)
	assert.Empty(suite.T(), updated[0].Reason)
}

func (suite *UpdateExclusionsTestSuite) TestAddUpdateExclusionToAgents() {
	tenantID, _, agentIDs := suite.fixture(3)
	agent, first, second := agentIDs[0], agentIDs[1], agentIDs[2]

	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "Git.Git", "Git", "winget", "the reason", UpdateExclusionScopeComputer))
	exclusions, err := suite.model.GetUpdateExclusionsForAgent(agent)
	assert.NoError(suite.T(), err)

	// The rule is added to more computers, each one with its own rule
	assert.NoError(suite.T(), suite.model.AddUpdateExclusionToAgents(exclusions[0], []string{first, second}, "the reason"))

	for _, id := range []string{first, second} {
		rules, err := suite.model.GetUpdateExclusionsForAgent(id)
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), rules, 1)
		assert.Equal(suite.T(), "Git.Git", rules[0].PackageID)
		assert.Equal(suite.T(), "the reason", rules[0].Reason)
		assert.NotNil(suite.T(), rules[0].Edges.Owner)
	}

	// Every computer has its own rule of the package
	exclusions, err = suite.model.GetUpdateExclusions(tenantID)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), exclusions, 3)

	// Adding the rule again doesn't duplicate it
	assert.NoError(suite.T(), suite.model.AddUpdateExclusionToAgents(exclusions[0], []string{first}, "the reason"))
	exclusions, err = suite.model.GetUpdateExclusions(tenantID)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), exclusions, 3)
}

func (suite *UpdateExclusionsTestSuite) TestDeleteUpdateExclusion() {
	tenantID, _, agentIDs := suite.fixture(1)
	agent := agentIDs[0]

	assert.NoError(suite.T(), suite.model.CreateUpdateExclusion(agent, "Git.Git", "Git", "winget", "", UpdateExclusionScopeComputer))
	exclusions, err := suite.model.GetUpdateExclusions(tenantID)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), exclusions, 1)

	assert.NoError(suite.T(), suite.model.DeleteUpdateExclusion(exclusions[0].ID))
	exclusions, err = suite.model.GetUpdateExclusions(tenantID)
	assert.NoError(suite.T(), err)
	assert.Empty(suite.T(), exclusions)
}

func TestUpdateExclusionsTestSuite(t *testing.T) {
	suite.Run(t, new(UpdateExclusionsTestSuite))
}
