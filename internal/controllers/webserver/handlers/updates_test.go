package handlers

import (
	"testing"
	"time"

	"github.com/open-uem/ent"
	openuem_nats "github.com/open-uem/nats"
	"github.com/open-uem/openuem-console/internal/views/deploy_views"
	"github.com/open-uem/openuem-console/internal/views/partials"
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

func TestSortUpdateStatusRows(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	t2 := t0.Add(2 * time.Hour)

	run := func(started time.Time, failed bool) *openuem_nats.UpdateRun {
		run := &openuem_nats.UpdateRun{Started: started, Finished: started.Add(time.Minute)}
		if failed {
			run.Error = "could not list updates"
		}
		return run
	}

	rows := []deploy_views.UpdateStatusRow{
		{Nickname: "finished", Reachable: true, Run: run(t0, false)},
		{Nickname: "offline"},
		{Nickname: "running", Reachable: true, Run: &openuem_nats.UpdateRun{Started: t1}},
		{Nickname: "failed", Reachable: true, Run: run(t2, true)},
	}

	// By status, the runs that need attention first: the one in progress, then the
	// failure, and the finished ones last
	sortUpdateStatusRows(rows, partials.PaginationAndSort{SortBy: "status", SortOrder: "asc"})
	assert.Equal(t, []string{"running", "failed", "offline", "finished"}, nicknames(rows))

	sortUpdateStatusRows(rows, partials.PaginationAndSort{SortBy: "status", SortOrder: "desc"})
	assert.Equal(t, []string{"finished", "offline", "failed", "running"}, nicknames(rows))

	// By the time of the last run, the oldest first, without a tie by nickname
	rows = []deploy_views.UpdateStatusRow{
		{Nickname: "never"},
		{Nickname: "late", Reachable: true, Run: run(t2, false)},
		{Nickname: "early", Reachable: true, Run: run(t0, false)},
	}
	sortUpdateStatusRows(rows, partials.PaginationAndSort{SortBy: "lastrun", SortOrder: "asc"})
	assert.Equal(t, []string{"never", "early", "late"}, nicknames(rows))
	sortUpdateStatusRows(rows, partials.PaginationAndSort{SortBy: "lastrun", SortOrder: "desc"})
	assert.Equal(t, []string{"late", "early", "never"}, nicknames(rows))

	// By nickname, the ties of the OS are broken by nickname
	rows = []deploy_views.UpdateStatusRow{
		{Nickname: "beta", OS: "windows"},
		{Nickname: "alpha", OS: "linux"},
		{Nickname: "gamma", OS: "windows"},
	}
	sortUpdateStatusRows(rows, partials.PaginationAndSort{SortBy: "os", SortOrder: "asc"})
	assert.Equal(t, []string{"alpha", "beta", "gamma"}, nicknames(rows))
}

func TestPageOfUpdateStatusRows(t *testing.T) {
	rows := []deploy_views.UpdateStatusRow{{Nickname: "1"}, {Nickname: "2"}, {Nickname: "3"}, {Nickname: "4"}, {Nickname: "5"}, {Nickname: "6"}, {Nickname: "7"}}

	assert.Len(t, pageOfUpdateStatusRows(rows, partials.PaginationAndSort{CurrentPage: 1, PageSize: 3}), 3)
	assert.Len(t, pageOfUpdateStatusRows(rows, partials.PaginationAndSort{CurrentPage: 2, PageSize: 3}), 3)
	assert.Equal(t, []string{"7"}, nicknames(pageOfUpdateStatusRows(rows, partials.PaginationAndSort{CurrentPage: 3, PageSize: 3})))

	// A page beyond the last row is empty, the filter forms send the first page
	assert.Empty(t, pageOfUpdateStatusRows(rows, partials.PaginationAndSort{CurrentPage: 4, PageSize: 3}))
	assert.Empty(t, pageOfUpdateStatusRows(rows, partials.PaginationAndSort{CurrentPage: 0, PageSize: 3}))
	assert.Len(t, pageOfUpdateStatusRows(rows, partials.PaginationAndSort{CurrentPage: 1, PageSize: 0}), 7)
}

func nicknames(rows []deploy_views.UpdateStatusRow) []string {
	nicknames := make([]string, len(rows))
	for i, row := range rows {
		nicknames[i] = row.Nickname
	}
	return nicknames
}
