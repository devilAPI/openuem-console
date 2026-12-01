package handlers

import (
	"testing"

	"github.com/open-uem/ent"
	"github.com/stretchr/testify/assert"
)

func computerExclusion(id int, packageID string) *ent.UpdateExclusion {
	e := &ent.UpdateExclusion{ID: id, PackageID: packageID}
	e.Edges.Owner = &ent.Agent{ID: "agent-1"}
	return e
}

func organizationExclusion(id int, packageID string) *ent.UpdateExclusion {
	e := &ent.UpdateExclusion{ID: id, PackageID: packageID}
	e.Edges.Tenant = &ent.Tenant{ID: 7}
	return e
}

func everyoneExclusion(id int, packageID string) *ent.UpdateExclusion {
	return &ent.UpdateExclusion{ID: id, PackageID: packageID}
}

// TestIgnoredByPackageMostSpecificWins checks that the exclusion shown for a
// package is the most specific one, whatever order the rules were created in
func TestIgnoredByPackageMostSpecificWins(t *testing.T) {
	// The rules of one package in every scope, in the order they were created
	newestFirst := []*ent.UpdateExclusion{
		computerExclusion(1, "Git.Git"),
		organizationExclusion(2, "Git.Git"),
		everyoneExclusion(3, "Git.Git"),
	}
	oldestFirst := []*ent.UpdateExclusion{
		everyoneExclusion(3, "Git.Git"),
		organizationExclusion(2, "Git.Git"),
		computerExclusion(1, "Git.Git"),
	}
	globalThenOrganization := []*ent.UpdateExclusion{
		everyoneExclusion(3, "Git.Git"),
		organizationExclusion(2, "Git.Git"),
	}

	for _, exclusions := range [][]*ent.UpdateExclusion{newestFirst, oldestFirst} {
		ignored := ignoredByPackage(exclusions)
		assert.Len(t, ignored, 1, "the package is ignored")

		e, ok := ignored["Git.Git"]
		assert.True(t, ok, "the package should be ignored")
		assert.NotNil(t, e.Edges.Owner, "the computer's rule wins over its organization's and everyone's")
	}

	ignored := ignoredByPackage(globalThenOrganization)
	e, ok := ignored["Git.Git"]
	assert.True(t, ok, "the package should be ignored")
	assert.NotNil(t, e.Edges.Tenant, "the organization's rule wins over everyone's")

	// Rules of other packages are keyed by their own id
	ignored = ignoredByPackage([]*ent.UpdateExclusion{
		computerExclusion(1, "Git.Git"),
		organizationExclusion(2, "7zip.7zip"),
		everyoneExclusion(3, "VideoLAN.VLC"),
	})
	assert.Len(t, ignored, 3)
	assert.NotNil(t, ignored["7zip.7zip"].Edges.Tenant)
	assert.Nil(t, ignored["VideoLAN.VLC"].Edges.Tenant)
}
