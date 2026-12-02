# Ignore software updates of single packages

Related to open-uem/openuem-console#498 (feature request: bulk software updates), builds on the bulk software updates PR.

## Summary

Packages whose updates OpenUEM should not deploy can be ignored, per computer, per organization, or globally:

| Where | What |
|---|---|
| Computer > Deploy > **Software updates** | Every package row gets an **Ignore** action: a dialog picks the scope (this computer, this organization or everyone) and an optional reason |
| Ignored rows | Stay listed, greyed out, unchecked and disabled, with an *Ignored* badge showing the scope and the reason in its tooltip, and a **Stop ignoring** action |
| Deploy > **Ignored updates** | New tab listing every rule of the organization (and the global rules and its computers' rules) with scope, reason, creation date and a remove action |
| Deploy > Ignored updates > **Edit** | Every rule gets an edit action: its dialog is fetched on demand (the page doesn't embed a computer list per rule) and changes the reason (an empty reason clears the note) and, for a computer's rule, adds the same rule to more computers of the organization with a searchable multi-select. New rules for other computers get the edited reason. Rules of the current view only, like the remove action |
| Update runs | Ignored packages are not updated by *Update selected*, *Update all*, scheduled update tasks, or queued runs for offline computers |
| Dashboard | The *updates needed* counts ignore the excluded packages |

Decisions taken:

- **Global rules are managed in the console's global view:** an organization can't delete an exclusion or library package that applies to every organization (`/admin/updateexclusions`), and un-ignore only removes the computer's and its organization's rules. Free-text reasons and usernames are HTML-escaped before they reach UIkit tooltips (which render titles as HTML).
- **OpenUEM-side exclusion, not `winget pin`.** The rules live in the database, are visible and editable in the console, apply to winget, flatpak and Homebrew rows alike, and the scopes (computer/organization/everyone) are just edges. `winget pin` would only work on Windows, would have to be fanned out to every machine (including future ones) for the wider scopes, and its state would be invisible to the console. Pinning the packages on the machines remains a possible later extension: the exclusion list is the natural source to drive it.
- **Un-ignore on a computer removes every rule that applies there** (its own, its organization's and everyone's), with a confirm dialog. The Deploy > Ignored updates tab manages single rules.
- A run where every selected package is ignored is refused with a message instead of silently doing nothing.

## How it works

- **ent:** new `UpdateExclusion` entity (branch `update-exclusions` of devilAPI/ent): `package_id`, `package_name`, `source`, `reason`, `created_at`/`updated_at`, with an optional `owner` (agent) edge and an optional `tenant` edge. No edge = the rule applies to every organization, like the global settings.
- **nats:** `UpdatePackagesRequest` carries `IgnoredPackageIDs` (branch `ignore-package-updates`).
- **console:** model functions in `internal/models/update_exclusions.go`; handlers and routes for ignore/un-ignore (`/computers/:uuid/deploy/updates/{ignore,unignore}`) and the `/deploy/updateexclusions` page; the per-computer table greys ignored rows out and the update requests carry the ignored ids; the dashboard's `RefreshAvailableUpdates` subtracts them. The confirmation of an ignore/un-ignore swaps only the affected row out of band (htmx `hx-swap-oob`, the row inside a `<template>` because the HTML fragment parser drops a bare `<tr>`), it doesn't ask the agent for its updates again: the modal closes right away and the row changes in under half a second.
- **agent:** skips ignored packages when it enumerates the available updates itself, filters them defensively from explicit requests, and refuses a run where every selected package is ignored.

## Testing

- [x] Tested on the VM lab (2026-11-30): all scopes, badges, tooltips, un-ignore semantics, the global view delete, an XSS payload reason, and an update run where the agent itself skipped the ignored packages ("1 updated, 0 failed of 1 packages")
- [x] Automated: the exclusion model functions are tested against a database (scopes, idempotency, the rules an agent and a view see, un-ignore with and without the global view, reason update and clear, adding a rule to more computers); the ignored badge picks the most specific rule; the queued update requests are refused without a run (malformed, too old, ignored-only, already running); all 7 locales load and every key resolves (the test fails on missing keys); the agent suites pass with the race detector
- [x] Automated: the agent keeps its Windows log across service restarts (append with rotation) and logs when it finds an update run that was interrupted by an agent restart, with its start time and progress
- [ ] Console: ignore a package on a computer page in each scope, verify the badge, the reason tooltip, the greyed row and the disabled checkbox; un-ignore removes the rules; the Deploy > Ignored updates tab lists and removes rules
- [ ] Console: edit a rule in the Deploy > Ignored updates tab: change the reason, clear it, and add a computer's rule to more computers (the new rules show up as separate *This computer* rules with the edited reason; a reason bound to 255 characters; the edit dialog opens by fetching it on demand; rules that apply to every organization are only editable in the console's global view)
- [ ] Update selected / Update all don't update ignored packages (check the agent's run report)
- [ ] The dashboard's *updates needed* counts exclude ignored packages
- [ ] All 7 locales render (a `locales_test.go` now checks that every new key is translated)
- [x] Adversarial production-readiness review (independent reviewer agent, 2026-12-01): **PASS - production ready** after console commit `2fd5b5d`, which made the edit dialog a fetch-on-demand partial (the page had embedded one dialog per rule, each with an `<option>` per computer of the organization) and lowered the free-text limits to the schema's varchar(255). Routes, authz (every new route behind `IsAuthenticated`, tenant/site checks server-side), escaping (templ auto-escaping plus `html.EscapeString` into UIkit tooltips), the agent's skip logic on all three scopes and both update paths, the winget source pinning and the log rotation were all verified.

Accepted, non-blocking findings (reviewer-confirmed):

- ~~Scheduled-event deploys don't set `Repository`~~: **fixed 2026-12-02** (console commit `401620c`, with the computer page's deploys); both are cherry-picked into PR #499 (`06ae98e`) and PR #515 (`18f6292`).
- The winget source token key is derived from the JWT key, so upgrading the console rotates every agent's token: already-registered source URLs 401 until re-registration (the 30-minute job or a manual register self-heals). **Rollout note:** run the library registration after upgrading.
- Queued update requests snapshot `IgnoredPackageIDs` at queue time, so a rule created while a computer is offline applies from its next run, not the queued one.
- The agent's log rotation is checked at startup only: growth within a very long session is unbounded (bounded across restarts).

## Follow-up round (2026-12-02)

A second review round (adversarial reviewers of the console, the agent and the deployment surface) found and fixed, all pushed:

- **Console:** the `Repository` field of a deploy action was only set by Deploy → Install with selected agents; the computer page's install/update/uninstall and the scheduled deploys pin the console's winget repository now (`0e2c52f`, `401620c`). The library fixes of the feature branches (global view `854987e`/`d8a8fd6`, security hardening `d0d9cbc`) and the repository fixes are cherry-picked into the two console PR branches.
- **Agent:** installs, uninstalls and profile tasks take the package manager lock now, like the updates do, so a deploy can't run winget concurrently with a bulk update run (`4f2a97d`).
- **Install scripts:** dnf systems versionlock the agent package (no silent revert by `dnf upgrade`), the certificate keys are chmod 600 after the certs container runs (they were world-readable), IPv6 server addresses no longer abort the Windows setup build, a failed Linux agent update restores the previous binary (the service stays up), `agent-builds/<commit>` folders are pruned (`AGENT_BUILDS_KEEP`, default 3), the Windows SSH mode takes the server's install dir as `-ServerDir`, and the health check fails when the console container doesn't come up.
- **Branches:** the superseded `feature/bulk-software-updates` remotes (console, agent) and the merged `remove-task-uploads` (agent) are deleted; the nats one stays (the nats ignore branch doesn't contain it).
- Accepted as-is: the worker falls back to the community winget source when its library query fails (logged, the fallback only affects profile tasks), and `winget_update` profile tasks are accepted but ignored by the worker (inherited from upstream, no fork UI creates them).

## Notes for the PR

- The console and agent branches (`feature/ignore-package-updates` of each fork) sit on top of the bulk software updates branches, so the PRs depend on #499 (console) and open-uem/openuem-agent#216.
- The ent branch must be contributed to open-uem/ent first (the console pins `github.com/devilAPI/ent` with a `replace` until then).
