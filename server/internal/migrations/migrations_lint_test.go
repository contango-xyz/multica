package migrations

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// contangoMigrationStems are fork migrations numbered before upstream claimed
// the same number. They are applied in production by stem, so they keep their
// names (contango, docs/contango/PATCHES.md). Each patch adds its own stems
// here when it brings the migration onto the branch.
var contangoMigrationStems = map[string]bool{
	// Patch 1 (push devices): upstream also uses 564-566.
	"564_push_device":             true,
	"565_push_device_token_index": true,
	"566_push_device_user_index":  true,
	// Patch 9/10 (issue dependencies, now copied to issue_blocker by 779):
	// upstream also uses 593.
	"593_issue_dependency_edge_unique": true,
	// Patch 11 (desktop push): upstream also uses 594.
	"594_push_device_platform_macos": true,
	// Patch 14 (smart inbox signals): upstream also uses 607.
	"607_inbox_signal_key_index": true,
	// Patch 15 (GitHub PR reviews): upstream also uses 608. Upstream has no
	// 609, so 609_github_pull_request_review_unique_index needs no entry.
	"608_github_pull_request_review": true,
	// Patch 22 (autopilot ops jobs): upstream also uses 617 and 618.
	"617_autopilot_job":                  true,
	"618_autopilot_run_job_active_index": true,
	// Patch 27 (wakeup now): upstream also uses 619.
	"619_issue_wakeup_hidden": true,
	// Patch 29 (per-run overrides): upstream also uses 620.
	"620_issue_wakeup_run_override": true,
	// Patch 30 (asks): upstream also uses 621-623.
	"621_issue_ask":                      true,
	"622_issue_ask_comment_unique_index": true,
	"623_issue_ask_issue_created_index":  true,
	// Patch 36 (thread replies): upstream also uses 624.
	"624_comment_targets_parent": true,
	// Patch 38 (availability): upstream also uses 625-627.
	"625_member_availability":            true,
	"626_member_time_off_external_index": true,
	"627_member_time_off_range_index":    true,
	// Patch 48 (role mention groups): upstream also uses 628-630.
	"628_member_group":              true,
	"629_member_group_handle_index": true,
	"630_issue_ask_addressee_group": true,
}

func TestMigrationNumericPrefixesAreUnique(t *testing.T) {
	files := migrationFilesForLint(t, "*.up.sql")

	// Migrations through 128 contain historical duplicate numeric prefixes.
	// From 129 onward, keep the numeric sequence unique so release tooling and
	// operators can identify one schema change unambiguously by its number.
	const firstUniqueMigrationNumber = 129
	stemByNumber := make(map[int]string)
	for _, file := range files {
		stem, _, ok := splitMigrationFilename(filepath.Base(file))
		if !ok || contangoMigrationStems[stem] {
			continue
		}
		prefix, _, ok := strings.Cut(stem, "_")
		if !ok {
			continue
		}
		number, err := strconv.Atoi(prefix)
		if err != nil || number < firstUniqueMigrationNumber {
			continue
		}
		if previous, exists := stemByNumber[number]; exists {
			t.Errorf("migrations %s and %s share numeric prefix %s", previous, stem, prefix)
			continue
		}
		stemByNumber[number] = stem
	}
}

func TestMigrationFilesHaveMatchingDirections(t *testing.T) {
	files := migrationFilesForLint(t, "*.sql")

	directionsByStem := make(map[string]map[string]bool)
	for _, file := range files {
		stem, direction, ok := splitMigrationFilename(filepath.Base(file))
		if !ok {
			continue
		}
		if directionsByStem[stem] == nil {
			directionsByStem[stem] = make(map[string]bool)
		}
		directionsByStem[stem][direction] = true
	}

	for stem, directions := range directionsByStem {
		if !directions["up"] || !directions["down"] {
			t.Errorf("migration %s must have both .up.sql and .down.sql files", stem)
		}
	}
}

func migrationFilesForLint(t *testing.T, pattern string) []string {
	t.Helper()

	dir := realMigrationsDir(t)
	files, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no migration files matched %s in %s", pattern, dir)
	}
	sort.Strings(files)
	return files
}

func realMigrationsDir(t *testing.T) string {
	t.Helper()

	// Relative to the package directory go test runs in; runtime.Caller
	// would return a module path under -trimpath.
	dir, err := filepath.Abs(filepath.Join("..", "..", "migrations"))
	if err != nil {
		t.Fatalf("resolve migrations dir: %v", err)
	}
	return dir
}

func splitMigrationFilename(name string) (stem, direction string, ok bool) {
	for _, candidateDirection := range []string{"up", "down"} {
		suffix := fmt.Sprintf(".%s.sql", candidateDirection)
		if strings.HasSuffix(name, suffix) {
			return strings.TrimSuffix(name, suffix), candidateDirection, true
		}
	}
	return "", "", false
}
