package deploy_views

import (
	"bytes"
	"context"
	"strings"
	"testing"

	ctxi18n "github.com/invopop/ctxi18n"
	"github.com/open-uem/ent"
	"github.com/open-uem/openuem-console/internal/views/locales"
	"github.com/open-uem/openuem-console/internal/views/partials"
)

func computerRule(id int, packageID, reason, agentID, nickname string) *ent.UpdateExclusion {
	e := &ent.UpdateExclusion{ID: id, PackageID: packageID, PackageName: "Package " + packageID, Reason: reason}
	e.Edges.Owner = &ent.Agent{ID: agentID, Nickname: nickname}
	return e
}

// TestExclusionCandidates checks the computers an edited rule can be added to
func TestExclusionCandidates(t *testing.T) {
	owner := &ent.Agent{ID: "agent-1", Nickname: "PC 1"}
	other := &ent.Agent{ID: "agent-2", Nickname: "PC 2"}
	covered := &ent.Agent{ID: "agent-3", Nickname: "PC 3"}

	rule := computerRule(1, "pkg", "why", "agent-1", "PC 1")
	ruleOfOtherPkg := computerRule(2, "other", "", "agent-3", "PC 3")
	ruleOfSamePkg := computerRule(3, "pkg", "", "agent-3", "PC 3")

	orgRule := computerRule(4, "pkg", "", "agent-9", "PC 9")
	orgRule.Edges.Owner = nil
	orgRule.Edges.Tenant = &ent.Tenant{ID: 7}
	everyoneRule := &ent.UpdateExclusion{ID: 5, PackageID: "pkg", PackageName: "All"}

	agents := []*ent.Agent{owner, other, covered}

	// A computer rule can be added to the computers of the organization that
	// don't ignore the package yet
	candidates := ExclusionCandidates(rule, agents, []*ent.UpdateExclusion{rule, ruleOfOtherPkg})
	if len(candidates) != 2 || candidates[0].ID != "agent-2" || candidates[1].ID != "agent-3" {
		t.Errorf("unexpected candidates: %v", candidates)
	}

	// The computers that already ignore the same package are not candidates
	candidates = ExclusionCandidates(rule, agents, []*ent.UpdateExclusion{rule, ruleOfSamePkg})
	if len(candidates) != 1 || candidates[0].ID != "agent-2" {
		t.Errorf("unexpected candidates with an existing rule: %v", candidates)
	}

	// An organization or everyone rule of the same package covers every
	// computer already
	if c := ExclusionCandidates(rule, agents, []*ent.UpdateExclusion{rule, orgRule}); c != nil {
		t.Errorf("an organization rule covers every computer: %v", c)
	}
	if c := ExclusionCandidates(rule, agents, []*ent.UpdateExclusion{rule, everyoneRule}); c != nil {
		t.Errorf("an everyone rule covers every computer: %v", c)
	}

	// A rule that is not a computer rule is never extended
	if c := ExclusionCandidates(orgRule, agents, []*ent.UpdateExclusion{orgRule}); c != nil {
		t.Errorf("an organization rule is extended: %v", c)
	}
	if c := ExclusionCandidates(everyoneRule, agents, []*ent.UpdateExclusion{everyoneRule}); c != nil {
		t.Errorf("an everyone rule is extended: %v", c)
	}
}

// TestCanManageExclusion checks which rules the current view may edit or remove
func TestCanManageExclusion(t *testing.T) {
	orgView := &partials.CommonInfo{TenantID: "7"}
	globalView := &partials.CommonInfo{TenantID: "-1"}

	rule := computerRule(1, "pkg", "", "agent-1", "PC 1")
	orgRule := &ent.UpdateExclusion{ID: 2, PackageID: "org", PackageName: "Org"}
	orgRule.Edges.Tenant = &ent.Tenant{ID: 7}
	everyoneRule := &ent.UpdateExclusion{ID: 3, PackageID: "all", PackageName: "All"}

	if !canManageExclusion(rule, orgView) {
		t.Error("an organization view manages its computers' rules")
	}
	if !canManageExclusion(orgRule, orgView) {
		t.Error("an organization view manages its own rules")
	}
	if canManageExclusion(everyoneRule, orgView) {
		t.Error("an organization view manages an everyone rule")
	}
	if !canManageExclusion(everyoneRule, globalView) {
		t.Error("the console's global view manages the everyone rules")
	}
}

// TestUpdateExclusionEditFormRender renders the edit dialog of a computer rule
func TestUpdateExclusionEditFormRender(t *testing.T) {
	if err := ctxi18n.LoadWithDefault(locales.Content, "en"); err != nil {
		t.Fatalf("could not load the locale bundles: %v", err)
	}
	ctx, err := ctxi18n.WithLocale(context.Background(), "en")
	if err != nil {
		t.Fatalf("could not use the en locale: %v", err)
	}

	rule := computerRule(1, "pkg", "why", "agent-1", "PC 1")
	candidates := []*ent.Agent{{ID: "agent-2", Nickname: "PC 2"}}

	var buf bytes.Buffer
	if err := UpdateExclusionEditForm(rule, candidates, &partials.CommonInfo{TenantID: "7", SiteID: "-1"}).Render(ctx, &buf); err != nil {
		t.Fatalf("could not render the edit dialog: %v", err)
	}
	html := buf.String()

	wants := []string{
		`id="update-exclusion-edit-modal"`,
		// The fetched dialog opens itself
		`on load call UIkit.modal(#update-exclusion-edit-modal).show()`,
		`hx-post="/tenant/7/deploy/updateexclusions/1/edit"`,
		`name="reason"`,
		// The limit matches the varchar(255) columns of the schema
		`maxlength="255"`,
		`value="why"`,
		`name="agentIds"`,
		`<option value="agent-2">PC 2</option>`,
	}
	for _, w := range wants {
		if !strings.Contains(html, w) {
			t.Errorf("the edit dialog is missing %s", w)
		}
	}
	if strings.Contains(html, "!(MISSING") {
		t.Error("a translation key is missing")
	}

	// The console's global view posts to its own route mount
	buf.Reset()
	everyoneRule := &ent.UpdateExclusion{ID: 4, PackageID: "all", PackageName: "All"}
	if err := UpdateExclusionEditForm(everyoneRule, nil, &partials.CommonInfo{TenantID: "-1", SiteID: "-1", IsAdmin: true}).Render(ctx, &buf); err != nil {
		t.Fatalf("could not render the edit dialog: %v", err)
	}
	if !strings.Contains(buf.String(), `hx-post="/admin/updateexclusions/4/edit"`) {
		t.Error("the global view edit doesn't post to the admin route")
	}
	if strings.Contains(buf.String(), `name="agentIds"`) {
		t.Error("an everyone rule is extended to computers")
	}

	// Without candidates the dialog shows a note instead of the select
	buf.Reset()
	if err := UpdateExclusionEditForm(rule, nil, &partials.CommonInfo{TenantID: "7", SiteID: "-1"}).Render(ctx, &buf); err != nil {
		t.Fatalf("could not render the edit dialog: %v", err)
	}
	if strings.Contains(buf.String(), `name="agentIds"`) {
		t.Error("the edit dialog has a computer select without candidates")
	}
}

// TestUpdateExclusionEditFormEscaping checks that hostile free text can't inject
// markup through the edit dialog
func TestUpdateExclusionEditFormEscaping(t *testing.T) {
	if err := ctxi18n.LoadWithDefault(locales.Content, "en"); err != nil {
		t.Fatalf("could not load the locale bundles: %v", err)
	}
	ctx, err := ctxi18n.WithLocale(context.Background(), "en")
	if err != nil {
		t.Fatalf("could not use the en locale: %v", err)
	}

	rule := computerRule(1, "pkg", `"><script>alert(1)</script>`, "agent-1", "PC 1")
	candidates := []*ent.Agent{{ID: `"><img onerror=alert(2) src=x>`, Nickname: `<script>alert(3)</script>`}}

	var buf bytes.Buffer
	if err := UpdateExclusionEditForm(rule, candidates, &partials.CommonInfo{TenantID: "7", SiteID: "-1"}).Render(ctx, &buf); err != nil {
		t.Fatalf("could not render the edit dialog: %v", err)
	}
	html := buf.String()

	// templ escapes the attribute values and the element text
	if strings.Contains(html, "<script>alert(1)") || strings.Contains(html, "<script>alert(3)") || strings.Contains(html, "<img onerror") {
		t.Error("the dialog renders hostile free text unescaped")
	}
	if !strings.Contains(html, `value="&#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;`) {
		t.Error("the reason is not escaped in the input value")
	}
}
