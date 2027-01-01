package mgit

import (
	"reflect"
	"testing"
)

func TestParseRepoSpec(t *testing.T) {
	ok := map[string][2]string{
		"zakonet/mgit":   {"zakonet", "mgit"},
		"/zakonet/mgit/": {"zakonet", "mgit"},
		"a/b.c-d_e":      {"a", "b.c-d_e"},
	}
	for spec, want := range ok {
		owner, repo, err := parseRepoSpec(spec)
		if err != nil || owner != want[0] || repo != want[1] {
			t.Errorf("parseRepoSpec(%q) = %q,%q,%v want %q,%q", spec, owner, repo, err, want[0], want[1])
		}
	}
	for _, spec := range []string{"", "mgit", "a/b/c", "a/", "/b", "/"} {
		if _, _, err := parseRepoSpec(spec); err == nil {
			t.Errorf("parseRepoSpec(%q): want error", spec)
		}
	}
}

func TestParseNumberedSpec(t *testing.T) {
	owner, repo, n, err := parseNumberedSpec("zakonet/mgit#42")
	if err != nil || owner != "zakonet" || repo != "mgit" || n != 42 {
		t.Errorf("got %q,%q,%d,%v", owner, repo, n, err)
	}
	for _, spec := range []string{
		"zakonet/mgit", "zakonet/mgit#", "zakonet/mgit#0",
		"zakonet/mgit#-1", "zakonet/mgit#x", "mgit#1", "a/b/c#1", "#1",
	} {
		if _, _, _, err := parseNumberedSpec(spec); err == nil {
			t.Errorf("parseNumberedSpec(%q): want error", spec)
		}
	}
}

func TestNormalizeState(t *testing.T) {
	for in, want := range map[string]string{
		"": "open", "open": "open", "closed": "closed", "all": "all",
	} {
		got, err := normalizeState(in)
		if err != nil || got != want {
			t.Errorf("normalizeState(%q) = %q,%v want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"merged", "OPEN", "draft"} {
		if _, err := normalizeState(in); err == nil {
			t.Errorf("normalizeState(%q): want error", in)
		}
	}
}

func TestParseArgsInterleaved(t *testing.T) {
	a, err := parseArgsE(
		[]string{"zakonet/mgit", "--title", "hi there", "--head=feat", "--base", "main"},
		[]string{"title", "head", "base"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.pos, []string{"zakonet/mgit"}) {
		t.Errorf("pos = %q", a.pos)
	}
	if a.flags["title"] != "hi there" || a.flags["head"] != "feat" || a.flags["base"] != "main" {
		t.Errorf("flags = %v", a.flags)
	}
}

func TestParseArgsBoolsAndShortFlags(t *testing.T) {
	a, err := parseArgsE([]string{"-m", "msg", "--force", "dir"},
		[]string{"m"}, []string{"force"})
	if err != nil {
		t.Fatal(err)
	}
	if a.flags["m"] != "msg" || !a.bools["force"] ||
		!reflect.DeepEqual(a.pos, []string{"dir"}) {
		t.Errorf("got pos=%q flags=%v bools=%v", a.pos, a.flags, a.bools)
	}
}

func TestParseArgsDoubleDashAndLoneDash(t *testing.T) {
	a, err := parseArgsE([]string{"--", "--not-a-flag", "-"},
		[]string{"title"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.pos, []string{"--not-a-flag", "-"}) {
		t.Errorf("pos = %q", a.pos)
	}
}

func TestParseArgsErrors(t *testing.T) {
	if _, err := parseArgsE([]string{"--nope", "x"}, []string{"title"}, nil); err == nil {
		t.Error("unknown flag: want error")
	}
	if _, err := parseArgsE([]string{"--title"}, []string{"title"}, nil); err == nil {
		t.Error("missing value: want error")
	}
	if _, err := parseArgsE([]string{"--force"}, nil, nil); err == nil {
		t.Error("bool not declared: want error")
	}
}

func TestParseArgsPosOr(t *testing.T) {
	a, err := parseArgsE([]string{"only"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.posOr(0, "fallback") != "only" || a.posOr(1, "fallback") != "fallback" {
		t.Error("posOr mismatch")
	}
}

func TestExtractReviewers(t *testing.T) {
	reviewers, kept, err := extractReviewers([]string{
		"zakonet/mgit", "--title", "T",
		"--reviewer", "alice,bob", "--reviewer=carol", "--reviewer", " dave ,",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reviewers, []string{"alice", "bob", "carol", "dave"}) {
		t.Errorf("reviewers = %q", reviewers)
	}
	if !reflect.DeepEqual(kept, []string{"zakonet/mgit", "--title", "T"}) {
		t.Errorf("kept = %q", kept)
	}
	reviewers, kept, err = extractReviewers([]string{"zakonet/mgit#1"})
	if err != nil || len(reviewers) != 0 || !reflect.DeepEqual(kept, []string{"zakonet/mgit#1"}) {
		t.Errorf("no reviewers: got %q / %q / %v", reviewers, kept, err)
	}
	// "--" ends flag parsing: a --reviewer after it is a positional
	// argument for parseArgsE to reject, not a reviewer to request.
	// Reviewers before the "--" are still extracted.
	reviewers, kept, err = extractReviewers([]string{
		"zakonet/mgit#1", "--reviewer", "alice", "--", "--reviewer", "bob",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reviewers, []string{"alice"}) {
		t.Errorf("reviewers after -- = %q, want [alice]", reviewers)
	}
	if !reflect.DeepEqual(kept, []string{"zakonet/mgit#1", "--", "--reviewer", "bob"}) {
		t.Errorf("kept after -- = %q", kept)
	}
	if a, err := parseArgsE(kept, nil, nil); err != nil {
		t.Fatal(err)
	} else if err := checkMaxPos(a, 1); err == nil {
		t.Error("positional --reviewer after --: want unexpected-argument error")
	}
	// A missing, flag-like or empty value is an error instead of
	// requesting a review from "--json" or silently dropping it.
	for _, argv := range [][]string{
		{"zakonet/mgit#1", "--reviewer"},
		{"zakonet/mgit#1", "--reviewer", "--json"},
		{"zakonet/mgit#1", "--reviewer="},
		{"zakonet/mgit#1", "--reviewer", ","},
	} {
		if _, _, err := extractReviewers(argv); err == nil {
			t.Errorf("extractReviewers(%q): want error", argv)
		}
	}
}

func TestParseArgsValueFlagDoesNotSwallowFlag(t *testing.T) {
	// "--branch --json" used to take "--json" as the branch name.
	for _, argv := range [][]string{
		{"--branch", "--json"},
		{"--title", "--head", "feat"},
		{"-m", "--branch", "feat"},
	} {
		if _, err := parseArgsE(argv, []string{"branch", "title", "head", "m"}, nil); err == nil {
			t.Errorf("parseArgsE(%q): want error", argv)
		}
	}
	// The = form still allows a value starting with "-", and a
	// lone "-", "-5" or "- fix" is a value, not a flag.
	a, err := parseArgsE([]string{"--branch=--json", "-m", "- fix", "--n", "-5", "--body", "-"},
		[]string{"branch", "m", "n", "body"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.flags["branch"] != "--json" || a.flags["m"] != "- fix" ||
		a.flags["n"] != "-5" || a.flags["body"] != "-" {
		t.Errorf("flags = %v", a.flags)
	}
}

func TestParseArgsDuplicateValueFlag(t *testing.T) {
	// A repeated value flag used to silently discard the first
	// value; it is an error now, in either form and even when
	// both values are the same.
	for _, argv := range [][]string{
		{"--branch", "a", "--branch", "b"},
		{"--branch=a", "--branch", "b"},
		{"--branch", "main", "--branch=main"},
		{"-m", "a", "-m", "b"},
		{"--title", "A", "--head", "feat", "--title", "B"},
	} {
		if _, err := parseArgsE(argv, []string{"branch", "m", "title", "head"}, nil); err == nil {
			t.Errorf("parseArgsE(%q): want duplicate-flag error", argv)
		}
	}
	// Distinct value flags, and --json/--no-json (last one wins),
	// are unaffected.
	jsonOut = false
	a, err := parseArgsE([]string{"--branch", "a", "--title", "T", "--json", "--no-json"},
		[]string{"branch", "title"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.flags["branch"] != "a" || a.flags["title"] != "T" || jsonOut {
		t.Errorf("flags = %v, jsonOut = %v", a.flags, jsonOut)
	}
}

func TestFormatNumber(t *testing.T) {
	if formatNumber(float64(42)) != "42" || formatNumber(float64(0)) != "0" {
		t.Error("formatNumber mismatch")
	}
}

func TestFormatPRLine(t *testing.T) {
	pr := map[string]any{
		"number": float64(7), "state": "open", "title": "Add thing",
		"user": map[string]any{"login": "alice"},
		"head": map[string]any{"label": "alice:feat"},
		"base": map[string]any{"ref": "main"},
	}
	want := "#7    open   Add thing  (alice:feat -> main, by alice)"
	if got := formatPRLine(pr); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFormatIssueLine(t *testing.T) {
	issue := map[string]any{
		"number": float64(3), "state": "closed", "title": "Bug",
		"user": map[string]any{"login": "bob"},
		"labels": []any{
			map[string]any{"name": "bug"},
			map[string]any{"name": "p1"},
		},
	}
	want := "#3    closed Bug  (by bob)  [bug, p1]"
	if got := formatIssueLine(issue); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	delete(issue, "labels")
	want = "#3    closed Bug  (by bob)"
	if got := formatIssueLine(issue); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestIsPullRequest(t *testing.T) {
	if isPullRequest(map[string]any{"number": float64(1)}) {
		t.Error("plain issue misdetected as PR")
	}
	if !isPullRequest(map[string]any{"pull_request": map[string]any{"url": "x"}}) {
		t.Error("PR entry not detected")
	}
}

func TestParseArgsBoolValues(t *testing.T) {
	a, err := parseArgsE([]string{"--force=false", "--draft=true", "dir"},
		nil, []string{"force", "draft"})
	if err != nil {
		t.Fatal(err)
	}
	if a.bools["force"] || !a.bools["draft"] {
		t.Errorf("bools = %v, want force=false draft=true", a.bools)
	}
	if _, err := parseArgsE([]string{"--force=maybe"}, nil, []string{"force"}); err == nil {
		t.Error("--force=maybe: want error")
	}
	// --json=false must not enable JSON output.
	jsonOut = false
	if _, err := parseArgsE([]string{"--json=false"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if jsonOut {
		t.Error("--json=false enabled jsonOut")
	}
	if _, err := parseArgsE([]string{"--json"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if !jsonOut {
		t.Error("--json did not enable jsonOut")
	}
	// When both appear, the last one wins.
	for _, tc := range []struct {
		argv []string
		want bool
	}{
		{[]string{"--no-json", "--json"}, true},
		{[]string{"--json", "--no-json"}, false},
		{[]string{"--no-json=false", "--json=false"}, false},
		{[]string{"--json=false", "--no-json=false"}, true},
	} {
		jsonOut = !tc.want
		if _, err := parseArgsE(tc.argv, nil, nil); err != nil {
			t.Fatal(err)
		}
		if jsonOut != tc.want {
			t.Errorf("parseArgsE(%q): jsonOut = %v, want %v", tc.argv, jsonOut, tc.want)
		}
	}
	jsonOut = false
}

func TestCheckConflicts(t *testing.T) {
	a, err := parseArgsE([]string{"--private", "--public"}, nil,
		[]string{"private", "public"})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkConflicts(a, [2]string{"private", "public"}); err == nil {
		t.Error("--private --public: want conflict error")
	}
	a, err = parseArgsE([]string{"--private"}, nil, []string{"private", "public"})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkConflicts(a, [2]string{"private", "public"}); err != nil {
		t.Errorf("single flag: unexpected error %v", err)
	}
	// An explicitly disabled flag does not conflict.
	a, err = parseArgsE([]string{"--squash", "--rebase=false"}, nil,
		[]string{"squash", "rebase"})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkConflicts(a, [2]string{"squash", "rebase"}); err != nil {
		t.Errorf("--rebase=false: unexpected error %v", err)
	}
}

func TestCheckMaxPos(t *testing.T) {
	a, err := parseArgsE([]string{"dir", "--force"}, nil, []string{"force"})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkMaxPos(a, 1); err != nil {
		t.Errorf("at limit: unexpected error %v", err)
	}
	if err := checkMaxPos(a, 0); err == nil {
		t.Error("over limit: want error")
	}
	// The first extra argument is named, so a mistyped second
	// directory is visible instead of silently ignored.
	a, err = parseArgsE([]string{"dir1", "dir2", "dir3"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = checkMaxPos(a, 1)
	if err == nil || err.Error() != `unexpected argument: "dir2"` {
		t.Errorf("got %v, want unexpected argument dir2", err)
	}
	// Flags after the extra positional do not hide it.
	a, err = parseArgsE([]string{"owner/repo", "extra", "--branch", "feat"},
		[]string{"branch"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkMaxPos(a, 1); err == nil {
		t.Error("extra before flags: want error")
	}
}

func TestParsePositiveInt(t *testing.T) {
	if n, err := parsePositiveInt("5", "-n"); err != nil || n != 5 {
		t.Errorf("got %d,%v want 5,nil", n, err)
	}
	for _, in := range []string{"0", "-1", "x", ""} {
		if _, err := parsePositiveInt(in, "-n"); err == nil {
			t.Errorf("parsePositiveInt(%q): want error", in)
		}
	}
}

func TestStripLeadingJSONFlags(t *testing.T) {
	for _, tc := range []struct {
		argv []string
		rest []string
		want bool
	}{
		{[]string{"status"}, []string{"status"}, false},
		{[]string{"--json", "status"}, []string{"status"}, true},
		{[]string{"--json=true", "status"}, []string{"status"}, true},
		{[]string{"--json=false", "status"}, []string{"status"}, false},
		{[]string{"--no-json=false", "status"}, []string{"status"}, true},
		// The last leading flag wins, as after the command.
		{[]string{"--json", "--no-json", "status"}, []string{"status"}, false},
		{[]string{"--no-json", "--json=true", "status"}, []string{"status"}, true},
		// Flags after the command are left for parseArgsE.
		{[]string{"status", "--json"}, []string{"status", "--json"}, false},
		{[]string{"--json"}, []string{}, true},
	} {
		jsonOut = false // config default; untouched without a leading flag
		rest, err := stripLeadingJSONFlags(tc.argv)
		if err != nil {
			t.Errorf("stripLeadingJSONFlags(%q): %v", tc.argv, err)
			continue
		}
		if !reflect.DeepEqual(rest, tc.rest) || jsonOut != tc.want {
			t.Errorf("stripLeadingJSONFlags(%q) = %q, jsonOut=%v; want %q, %v",
				tc.argv, rest, jsonOut, tc.rest, tc.want)
		}
	}
	// An invalid boolean is an error and leaves jsonOut untouched.
	jsonOut = true
	if _, err := stripLeadingJSONFlags([]string{"--json=maybe", "status"}); err == nil {
		t.Error("--json=maybe: want error")
	}
	if !jsonOut {
		t.Error("--json=maybe changed jsonOut")
	}
	jsonOut = false
}

func TestPushMessage(t *testing.T) {
	for _, tc := range []struct {
		argv []string
		want string
	}{
		{[]string{"-m", "short"}, "short"},
		{[]string{"--message", "long"}, "long"},
		{[]string{"--message=long"}, "long"},
		{[]string{}, ""},
	} {
		a, err := parseArgsE(tc.argv, []string{"m", "message"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := pushMessage(a); err != nil || got != tc.want {
			t.Errorf("pushMessage(%q) = %q, %v; want %q", tc.argv, got, err, tc.want)
		}
	}
	// Both aliases given, in either order: an error, not silently
	// letting --message win.
	for _, argv := range [][]string{
		{"-m", "short", "--message", "long"},
		{"--message", "long", "-m", "short"},
	} {
		a, err := parseArgsE(argv, []string{"m", "message"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pushMessage(a); err == nil {
			t.Errorf("pushMessage(%q): want conflict error", argv)
		}
	}
}
