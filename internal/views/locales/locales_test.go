package locales

import (
	"context"
	"strings"
	"testing"

	ctxi18n "github.com/invopop/ctxi18n"
	"github.com/invopop/ctxi18n/i18n"
)

// TestBundlesLoad checks that every locale file parses and that the keys the
// update exclusions feature uses are translated in all of them
func TestBundlesLoad(t *testing.T) {
	if err := ctxi18n.LoadWithDefault(Content, "en"); err != nil {
		t.Fatalf("could not load the locale bundles: %v", err)
	}

	keys := []string{
		"package_updates.ignore",
		"package_updates.ignore_title",
		"package_updates.ignore_description",
		"package_updates.ignore_scope",
		"package_updates.ignore_scope_computer",
		"package_updates.ignore_scope_organization",
		"package_updates.ignore_scope_everyone",
		"package_updates.ignore_reason",
		"package_updates.ignore_reason_placeholder",
		"package_updates.ignore_confirm",
		"package_updates.ignored_badge",
		"package_updates.ignored_no_reason",
		"package_updates.ignored",
		"package_updates.unignore",
		"package_updates.unignore_confirm",
		"package_updates.unignored",
		"package_updates.unignored_global",
		"package_updates.no_empty_id",
		"package_updates.input_too_long",
		"package_updates.invalid_scope",
		"package_updates.could_not_ignore",
		"package_updates.could_not_unignore",
		"updateexclusions.tab",
		"updateexclusions.title",
		"updateexclusions.description",
		"updateexclusions.scope",
		"updateexclusions.computer",
		"updateexclusions.created",
		"updateexclusions.remove",
		"updateexclusions.confirm_remove",
		"updateexclusions.empty",
		"updateexclusions.could_not_list",
		"updateexclusions.could_not_delete",
		"updateexclusions.global_only",
		"updateexclusions.not_found",
		"updateexclusions.edit",
		"updateexclusions.edit_title",
		"updateexclusions.edit_description",
		"updateexclusions.add_to_computers",
		"updateexclusions.add_to_computers_description",
		"updateexclusions.select_computers",
		"updateexclusions.no_more_computers",
		"updateexclusions.edit_confirm",
		"updateexclusions.edited",
		"updateexclusions.edited_added",
		"updateexclusions.could_not_edit",
		"updateexclusions.could_not_add",
		"updateexclusions.computer_not_allowed",
		"library.no_tenant",
		"library.invalid_scope",
		"library.global_only",
	}

	for _, locale := range []string{"en", "de", "es", "ca", "fr", "pt", "no"} {
		ctx, err := ctxi18n.WithLocale(context.Background(), locale)
		if err != nil {
			t.Fatalf("could not use the %s locale: %v", locale, err)
		}
		for _, key := range keys {
			// A missing key is rendered as "!(MISSING: key)", it isn't empty
			// nor the key itself
			if translation := i18n.T(ctx, key); translation == "" || translation == key || strings.HasPrefix(translation, "!(MISSING") {
				t.Errorf("%s is not translated in %s", key, locale)
			}
		}
	}
}
