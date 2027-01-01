# Changelog

## Unreleased

- Fix: `--reviewer` after `--` is no longer extracted as a
  reviewer — `pr review OWNER/REPO#N -- --reviewer alice`
  previously requested a review from alice even though everything
  after `--` is positional; it is now an "unexpected argument"
  error, like other commands. Reviewers before `--` still work.
- Fix: repeating a value flag is now an error
  (`flag --branch given more than once`) instead of silently
  discarding the first value — `push --branch a --branch b`
  previously pushed to `b`, and `-m a -m b` / `--title A --title B`
  likewise kept only the last. `--reviewer` stays repeatable, and
  `--json`/`--no-json` still let the last one win.
- Fix: mode-only changes are now tracked. `.mgit.json` records each
  file's git mode, so `chmod +x script.sh` shows as modified in
  `status`/`diff` and pushes (previously clean, silently dropped),
  a remote mode-only change is applied by `pull` (including
  clearing the executable bit on 100755 -> 100644), and
  `pull --force` restores a locally flipped executable bit.
  Checkouts written by older versions have no recorded modes and
  behave as before until the next push/pull/clone records them.

- Fix: a value flag no longer swallows the next flag as its value —
  `log --branch --json` previously queried the API for a branch
  literally named `--json` (and lost JSON output), and
  `pr review --reviewer --json` requested a review from a user
  named `--json`. Both are now a "needs a value" error; a value
  starting with `-` still works via the `=` form
  (`--branch=--json`), and `-`, `-5` and `- fix` remain plain
  values. A trailing or empty `--reviewer` is likewise an error
  instead of a misleading "unknown flag" or a silent no-op.
- Feature: `pr create` and `issue create` accept inline `--body TEXT`
  (previously only `--body-file`, unlike the comment commands), and
  `release create` accepts inline `--notes TEXT` alongside
  `--notes-file`. Giving both the inline text and the file is an
  error instead of silently discarding one.

- Fix: `log --branch` now URL-escapes the branch name — branches
  containing `#`, `&` or `+` (all legal, e.g. `fix#123`,
  `release+hotfix`) previously truncated the `sha` query
  parameter, injected extra parameters, or decoded as a space,
  silently showing another branch's history or failing.
- Fix: giving both sources for one value is now an error instead
  of silently discarding one — `pr comment` / `issue comment` with
  both `--body` and `--body-file` previously posted the file and
  ignored the inline text, and `push` with both `-m` and
  `--message` always used `--message` regardless of order.
- Fix: `--json`/`--no-json` before the command now accept an
  explicit value (`--json=true`) like they do after it, instead of
  being treated as an unknown command; `--version` and `help` no
  longer silently ignore trailing arguments (`mgit --version extra`
  is an error, `mgit --version --json` prints JSON).
- Fix: extra positional arguments are now an error
  (`unexpected argument: "..."`) instead of being silently
  ignored — `mgit push dir1 dir2 -m x` previously pushed `dir1`
  and reported success, and `mgit status a b` / `mgit whoami extra`
  likewise swallowed the extra word.

## v0.15.0 — 2027-01-01

- Push stability: safe Git Data requests retry transient network and
  server failures, and large pushes checkpoint uploaded blobs and
  completed tree chunks so a failed push can be rerun to resume.
- Pushes pre-check the 100 MB blob limit before writing remotely and
  report progress on stderr for large pushes. `MGIT_TRANSIENT_RETRIES`
  controls transient retries (default 3; 0 disables them).

## v0.14.1 — 2027-01-01

- Fix: boolean flags now honor an explicit value — `--force=false`,
  `--json=false` and friends previously parsed as true. Invalid
  values (`--force=maybe`) are an error.
- Fix: `log -n` rejects zero/negative counts, like `--limit`
  already did; `create --private --public` and
  `pr merge --squash --rebase` are now errors instead of silently
  letting one flag win.
- Docs: `MGIT_API_BASE` (API root override) documented in the
  README and agent skill; `--help` lists both default signing-key
  paths.
- Fix: a leading `~/` in `$MGIT_SIGNING_KEY` / config
  `"signing_key"` now expands to the home directory, as
  `config.example.json` always implied — previously such a path
  silently failed to load and pushes stayed unsigned.
  `mgit config` now also reports the effective `signing_key`
  (resolved path, `off`, or `(none)`), and the README / agent
  skill document signing, rate-limit tuning defaults, and the
  full config field list consistently.

## v0.14.0 — 2026-12-29

- Commit signing: `push` now SSH-signs the commit it creates
  when a signing key is available (`$MGIT_SIGNING_KEY`, config
  `"signing_key"`, or `~/.ssh/miyune_signing_ed25519` /
  `~/.ssh/id_ed25519`; `MGIT_SIGNING_KEY=off` disables).
  Author/committer dates are pinned so the signed bytes match
  the commit object GitHub builds; commits show as Verified and
  satisfy signature-requiring rulesets. Unencrypted ed25519 keys
  only; no key means unsigned, exactly as before.

## v0.13.0 — 2026-12-29

- `.gitignore` support: status, diff, push and pull now honor
  the repo's per-directory `.gitignore` files with git's
  semantics — directory rules (`public/`), wildcards (`*.log`),
  `**` patterns, negation (`!important.log`), nested
  `.gitignore` files scoped to their subtree, root-anchored
  patterns (`/dist`), comments and escapes. Generated output
  no longer needs deleting before a push. Ignored files stay on
  disk, only out of the status/push set; tracked files are
  exempt, so adding a pattern never drops a file the repo
  already has. The global excludes file and `.git/info/exclude`
  are not read. Config `ignore_*` and the built-in ignores keep
  working as before.

## v0.12.0 — 2026-12-28

Secondary-rate-limit hardening, per GitHub's REST API best
practices. Pushing a few hundred files used to fire one
content-generating blob POST per file, 8-way parallel — exactly
what secondary limits (about 80 content-generating requests per
minute, mutative requests spaced at least a second apart) reject.

- Text files (valid UTF-8, up to 1 MiB) now ride inline in tree
  creation (`content` entries, chunked at 8 MiB / 500 entries per
  request), so a 341-file push is a handful of mutative requests
  instead of 341. Binary/large files still upload as blobs,
  deduplicated by content.
- All mutative requests (POST/PATCH/PUT/DELETE) are serialized
  and paced at least 1s apart (`MGIT_MUTATIVE_DELAY_MS`
  overrides).
- Rate-limit responses (403/429) retry following GitHub's
  guidance: honor `retry-after`, else wait until
  `x-ratelimit-reset` when remaining is 0, else wait at least a
  minute with exponential backoff; up to 3 retries
  (`MGIT_RATE_LIMIT_RETRIES` overrides), progress on stderr.
- `MGIT_API_BASE` overrides the API root (Enterprise/tests).

## v0.11.0 — 2026-12-27

- Proper Go package layout: no `.go` files in the repo root.
  `cmd/mgit` is the thin entry point, all logic moved to
  `internal/mgit` (package `mgit`, `Main()` entry). Install path
  is now `go install github.com/zakonet/mgit/cmd/mgit@latest`;
  release binaries are unchanged.

## v0.10.0 — 2026-12-27

Grow-up release: completion, more GitHub surface, plugins.

- Shell completion for bash, zsh, fish, and PowerShell via
  `mgit completion <shell>`, generated from a single command
  registry (static scripts, no runtime callback).
- More GitHub operations: `whoami`, `repo view`,
  `pr view|comment|close`, `issue view|comment|close|reopen`,
  `release list`, `actions list` (workflow runs, `--branch` /
  `--status` filters), and `tag list`. All support `--json`.
- Plugin groundwork, git-style: unknown commands dispatch to an
  `mgit-<command>` executable in `$MGIT_PLUGIN_DIR`
  (`~/.config/mgit/plugins`) or on `$PATH`; args and exit code
  pass through, `MGIT_VERSION`/`MGIT_PLUGIN`/`MGIT_JSON` are set
  in the environment, built-ins can never be shadowed.
  `mgit plugin list` shows discovered plugins.

## v0.9.0 — 2026-12-26

- Split `main.go`/`commands.go` into focused files (api, meta, scan, remote, clone, status, branch, push, pull, log).
- Open-source project files: CONTRIBUTING, CODE_OF_CONDUCT, SECURITY, issue/PR templates.
- README badges; CI now checks gofmt and runs tests with `-race`.

## v0.8.0 — 2026-12-26

Agent-friendly release: structured output, config defaults, and a
bundled agent skill.

- `--json` on every command: exactly one JSON object on stdout,
  errors as `{"error": "..."}` on stderr with non-zero exit.
  `--no-json` overrides a config default. `status`, `diff`,
  `branch`, `log`, `pr/issue/repo list` and all mutating commands
  (clone/init/push/pull/create/pr/issue/release) report structured
  results — file lists, SHAs, numbers, URLs — instead of prose.
- Config file defaults: `$MGIT_CONFIG` or
  `~/.config/mgit/config.json` with `author_name`, `author_email`,
  `default_branch`, `json`, and `ignore_dirs` / `ignore_files` /
  `ignore_suffixes` extending the built-in ignores (mgit does not
  read `.gitignore`, so this is where generated output gets
  excluded). Env vars and flags still win. `mgit config` shows the
  effective configuration; see `config.example.json`.
- Agent skill: `skills/mgit/SKILL.md` documents commands, JSON
  shapes, config, and gotchas for coding agents driving mgit.

## v0.7.0 — 2026-12-26

- Incremental pull via the Compare API, full-tree fallback.

## v0.6.0 — 2026-12-26

- `release create` and `repo list` commands.

## v0.5.0 — 2026-12-26

- `issue list`, `pr create` alias with `--reviewer`, unit tests, CI.
