# CLAUDE.md

repobento (`rbo`) bundles local git repositories into shareable workspaces for coding agents: a workspace is a git repo whose `repobento.toml` lists projects by remote, and `rbo sync` points Claude Code and VS Code at each machine's own checkouts. Projects are picked from a local index: `rbo scan` writes a Markdown/JSON project index, and `rbo install` adds a marked block pointing at it to the global instruction files of Claude Code, Codex and Gemini CLI. User-facing behaviour is documented in README.md and its translations README_CN.md (Chinese) and README_JA.md (Japanese); keep all three in sync when commands, flags or output change.

## Commands

```sh
go build ./cmd/rbo                    # binary name is rbo
go test -race ./...                   # always run with -race
go test -cover ./...                  # aim for 80%+ per package
go vet ./... && gofmt -l .            # must be clean
go test ./internal/cli -run TestShow  # single test
```

## Layout

```
cmd/rbo/main.go       entry point; version injected via -ldflags "-X main.version=..."
internal/
  cli/        cobra commands: workspace (init, add, remove, sync, status, clean; top-level), worktree (add, list, remove, prune), index (setup, scan/refresh, list, show, install/uninstall), version
  config/     config.toml: load/validate/encode, overrides (ApplyOverrides)
  scanner/    repo discovery (FindRepos) and setup's home-dir candidates
  extract/    per-repo metadata: summary (Markdown paragraph parsing), stack, git
  render/     Markdown index, grouped entries, projects.json read/write
  install/    marker block upsert/remove, agent target resolution, file ops
  workspace/  shareable workspaces: manifest, remote matching, JSONC text edits, sync/clean
  worktree/   parallel tasks: per-task folders of git worktrees under <workspace>/.worktrees (runs the git binary)
  project/    the Project struct shared by everything
  pathutil/   "~" expand/contract, IsWithin
  fsutil/     atomic writes, .bak backups
  testutil/   fixture copying and fake repo helpers (tests only)
testdata/workspace/   fake projects used by tests
```

Data flow for `scan`: `config.Load` → `scanner.FindRepos` → `extract.All` (worker pool) → `config.ApplyOverrides` → `render.Markdown` + `render.JSON` → `fsutil.WriteAtomic` → refresh any inline install blocks.

## Invariants

- **Offline and read-only toward projects.** Never add network calls or LLM calls. The one exception to read-only is `rbo worktree`, which the user runs explicitly: it adds worktrees and branches to project repositories through the `git` binary, rolls back on failure, inspects a task completely before removing anything, `prune` included (refusing on uncommitted changes, detached commits, in-progress operations, locks and foreign files unless forced), and never deletes branches or other git repositories, fetches or clones. Extraction reads only the specific files it needs (READMEs, agent docs, manifests, `.git` metadata) and must never read `.env`, keys or other secrets. Remote URLs are passed through `sanitizeRemote` to strip credentials.
- **Extraction is best-effort.** A missing or unreadable file leaves a field empty; it never fails the scan. Errors that matter (bad config, unwritable output) are returned with context (`fmt.Errorf("...: %w", err)`).
- **Install is idempotent and exactly reversible.** `install.Upsert` followed by `install.Remove` must return the original bytes (see `TestRemoveRestoresOriginal`). Unchanged content means no write and no `.bak`. Files with malformed markers are never modified. Symlinks are written through, never replaced.
- **Workspace sync edits only what it owns.** The marked blocks in `CLAUDE.local.md` and `.codex/config.toml` (TOML text, so the block sits at the top and uses a dotted key), its own `additionalDirectories` / `includeDirectories` entries in `.claude/settings.local.json` and `.gemini/settings.json` (tracked in `.claude/repobento-sync.json`), the generated `.repobento/local.md`, and the `folders` value of the `.code-workspace` file. Shared instructions live in `AGENTS.md`; the scaffolded `CLAUDE.md` and `GEMINI.md` only import it. JSONC files are edited as text through `internal/workspace/jsonc.go` so comments survive; unparseable files are never modified. `Sync` then `Clean` must restore the user's files (see `TestSyncCleanRestoresUserFiles`). Workspace commands never clone or fetch.
- **Generated output is English** and stays compact (at most three lines per project in the index).
- **Minimal dependencies.** Only cobra and BurntSushi/toml. Prefer the standard library; git data is read directly from `.git`, and the `git` binary is only a fallback for packed objects (and required by `internal/worktree`).
- **Immutability.** Functions return new values rather than mutating their inputs (e.g. `ApplyOverrides` copies projects and tags).

## Testing conventions

- Table-driven tests with the standard `testing` package; no assertion libraries.
- Git won't track `.git` directories, so fixtures in `testdata/` use `dotgit/`. Use `testutil.CopyFixture(t, "workspace")`, which copies into a temp dir and renames `dotgit` → `.git`. Tests that need real git (worktrees) use `testutil.GitRepo`, which isolates git from the developer's config. Directories that global gitignores often exclude (`node_modules`, `build`, …) are created at test time with `testutil.MakeRepo`, not committed.
- CLI tests run in a fake home: `setupHome` sets `HOME` and clears `CLAUDE_CONFIG_DIR` / `CODEX_HOME`. Tests must never touch the real home directory or real agent files.
- Test files are named after the feature or command they cover (`install_test.go`, `show_test.go`). Do not name files, tests or comments after internal milestones or planning docs.

## CI and releases

- `.github/workflows/ci.yml` runs on pushes to main and on PRs: `go mod tidy -diff`, gofmt, vet, staticcheck and `go test -race` on Linux with Go 1.25.x (the go.mod minimum) and stable, and on macOS with stable only (macOS runners queue for a long time). Keep `go.mod`'s `go` line and the matrix in sync.
- Pushing a `v*` tag runs `.github/workflows/release.yml`: CI first, then GoReleaser (`.goreleaser.yaml`) builds `rbo` for darwin/linux × amd64/arm64 (plus deb/rpm/apk packages through `nfpms`), publishes the GitHub release and pushes the cask to `goodspb/homebrew-tap` (secret `HOMEBREW_TAP_TOKEN`).
- Homebrew distribution uses `homebrew_casks` (GoReleaser's `brews` is deprecated). Binaries are unsigned, so the cask strips the macOS quarantine attribute in a post-install step.
- Validate config changes locally with `goreleaser check` and `goreleaser release --snapshot --clean` (output goes to the git-ignored `dist/`).

## Extending

- **New stack:** add detection in `internal/extract/stack.go` (and a manifest describer in `summary.go` if it has a description field), plus a case in `TestStack`.
- **New agent:** add a constant to `install.Agents`, a resolver in `internal/install/targets.go` (check the agent's current docs for its global file and env overrides), a flag in `cli/install.go`, and tests in `targets_test.go`. Update the README table.
