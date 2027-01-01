package mgit

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

const usage = `mgit - a tiny git-like CLI backed by the GitHub Git Data API.

Auth: $MGIT_TOKEN or $GITHUB_TOKEN as a Bearer token; otherwise a
stored GitHub PAT via Muse's credential surrogate, when running
inside Muse. No local .git directory: clone/pull/push work
against a .mgit.json metadata file recording the base commit and
the blob SHA of every file.

Commands:
  mgit clone OWNER/REPO [DIR] [--branch B]
  mgit init  OWNER/REPO [DIR] [--branch B]     # attach an existing/empty dir
  mgit status [DIR]
  mgit diff  [DIR]                             # unified diff vs base commit
  mgit branch [DIR|OWNER/REPO]                 # list remote branches
  mgit push  [DIR] -m "message" [--branch B]   # default: branch in .mgit.json
  mgit pull  [DIR] [--force]
  mgit log   OWNER/REPO [--branch B] [-n N]
  mgit create OWNER/REPO [--private|--public] [--description X]
  mgit pr create OWNER/REPO --title T --head B [--base main]
                 [--body TEXT | --body-file F]
                 [--reviewer USER]   # "mgit pr" alone also creates
  mgit pr list   OWNER/REPO [--state open|closed|all]
  mgit pr review OWNER/REPO#N --reviewer USER [--reviewer USER2]
  mgit pr merge  OWNER/REPO#N [--squash|--rebase]
  mgit pr view   OWNER/REPO#N
  mgit pr comment OWNER/REPO#N --body TEXT [--body-file F]
  mgit pr close  OWNER/REPO#N
  mgit issue create OWNER/REPO --title T [--body TEXT | --body-file F]
  mgit issue list   OWNER/REPO [--state open|closed|all]
  mgit issue view   OWNER/REPO#N
  mgit issue comment OWNER/REPO#N --body TEXT [--body-file F]
  mgit issue close|reopen OWNER/REPO#N
  mgit release create OWNER/REPO TAG [--name X]
                 [--notes TEXT | --notes-file F]
                 [--prerelease] [--draft]   # "mgit release" alone also creates
  mgit release list OWNER/REPO [--limit N]
  mgit repo list OWNER [--limit N]          # user or org, newest first
  mgit repo view OWNER/REPO
  mgit actions list OWNER/REPO [--limit N] [--branch B] [--status S]
  mgit tag list OWNER/REPO [--limit N]
  mgit whoami                               # authenticated GitHub user
  mgit completion bash|zsh|fish|powershell  # shell completion script
  mgit plugin list                          # discovered mgit-* plugins
  mgit api   METHOD PATH [JSON_FILE]
  mgit config                               # show effective config
  mgit --version

Unknown commands fall through to plugins: an executable named
mgit-<command> in $MGIT_PLUGIN_DIR (~/.config/mgit/plugins) or on
$PATH runs with the remaining args, git-style. Built-ins win.

Every command accepts --json for one structured JSON object on
stdout (errors as {"error": ...} on stderr); --no-json overrides a
"json": true config default. Config: $MGIT_CONFIG or
~/.config/mgit/config.json (author_name, author_email,
default_branch, json, ignore_dirs/files/suffixes, signing_key).
push SSH-signs its commit when a signing key is available
($MGIT_SIGNING_KEY, config signing_key,
~/.ssh/miyune_signing_ed25519, ~/.ssh/id_ed25519);
MGIT_SIGNING_KEY=off disables. "mgit config" shows the effective
signing_key.
`

// args is a tiny flag parser: positional args and --flag value /
// --flag=value / boolean flags may be interleaved, like argparse.
type args struct {
	pos   []string
	flags map[string]string
	bools map[string]bool
}

func parseArgs(argv []string, valueFlags, boolFlags []string) *args {
	a, err := parseArgsE(argv, valueFlags, boolFlags)
	if err != nil {
		fatal("%v", err)
	}
	return a
}

func parseArgsE(argv []string, valueFlags, boolFlags []string) (*args, error) {
	a := &args{flags: map[string]string{}, bools: map[string]bool{}}
	isValue := map[string]bool{}
	for _, f := range valueFlags {
		isValue[f] = true
	}
	isBool := map[string]bool{"json": true, "no-json": true}
	for _, f := range boolFlags {
		isBool[f] = true
	}
	// --json/--no-json: the last one on the command line wins, so
	// record each occurrence in order and apply it at the end (only
	// on success, so a parse error leaves jsonOut untouched).
	var jsonOverride *bool
	for i := 0; i < len(argv); i++ {
		tok := argv[i]
		if tok == "--" {
			a.pos = append(a.pos, argv[i+1:]...)
			break
		}
		if strings.HasPrefix(tok, "-") && tok != "-" {
			name := strings.TrimLeft(tok, "-")
			value := ""
			hasValue := false
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				value = name[eq+1:]
				name = name[:eq]
				hasValue = true
			}
			switch {
			case isBool[name]:
				if hasValue {
					v, err := strconv.ParseBool(value)
					if err != nil {
						return nil, fmt.Errorf("flag --%s: invalid boolean %q", name, value)
					}
					a.bools[name] = v
				} else {
					a.bools[name] = true
				}
				if name == "json" || name == "no-json" {
					v := a.bools[name]
					if name == "no-json" {
						v = !v
					}
					jsonOverride = &v
				}
			case isValue[name]:
				if !hasValue {
					i++
					if i >= len(argv) {
						return nil, fmt.Errorf("flag --%s needs a value", name)
					}
					// A flag-like next token is a forgotten value,
					// not the value: "--branch --json" used to take
					// "--json" as the branch name and query the API
					// for it. Values starting with "-" still work
					// via the = form ("--branch=--json"), and a
					// lone "-" or "-5" is not flag-like.
					if looksLikeFlag(argv[i]) {
						return nil, fmt.Errorf("flag --%s needs a value, got %q (use --%s=%s for a value starting with -)",
							name, argv[i], name, argv[i])
					}
					value = argv[i]
				}
				// A repeated value flag would silently discard
				// the first value ("--branch a --branch b"
				// pushed to b); reject it like other cases of
				// two sources for one value. --reviewer is the
				// one repeatable flag and never reaches here.
				if _, seen := a.flags[name]; seen {
					return nil, fmt.Errorf("flag --%s given more than once", name)
				}
				a.flags[name] = value
			default:
				return nil, fmt.Errorf("unknown flag: %s", tok)
			}
			continue
		}
		a.pos = append(a.pos, tok)
	}
	if jsonOverride != nil {
		jsonOut = *jsonOverride
	}
	return a, nil
}

// checkConflicts rejects mutually exclusive boolean flags that are
// both set, instead of silently letting one win.
func checkConflicts(a *args, pairs ...[2]string) error {
	for _, pair := range pairs {
		if a.bools[pair[0]] && a.bools[pair[1]] {
			return fmt.Errorf("--%s and --%s cannot be used together", pair[0], pair[1])
		}
	}
	return nil
}

// pushMessage resolves push's -m / --message aliases. Giving both
// is an error instead of silently letting --message win regardless
// of the order they were typed in.
func pushMessage(a *args) (string, error) {
	if a.flags["m"] != "" && a.flags["message"] != "" {
		return "", fmt.Errorf("-m and --message cannot be used together")
	}
	if a.flags["message"] != "" {
		return a.flags["message"], nil
	}
	return a.flags["m"], nil
}

// checkMaxPos rejects positional arguments beyond the ones a
// command takes, instead of silently ignoring them: a mistyped
// second directory on push/status would otherwise act on the first
// and report success.
func checkMaxPos(a *args, max int) error {
	if len(a.pos) > max {
		return fmt.Errorf("unexpected argument: %q", a.pos[max])
	}
	return nil
}

// parseArgsMax is parseArgs plus a positional-argument limit.
func parseArgsMax(argv []string, valueFlags, boolFlags []string, maxPos int) *args {
	a := parseArgs(argv, valueFlags, boolFlags)
	if err := checkMaxPos(a, maxPos); err != nil {
		fatal("%v", err)
	}
	return a
}

// stripLeadingJSONFlags consumes --json/--no-json flags that precede
// the command, in the same forms parseArgsE accepts after it
// (--json, --json=false, ...), with the last one winning. It returns
// the remaining argv; jsonOut is only updated on success, so an
// invalid boolean leaves it untouched.
func stripLeadingJSONFlags(argv []string) ([]string, error) {
	var override *bool
	for len(argv) > 0 {
		name, value, hasValue := argv[0], "", false
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			value, name, hasValue = name[eq+1:], name[:eq], true
		}
		if name != "--json" && name != "--no-json" {
			break
		}
		v := true
		if hasValue {
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				return nil, fmt.Errorf("flag %s: invalid boolean %q", name, value)
			}
			v = parsed
		}
		if name == "--no-json" {
			v = !v
		}
		override = &v
		argv = argv[1:]
	}
	if override != nil {
		jsonOut = *override
	}
	return argv, nil
}

// looksLikeFlag reports whether tok would parse as a flag: a dash
// (or two) followed by a letter. A lone "-", "-5" and "- fix" are
// values, not flags.
func looksLikeFlag(tok string) bool {
	s := strings.TrimPrefix(tok, "-")
	s = strings.TrimPrefix(s, "-")
	if s == tok || s == "" {
		return false
	}
	c := s[0]
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// extractReviewers pulls repeatable --reviewer USER flags (comma-
// separated ok) out of argv, returning them and the remaining args.
// A missing or flag-like value is an error, like other value flags:
// "--reviewer --json" used to request a review from a user literally
// named "--json", and a trailing "--reviewer" surfaced later as a
// misleading "unknown flag". Extraction stops at "--": everything
// after it is positional, so "pr review OWNER/REPO#N -- --reviewer
// alice" is an unexpected-argument error from parseArgsE instead of
// silently requesting a review from alice.
func extractReviewers(argv []string) (reviewers, kept []string, err error) {
	add := func(v string) int {
		n := 0
		for _, name := range strings.Split(v, ",") {
			if name = strings.TrimSpace(name); name != "" {
				reviewers = append(reviewers, name)
				n++
			}
		}
		return n
	}
	for i := 0; i < len(argv); i++ {
		switch {
		case argv[i] == "--":
			kept = append(kept, argv[i:]...)
			return reviewers, kept, nil
		case argv[i] == "--reviewer":
			if i+1 >= len(argv) {
				return nil, nil, fmt.Errorf("flag --reviewer needs a value")
			}
			if looksLikeFlag(argv[i+1]) {
				return nil, nil, fmt.Errorf("flag --reviewer needs a value, got %q", argv[i+1])
			}
			if add(argv[i+1]) == 0 {
				return nil, nil, fmt.Errorf("flag --reviewer needs a non-empty value")
			}
			i++
		case strings.HasPrefix(argv[i], "--reviewer="):
			if add(strings.TrimPrefix(argv[i], "--reviewer=")) == 0 {
				return nil, nil, fmt.Errorf("flag --reviewer needs a non-empty value")
			}
		default:
			kept = append(kept, argv[i])
		}
	}
	return reviewers, kept, nil
}

func (a *args) posOr(i int, fallback string) string {
	if i < len(a.pos) {
		return a.pos[i]
	}
	return fallback
}

func (a *args) requirePos(i int, what string) string {
	if i >= len(a.pos) {
		fmt.Fprint(os.Stderr, usage)
		fatal("missing %s", what)
	}
	return a.pos[i]
}

// Main is the CLI entry point, called by cmd/mgit.
func Main() {
	loadConfig()
	argv := os.Args[1:]
	// --json/--no-json may also precede the command.
	argv, err := stripLeadingJSONFlags(argv)
	if err != nil {
		fatal("%v", err)
	}
	if len(argv) == 0 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	switch argv[0] {
	case "--version", "-version", "version":
		// Trailing --json/--no-json still apply; anything else is
		// rejected instead of silently ignored.
		parseArgsMax(argv[1:], nil, nil, 0)
		if !emit(map[string]any{"name": "mgit", "version": version}) {
			fmt.Printf("mgit %s\n", version)
		}
		return
	case "-h", "--help", "help":
		parseArgsMax(argv[1:], nil, nil, 0)
		fmt.Print(usage)
		return
	}
	cmd, rest := argv[0], argv[1:]
	switch cmd {
	case "clone":
		a := parseArgsMax(rest, []string{"branch"}, nil, 2)
		cmdClone(a.requirePos(0, "OWNER/REPO"), a.posOr(1, ""), a.flags["branch"])
	case "init":
		a := parseArgsMax(rest, []string{"branch"}, nil, 2)
		cmdInit(a.requirePos(0, "OWNER/REPO"), a.posOr(1, ""), a.flags["branch"])
	case "status":
		a := parseArgsMax(rest, nil, nil, 1)
		cmdStatus(a.posOr(0, ""))
	case "diff":
		a := parseArgsMax(rest, nil, nil, 1)
		cmdDiff(a.posOr(0, ""))
	case "branch":
		a := parseArgsMax(rest, nil, nil, 1)
		cmdBranch(a.posOr(0, ""))
	case "push":
		a := parseArgsMax(rest, []string{"m", "message", "branch"}, nil, 1)
		msg, err := pushMessage(a)
		if err != nil {
			fatal("%v", err)
		}
		if msg == "" {
			fatal("push needs -m \"message\"")
		}
		cmdPush(a.posOr(0, ""), msg, a.flags["branch"])
	case "pull":
		a := parseArgsMax(rest, nil, []string{"force"}, 1)
		cmdPull(a.posOr(0, ""), a.bools["force"])
	case "log":
		a := parseArgsMax(rest, []string{"branch", "n"}, nil, 1)
		n := 10
		if v := a.flags["n"]; v != "" {
			parsed, err := parsePositiveInt(v, "-n")
			if err != nil {
				fatal("%v", err)
			}
			n = parsed
		}
		cmdLog(a.requirePos(0, "OWNER/REPO"), a.flags["branch"], n)
	case "create":
		a := parseArgsMax(rest, []string{"description"}, []string{"private", "public"}, 1)
		if err := checkConflicts(a, [2]string{"private", "public"}); err != nil {
			fatal("%v", err)
		}
		cmdCreate(a.requirePos(0, "OWNER/REPO"), a.bools["public"], a.flags["description"])
	case "whoami":
		parseArgsMax(rest, nil, nil, 0)
		cmdWhoami()
	case "completion":
		a := parseArgsMax(rest, nil, nil, 1)
		cmdCompletion(a.posOr(0, ""))
	case "plugin":
		if len(rest) == 0 || rest[0] == "list" {
			if len(rest) > 0 {
				rest = rest[1:]
			}
			parseArgsMax(rest, nil, nil, 0)
			cmdPluginList()
			return
		}
		fatal("unknown plugin subcommand: %s (want list)", rest[0])
	case "actions":
		if len(rest) > 0 && rest[0] == "list" {
			rest = rest[1:]
		}
		a := parseArgsMax(rest, []string{"limit", "branch", "status"}, nil, 1)
		limit, err := parseLimit(a.flags["limit"])
		if err != nil {
			fatal("%v", err)
		}
		cmdActionsList(a.requirePos(0, "OWNER/REPO"), limit, a.flags["branch"], a.flags["status"])
	case "tag":
		if len(rest) > 0 && rest[0] == "list" {
			rest = rest[1:]
		}
		a := parseArgsMax(rest, []string{"limit"}, nil, 1)
		limit, err := parseLimit(a.flags["limit"])
		if err != nil {
			fatal("%v", err)
		}
		cmdTagList(a.requirePos(0, "OWNER/REPO"), limit)
	case "pr":
		if len(rest) > 0 {
			switch rest[0] {
			case "list":
				a := parseArgsMax(rest[1:], []string{"state"}, nil, 1)
				cmdPRList(a.requirePos(0, "OWNER/REPO"), a.flags["state"])
				return
			case "view":
				a := parseArgsMax(rest[1:], nil, nil, 1)
				cmdPRView(a.requirePos(0, "OWNER/REPO#N"))
				return
			case "comment":
				a := parseArgsMax(rest[1:], []string{"body", "body-file"}, nil, 1)
				cmdComment("pr", a.requirePos(0, "OWNER/REPO#N"),
					mustBody(a.flags["body"], a.flags["body-file"]))
				return
			case "close":
				a := parseArgsMax(rest[1:], nil, nil, 1)
				cmdPRClose(a.requirePos(0, "OWNER/REPO#N"))
				return
			case "review":
				reviewers, kept, err := extractReviewers(rest[1:])
				if err != nil {
					fatal("%v", err)
				}
				a := parseArgsMax(kept, nil, nil, 1)
				cmdPRReview(a.requirePos(0, "OWNER/REPO#N"), reviewers)
				return
			case "merge":
				a := parseArgsMax(rest[1:], nil, []string{"squash", "rebase"}, 1)
				if err := checkConflicts(a, [2]string{"squash", "rebase"}); err != nil {
					fatal("%v", err)
				}
				method := "merge"
				if a.bools["squash"] {
					method = "squash"
				} else if a.bools["rebase"] {
					method = "rebase"
				}
				cmdPRMerge(a.requirePos(0, "OWNER/REPO#N"), method)
				return
			case "create":
				rest = rest[1:]
			}
		}
		reviewers, kept, err := extractReviewers(rest)
		if err != nil {
			fatal("%v", err)
		}
		a := parseArgsMax(kept, []string{"title", "head", "base", "body", "body-file"}, nil, 1)
		if a.flags["title"] == "" || a.flags["head"] == "" {
			fatal("pr create needs --title T --head B")
		}
		base := a.flags["base"]
		if base == "" {
			base = configDefaultBranch()
		}
		cmdPR(a.requirePos(0, "OWNER/REPO"), a.flags["title"], a.flags["head"], base,
			mustBody(a.flags["body"], a.flags["body-file"]), reviewers)
	case "issue":
		if len(rest) > 0 {
			switch rest[0] {
			case "list":
				a := parseArgsMax(rest[1:], []string{"state"}, nil, 1)
				cmdIssueList(a.requirePos(0, "OWNER/REPO"), a.flags["state"])
				return
			case "view":
				a := parseArgsMax(rest[1:], nil, nil, 1)
				cmdIssueView(a.requirePos(0, "OWNER/REPO#N"))
				return
			case "comment":
				a := parseArgsMax(rest[1:], []string{"body", "body-file"}, nil, 1)
				cmdComment("issue", a.requirePos(0, "OWNER/REPO#N"),
					mustBody(a.flags["body"], a.flags["body-file"]))
				return
			case "close":
				a := parseArgsMax(rest[1:], nil, nil, 1)
				cmdIssueSetState(a.requirePos(0, "OWNER/REPO#N"), "closed")
				return
			case "reopen":
				a := parseArgsMax(rest[1:], nil, nil, 1)
				cmdIssueSetState(a.requirePos(0, "OWNER/REPO#N"), "open")
				return
			case "create":
				rest = rest[1:]
			}
		}
		a := parseArgsMax(rest, []string{"title", "body", "body-file"}, nil, 1)
		if a.flags["title"] == "" {
			fatal("issue create needs --title T")
		}
		cmdIssue(a.requirePos(0, "OWNER/REPO"), a.flags["title"],
			mustBody(a.flags["body"], a.flags["body-file"]))
	case "release":
		if len(rest) > 0 && rest[0] == "list" {
			a := parseArgsMax(rest[1:], []string{"limit"}, nil, 1)
			limit, err := parseLimit(a.flags["limit"])
			if err != nil {
				fatal("%v", err)
			}
			cmdReleaseList(a.requirePos(0, "OWNER/REPO"), limit)
			return
		}
		if len(rest) > 0 && rest[0] == "create" {
			rest = rest[1:]
		}
		a := parseArgsMax(rest, []string{"name", "notes", "notes-file"}, []string{"prerelease", "draft"}, 2)
		cmdReleaseCreate(a.requirePos(0, "OWNER/REPO"), a.requirePos(1, "TAG"),
			a.flags["name"], mustInlineOrFile(a.flags["notes"], a.flags["notes-file"], "notes", "notes-file"),
			a.bools["prerelease"], a.bools["draft"])
	case "repo":
		if len(rest) > 0 && rest[0] == "view" {
			a := parseArgsMax(rest[1:], nil, nil, 1)
			cmdRepoView(a.requirePos(0, "OWNER/REPO"))
			return
		}
		if len(rest) > 0 && rest[0] == "list" {
			rest = rest[1:]
		}
		a := parseArgsMax(rest, []string{"limit"}, nil, 1)
		limit, err := parseLimit(a.flags["limit"])
		if err != nil {
			fatal("%v", err)
		}
		cmdRepoList(a.requirePos(0, "OWNER"), limit)
	case "config":
		parseArgsMax(rest, nil, nil, 0)
		cmdConfig()
	case "api":
		a := parseArgsMax(rest, nil, nil, 3)
		cmdAPI(a.requirePos(0, "METHOD"), a.requirePos(1, "PATH"), a.posOr(2, ""))
	default:
		// Git-style external subcommand: mgit-<cmd> plugin.
		if runPlugin(cmd, rest) {
			return
		}
		fmt.Fprint(os.Stderr, usage)
		fatal("unknown command: %s", cmd)
	}
}
