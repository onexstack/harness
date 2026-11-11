package review

import (
	"context"
	"strings"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/cmd/convention"
)

func TestParseReviewResult_Pass(t *testing.T) {
	out := "some chat text before\n<harness-review>\n{\"pass\":true,\"findings\":[]}\n</harness-review>\ntrailing text"
	res, err := ParseReviewResult(out, false)
	if err != nil {
		t.Fatalf("ParseReviewResult: %v", err)
	}
	if !res.Pass {
		t.Error("Pass should be true for empty findings")
	}
	if len(res.Findings) != 0 {
		t.Errorf("Findings = %d, want 0", len(res.Findings))
	}
}

func TestParseReviewResult_MandatoryFindingFails(t *testing.T) {
	out := "<harness-review>\n{\"pass\":false,\"findings\":[{\"level\":\"mandatory\",\"convention\":\"logging\",\"rule\":\"r\",\"file\":\"a.go\",\"line\":3,\"message\":\"m\"}]}\n</harness-review>"
	res, err := ParseReviewResult(out, false)
	if err != nil {
		t.Fatalf("ParseReviewResult: %v", err)
	}
	if res.Pass {
		t.Error("Pass should be false when a mandatory finding is present")
	}
	if len(res.Findings) != 1 {
		t.Fatalf("Findings = %d, want 1", len(res.Findings))
	}
	f := res.Findings[0]
	if f.Level != "mandatory" || f.Convention != "logging" || f.File != "a.go" || f.Line != 3 {
		t.Errorf("unexpected finding: %+v", f)
	}
}

func TestParseReviewResult_RecommendedOnlyPasses(t *testing.T) {
	// Three-level contract: a recommended/reference-only payload does not block.
	out := "<harness-review>{\"pass\":true,\"findings\":[{\"level\":\"recommended\",\"convention\":\"misc\",\"message\":\"x\"}]}</harness-review>"
	res, err := ParseReviewResult(out, false)
	if err != nil {
		t.Fatalf("ParseReviewResult: %v", err)
	}
	if !res.Pass {
		t.Error("Pass should be true when only recommended findings exist")
	}
}

func TestParseReviewResult_ForcePassNormalized(t *testing.T) {
	// A malformed agent payload claiming pass while listing a mandatory finding
	// must be normalized to pass=false.
	out := "<harness-review>{\"pass\":true,\"findings\":[{\"level\":\"mandatory\",\"convention\":\"misc\",\"message\":\"x\"}]}</harness-review>"
	res, err := ParseReviewResult(out, false)
	if err != nil {
		t.Fatalf("ParseReviewResult: %v", err)
	}
	if res.Pass {
		t.Error("Pass should be normalized to false when a mandatory finding exists")
	}
}

func TestParseReviewResult_EnforceAllLevels_RecommendedBlocks(t *testing.T) {
	// With enforceAll, a recommended-only payload blocks completion.
	out := "<harness-review>{\"pass\":true,\"findings\":[{\"level\":\"recommended\",\"convention\":\"misc\",\"message\":\"x\"}]}</harness-review>"
	res, err := ParseReviewResult(out, true)
	if err != nil {
		t.Fatalf("ParseReviewResult: %v", err)
	}
	if res.Pass {
		t.Error("Pass should be false when enforceAll is set and a recommended finding exists")
	}
}

func TestParseReviewResult_EnforceAllLevels_ReferenceBlocks(t *testing.T) {
	out := "<harness-review>{\"pass\":true,\"findings\":[{\"level\":\"reference\",\"convention\":\"misc\",\"message\":\"x\"}]}</harness-review>"
	res, err := ParseReviewResult(out, true)
	if err != nil {
		t.Fatalf("ParseReviewResult: %v", err)
	}
	if res.Pass {
		t.Error("Pass should be false when enforceAll is set and a reference finding exists")
	}
}

func TestParseReviewResult_MissingMarkers(t *testing.T) {
	if _, err := ParseReviewResult("no markers here", false); err == nil {
		t.Error("expected error for missing markers")
	}
}

func TestChangedFilesFromDiff(t *testing.T) {
	diff := `diff --git a/internal/foo/bar.go b/internal/foo/bar.go
index 0000000..1111111 100644
--- a/internal/foo/bar.go
+++ b/internal/foo/bar.go
@@ -1,3 +1,3 @@
 func main() {}
diff --git a/deleted.go b/deleted.go
deleted file mode 100644
--- a/deleted.go
+++ /dev/null
@@ -1,0 +0,0 @@
-// gone
diff --git a/path/with space/svc.go b/path/with space/svc.go
--- a/path/with space/svc.go
+++ b/path/with space/svc.go
@@ -1 +1 @@
-// old
+// new
`

	got := ChangedFilesFromDiff(diff)
	want := []string{"internal/foo/bar.go", "path/with space/svc.go"}
	if len(got) != len(want) {
		t.Fatalf("ChangedFilesFromDiff = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ChangedFilesFromDiff[%d] = %q, want %q (all=%v)", i, got[i], want[i], got)
		}
	}
}

func TestFilterConventions_NilFilesReturnsAll(t *testing.T) {
	all := testCatalog()
	got := FilterConventions(all, nil)
	if len(got) != len(all) {
		t.Fatalf("nil files should return full catalog: got %d, want %d", len(got), len(all))
	}
}

func TestFilterConventions_PrunesConditionalAndExcluded(t *testing.T) {
	all := testCatalog()
	got := FilterConventions(all, []string{"internal/handler/user.go"})
	uses := useSet(got)

	// Generic conventions survive.
	if !uses["logging"] {
		t.Error("generic convention logging should be kept")
	}
	// Conditional conventions without a matching file are pruned.
	for _, pruned := range []string{"database", "grpc", "testify"} {
		if uses[pruned] {
			t.Errorf("conditional convention %q should be pruned for non-matching files", pruned)
		}
	}
	// Excluded conventions are always pruned.
	if uses["commit"] {
		t.Error("excluded convention commit should always be pruned")
	}
}

func TestFilterConventions_KeepsConditionalOnMatch(t *testing.T) {
	all := testCatalog()
	got := FilterConventions(all, []string{"internal/store/user.go"})
	uses := useSet(got)
	if !uses["database"] {
		t.Error("database convention should be kept when a /store/ file changes")
	}
	if uses["grpc"] {
		t.Error("grpc convention should still be pruned when no grpc file changes")
	}
}

func TestBuildPrompt_DiffScope(t *testing.T) {
	convs := []convention.Convention{{Use: "logging", Title: "Logging"}}
	p := BuildPrompt(Options{Scope: ScopeDiff, StoryID: "US-001"}, []string{"internal/foo/bar.go"}, convs)

	// Defaults to mandatory-only reporting.
	if !strings.Contains(p, "Report ONLY") {
		t.Error("prompt should default to reporting only mandatory violations")
	}
	if strings.Contains(p, "ALL three levels") {
		t.Error("prompt should NOT ask for all three levels by default")
	}
	// Lists only the given conventions and changed files.
	if !strings.Contains(p, "`logging` — Logging") {
		t.Error("prompt should list the given convention")
	}
	if strings.Contains(p, "`grpc`") {
		t.Error("prompt should not list conventions it was not given")
	}
	if !strings.Contains(p, "internal/foo/bar.go") {
		t.Error("prompt should list the changed file")
	}
	if !strings.Contains(p, "Read tool") {
		t.Error("diff scope should instruct reading full file content via the Read tool")
	}
}

func TestBuildPrompt_AllLevels(t *testing.T) {
	convs := []convention.Convention{{Use: "logging", Title: "Logging"}}
	p := BuildPrompt(Options{Scope: ScopeDiff, AllLevels: true}, []string{"internal/foo/bar.go"}, convs)

	if !strings.Contains(p, "ALL three levels") {
		t.Error("prompt should ask for all three levels when AllLevels is set")
	}
	if !strings.Contains(p, "recommended\", \"reference") {
		t.Error("prompt should accept recommended/reference levels when AllLevels is set")
	}
}

func TestBuildPrompt_EnforceAllLevels(t *testing.T) {
	convs := []convention.Convention{{Use: "logging", Title: "Logging"}}
	p := BuildPrompt(Options{Scope: ScopeDiff, EnforceAllLevels: true}, []string{"internal/foo/bar.go"}, convs)

	if !strings.Contains(p, "ALL three levels") {
		t.Error("prompt should ask for all three levels when EnforceAllLevels is set")
	}
	if !strings.Contains(p, "ALL block completion") {
		t.Error("prompt should state all levels block when EnforceAllLevels is set")
	}
	if strings.Contains(p, "do not block") {
		t.Error("prompt should NOT say recommended/reference do not block when EnforceAllLevels is set")
	}
	if !strings.Contains(p, "no findings at ANY level") {
		t.Error("prompt should require no findings at any level for pass when EnforceAllLevels is set")
	}
}

func TestBuildPrompt_RepoScope(t *testing.T) {
	convs := []convention.Convention{{Use: "logging", Title: "Logging"}}
	p := BuildPrompt(Options{Scope: ScopeRepo}, nil, convs)

	if !strings.Contains(p, "entire repository") {
		t.Error("repo scope should instruct a whole-repository review")
	}
	if strings.Contains(p, "Changed Files") {
		t.Error("repo scope should not list changed files")
	}
}

func TestResolveTarget_DiffScopeUsesDiffVerbatim(t *testing.T) {
	diff := `diff --git a/aaa/foo.go b/aaa/foo.go
--- a/aaa/foo.go
+++ b/aaa/foo.go
@@ -1 +1 @@
-x
+y
`
	// The diff is already restricted by the git pathspec upstream; resolveTarget
	// uses it verbatim and no longer filters by Options.Paths.
	opts := Options{Scope: ScopeDiff, Diff: diff, Paths: []string{"./aaa"}}
	changed, _ := resolveTarget(opts)
	if len(changed) != 1 || changed[0] != "aaa/foo.go" {
		t.Fatalf("resolveTarget changed = %v, want [aaa/foo.go]", changed)
	}
}

func TestBuildPrompt_RepoScopeWithPaths(t *testing.T) {
	convs := []convention.Convention{{Use: "logging", Title: "Logging"}}
	p := BuildPrompt(Options{Scope: ScopeRepo, Paths: []string{"./aaa", "./bbb"}}, nil, convs)

	if !strings.Contains(p, "./aaa") || !strings.Contains(p, "./bbb") {
		t.Error("repo scope with paths should list the directories")
	}
	if strings.Contains(p, "entire repository (all files)") {
		t.Error("repo scope with paths should not claim the entire repository")
	}
	if strings.Contains(p, "Changed Files") {
		t.Error("repo scope should not list changed files")
	}
}

func TestResolveTarget_RepoScopeIgnoresPaths(t *testing.T) {
	opts := Options{Scope: ScopeRepo, Paths: []string{"./aaa"}}
	changed, conventions := resolveTarget(opts)
	if changed != nil {
		t.Fatalf("repo scope changed = %v, want nil", changed)
	}
	if len(conventions) == 0 {
		t.Fatal("repo scope should return the full convention catalog")
	}
}

func TestRun_EmptyDiffShortCircuit(t *testing.T) {
	res, err := Run(context.Background(), ".", Options{Scope: ScopeDiff, Diff: ""})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.Pass {
		t.Error("empty diff should short-circuit pass")
	}
	if len(res.Findings) != 0 {
		t.Errorf("Findings = %d, want 0", len(res.Findings))
	}
}

func TestRun_EmptyDiffEmitsProgress(t *testing.T) {
	var events []ProgressEvent
	opts := Options{
		Scope: ScopeDiff,
		Diff:  "",
		Progress: func(evt ProgressEvent) {
			events = append(events, evt)
		},
	}

	res, err := Run(context.Background(), ".", opts)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.Pass {
		t.Error("empty diff should pass")
	}

	// No agent spawn: the short-circuit path still emits a resolving event
	// (0 files) followed by a done event.
	if len(events) != 2 {
		t.Fatalf("events = %d, want 2 (%+v)", len(events), events)
	}
	if events[0].Phase != PhaseResolving || events[0].Files != 0 {
		t.Errorf("events[0] = %+v, want PhaseResolving with Files=0", events[0])
	}
	if events[1].Phase != PhaseDone || !events[1].Pass {
		t.Errorf("events[1] = %+v, want PhaseDone Pass=true", events[1])
	}
}

func TestBuildFixPrompt_StoryRef(t *testing.T) {
	findings := []ReviewFinding{
		{Level: "mandatory", Convention: "logging", Rule: "English", File: "a.go", Line: 3, Message: "m"},
	}
	p := BuildFixPrompt("US-001 — Foo", findings)
	if !strings.Contains(p, "US-001 — Foo") {
		t.Error("fix prompt should include the story ref")
	}
	if !strings.Contains(p, "[mandatory][logging]") {
		t.Error("fix prompt should list findings")
	}
	if !strings.Contains(p, "a.go:3") {
		t.Error("fix prompt should include file:line")
	}
}

func TestBuildFixPrompt_NoStoryRef(t *testing.T) {
	findings := []ReviewFinding{{Level: "recommended", Convention: "misc", Message: "x"}}
	p := BuildFixPrompt("", findings)
	if strings.Contains(p, "### Story") {
		t.Error("fix prompt should omit the Story section when storyRef is empty")
	}
	if !strings.Contains(p, "[recommended][misc]") {
		t.Error("fix prompt should list findings")
	}
}

func testCatalog() []convention.Convention {
	return []convention.Convention{
		{Use: "logging", Title: "Logging Conventions"},
		{Use: "database", Title: "Database Conventions"},
		{Use: "grpc", Title: "gRPC Conventions"},
		{Use: "testify", Title: "Testify Conventions"},
		{Use: "commit", Title: "Commit Conventions"},
	}
}

func useSet(convs []convention.Convention) map[string]bool {
	m := make(map[string]bool, len(convs))
	for _, c := range convs {
		m[c.Use] = true
	}
	return m
}

func TestProgressEvent_StepLabel(t *testing.T) {
	cases := []struct {
		name string
		evt  ProgressEvent
		want string
	}{
		{"resolving", ProgressEvent{Phase: PhaseResolving, Files: 2, Conventions: 3}, "Analyzing changes — 2 files · 3 conventions"},
		{"reviewing once", ProgressEvent{Phase: PhaseReviewing}, "Reviewing code"},
		{"reviewing round", ProgressEvent{Phase: PhaseReviewing, Round: 1, MaxRounds: 3}, "Reviewing code (round 1/3)"},
		{"fixing", ProgressEvent{Phase: PhaseFixing, Round: 1, MaxRounds: 3, Findings: 2}, "Fixing 2 finding(s) (round 1/3)"},
		{"done", ProgressEvent{Phase: PhaseDone}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.evt.StepLabel(); got != tc.want {
				t.Errorf("StepLabel() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCountMandatory(t *testing.T) {
	findings := []ReviewFinding{
		{Level: "mandatory"},
		{Level: "mandatory"},
		{Level: "recommended"},
		{Level: "reference"},
	}
	if got := CountMandatory(findings); got != 2 {
		t.Errorf("CountMandatory() = %d, want 2", got)
	}
}

// The stream-json answer-reconstruction tests that used to live here now cover
// agentcli.FinalText, which is the one implementation left: see
// TestFinalTextPrefersResultEvent in pkg/agentcli/codec_test.go.
