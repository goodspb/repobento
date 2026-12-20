# Repobento

[![CI](https://img.shields.io/github/actions/workflow/status/goodspb/repobento/ci.yml?branch=main&label=CI)](https://github.com/goodspb/repobento/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/goodspb/repobento)](https://github.com/goodspb/repobento/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/goodspb/repobento)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

**English** · [简体中文](README_CN.md) · [日本語](README_JA.md)

**Mix and match local repositories into shareable workspaces for coding agents.**

Bundle an API, its frontend and the library they share into one workspace. Open it as one Claude Code, Codex or Gemini CLI session, or one VS Code window, commit it, and every teammate gets the same workspace pointed at their own checkouts.

![Alice bundles two repos into a workspace; Bob syncs it to his own checkouts, opens it in VS Code, then runs two tasks at once in worktrees](demo/demo.gif)

## Why

Real work often spans several repositories, and coding agents are set up one repository at a time.

| | Without repobento | With repobento |
|---|---|---|
| **Working across repos** | Add folders by hand in every session, or move the repos into one big folder | `rbo init` bundles any set of local repos where they are; one agent session or editor window sees them all |
| **Parallel tasks** | Copy every repo into a new folder per task (slow, or impossible for large projects), or do one task at a time | `rbo worktree add <task>` puts every repo on the task's branch in git worktrees: one folder and one agent session per task |
| **Sharing the setup** | Absolute paths in `CLAUDE.md`, settings and `.code-workspace` files only work on your machine | The workspace names projects by git remote; `rbo sync` resolves each teammate's own checkouts |
| **Project docs** | Claude Code does not load `CLAUDE.md` from additional directories, so the agent never sees them | The workspace lists every project with its stack, summary and docs, for the agent to read when it needs them |
| **Finding projects** | "Where did I clone that?" | `rbo scan` indexes every local repo, and `rbo install` points Claude Code, Codex and Gemini CLI at the index |

## Highlights

- **Paths never leave your machine.** Projects are referenced by git remote, so the same workspace works wherever each person keeps their code.
- **Nothing is copied or cloned.** The workspace points at your live checkouts; pulls, commits and branch switches show up immediately.
- **Offline, single binary.** No network access, no LLM calls, no runtime to install.
- **Safe edits.** repobento changes only what it owns, keeps your comments and settings byte for byte, and `rbo clean` / `rbo uninstall` restore your files exactly.

## Install

**Homebrew** (macOS and Linux):

```sh
brew install goodspb/tap/repobento
```

**mise**:

```sh
mise use -g github:goodspb/repobento
```

**Linux packages**: `.deb`, `.rpm` and `.apk` packages for amd64 and arm64 are attached to every [GitHub release](https://github.com/goodspb/repobento/releases), for example `sudo dpkg -i repobento_*_amd64.deb`.

**Prebuilt archives** for macOS and Linux (amd64 and arm64) are attached to every [GitHub release](https://github.com/goodspb/repobento/releases). Extract the archive and put `rbo` on your `PATH`.

**From source** (requires Go 1.25 or later):

```sh
go install github.com/goodspb/repobento/cmd/rbo@latest
```

**Windows**: use repobento inside [WSL](https://learn.microsoft.com/windows/wsl/), installed with any of the Linux options above, and run your coding agents there too. Keep your repositories in the WSL file system (for example `~/code`) rather than under `/mnt/c`, which is much slower. Running `code team.code-workspace` from WSL opens the workspace in VS Code through its WSL extension. Native Windows is not supported yet.

The command is `rbo`.

## Quick start

```sh
rbo setup                         # pick the folders that hold your projects
rbo scan                          # index the git repositories in them
mkdir ~/team && cd ~/team
rbo init -p api -p web            # bundle two indexed projects into this workspace
code team.code-workspace          # or: claude
```

Commit the workspace (`repobento.toml`, `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.gitignore`, and any shared settings you add under `.claude/`) and push it. A teammate clones it and runs `rbo sync` to point it at their own checkouts.

## Workspaces

The shared manifest, `repobento.toml`, names each project by its git remote, never by path:

```toml
name = "vocab"

[[project]]
name = "api"
remote = "github.com/acme/vocab-api"

[[project]]
name = "web"
remote = "github.com/acme/vocab-web"
description = "Next.js frontend"   # optional; replaces the indexed summary
```

`rbo sync` matches every project against the local index and writes these machine-local files, which it keeps in `.gitignore`:

| File | Used by | Contents |
|---|---|---|
| `CLAUDE.local.md` | Claude Code | A marked block listing each project's local path, stack, summary and agent docs |
| `.claude/settings.local.json` | Claude Code CLI | The project paths in `permissions.additionalDirectories` |
| `.repobento/local.md` | Codex, Gemini CLI | The same project list, as a file of its own |
| `.codex/config.toml` | Codex | The project paths in `sandbox_workspace_write.writable_roots`, in a marked block |
| `.gemini/settings.json` | Gemini CLI | The project paths in `context.includeDirectories` |
| `<name>.code-workspace` | VS Code | The workspace first, then each project, as folders |

The shared instructions live in `AGENTS.md`, which Codex reads; the `CLAUDE.md` and `GEMINI.md` that `init` creates just import it with `@AGENTS.md`. `AGENTS.md` tells the agent to read `.repobento/local.md` for the project paths, so one committed file serves all three agents. Codex loads a project's `.codex/config.toml` only once you trust the workspace.

Agents do not load the instruction files of the other directories, so the project list tells the agent to read a project's docs before working in it. Nothing is loaded until a project is actually needed.

`init`, `add` and `sync` accept `--scan` to re-scan the configured roots first.

**Matching.** Remotes are compared as `host/path` in lower case, so `git@github.com:Acme/API.git` and `https://github.com/acme/api` are the same project. A project without a remote is matched by name. When a project has several checkouts, or lives somewhere repobento does not scan, pin it in `repobento.local.toml` (not committed):

```toml
[paths]
api = "~/forks/vocab-api"
```

Projects missing from this machine are reported with a `git clone` suggestion. repobento never clones anything itself.

**Editing safely.** `sync` changes only what it owns: the marked blocks in `CLAUDE.local.md` and `.codex/config.toml`, its own entries in `additionalDirectories` and `includeDirectories` (permission rules Claude Code saved in the same file are kept), `.repobento/local.md`, and the `folders` value in the `.code-workspace` file. If your `.codex/config.toml` already sets `sandbox_workspace_write`, `sync` stops and asks you to add the paths yourself. Comments and other settings in these files, including the comments and trailing commas VS Code allows, are left byte for byte. A file repobento cannot parse is reported and left alone.

**Git.** Each project stays an independent repository in its own location. Pulls, commits and branch switches show up in the workspace immediately, because it points at your checkouts and pins no versions. Run `sync` again only when a project moves or the manifest changes.

## Parallel tasks

Working on two features at once across several repositories usually means copying each repository per task. `rbo worktree` gives each task its own folder of [git worktrees](https://git-scm.com/docs/git-worktree) instead:

```sh
rbo worktree add feat-refund              # a worktree of every project, on new branch feat-refund
rbo worktree add fix-login -p acme-web    # a worktree of acme-web only; the others stay read-only references
cd .worktrees/feat-refund && claude       # one agent session per task
rbo worktree list                         # branch, uncommitted changes and merge state of each worktree
rbo worktree remove feat-refund           # branches are kept
rbo worktree prune                        # remove every task whose branches are all merged
```

```
~/team/
  repobento.toml  AGENTS.md  CLAUDE.md  GEMINI.md
  .worktrees/                    git-ignored
    feat-refund/
      CLAUDE.local.md            this task's paths (also AGENTS.md, GEMINI.md)
      feat-refund.code-workspace
      acme-api/                  worktree on feat-refund
      acme-web/                  worktree on feat-refund
```

- **Fast and small.** Worktrees share each repository's objects, so a task takes seconds and little disk space, even for large projects.
- **Branches.** Your main checkouts stay on their branches. Each worktree needs a branch of its own, because git checks out a branch in only one place: new branches start from each main checkout's `HEAD`; `--base origin/main` picks another start point and `--branch` another name. An existing branch is checked out as it is. Nothing is fetched.
- **Agent context.** The task's `CLAUDE.local.md`, `AGENTS.md` and `GEMINI.md` list its worktrees and tell the agent to work there instead of in the main checkouts. Claude Code, Codex and Gemini CLI started in the task folder still load the workspace's instructions from the parent directory.
- **Cleanup after merge.** `rbo worktree list` shows whether each branch is merged into the default branch (the one `origin/HEAD` names, or `main` or `master`, local or on `origin`; `--into` picks another), and `rbo worktree prune` removes the tasks whose branches are all merged, keeping the branches. A task with nothing committed yet is never taken for a merged one, and `prune` keeps any task that `remove` would refuse without `--force`. Squash and rebase merges rewrite the commits and are not detected; remove those tasks with `remove`. Nothing is fetched, so run `git fetch` first to see merges made on the remote; `--dry-run` shows what would go.
- **Safe.** This is the only command that writes to your repositories: it adds worktrees and branches with the `git` binary. If any project fails, `add` removes what it created. `remove` checks everything before deleting anything, and refuses on uncommitted changes, commits on a detached HEAD, an unfinished rebase or merge, a locked worktree, or files you added to the task folder; `--force` discards those. Ignored files such as `node_modules` go with the worktree, as with `git worktree remove`. Branches are never deleted, and neither are other git repositories inside a task, even with `--force`.
- **Out of the index.** `.worktrees` is hidden, so `rbo scan` never indexes the worktrees.

## Commands

Workspace commands find the workspace by searching upward from the current directory, or take `-C DIR`.

| Command | What it does |
|---|---|
| `rbo init [dir] [-p NAME\|PATH]... [--name N]` | Creates the manifest, `.gitignore` entries and starter `AGENTS.md`, `CLAUDE.md` and `GEMINI.md` (any that exist are kept), then syncs. Without `-p` it lists the index and asks which projects to include. |
| `rbo add <name\|path>...` | Adds indexed projects to the manifest, then syncs. |
| `rbo remove <name>...` | Removes projects from the manifest, then syncs. |
| `rbo sync` | Matches the projects on this machine and writes the local files. Unchanged files are not rewritten. |
| `rbo status [--json]` | Shows how each project matched, without writing anything. |
| `rbo clean` | Removes everything `sync` wrote. The manifest and the instruction files stay. |
| `rbo worktree add <task> [-p NAME]... [--branch B] [--base REF]` | Creates `.worktrees/<task>` with a git worktree of each project (or each `-p` project) on the task's branch, and writes the task's local files. |
| `rbo worktree list [--into REF]` | Lists tasks with each worktree's branch, number of uncommitted changes and whether the branch is merged. |
| `rbo worktree remove <task> [--force]` | Removes the task's worktrees and folder. Branches are kept. |
| `rbo worktree prune [--into REF] [--dry-run]` | Removes every task whose branches are all merged and that `remove` would take without `--force`. Branches are kept. |
| `rbo setup` | Finds folders under `~` that contain repositories and lets you choose which to scan. Use `--root DIR` (repeatable) and `--yes` to skip the prompts. Re-running it keeps your `exclude`, `output` and `overrides` settings, and the previous file is saved as `config.toml.bak`. |
| `rbo scan [dir...]` | Scans the given directories, or the configured roots when none are given, and writes the index. Flags: `--max-depth N`, `-o/--output PATH`. |
| `rbo refresh` | Same as `rbo scan` with no arguments. |
| `rbo list [--json]` | Lists indexed projects as a table or as JSON. |
| `rbo show <name\|path> [--json]` | Shows one project in detail. Name matching falls back to case-insensitive. Every project sharing the name is shown, and close matches are suggested when nothing matches. |
| `rbo install --claude\|--codex\|--gemini\|--all [--inline]` | Points the agents' global instruction files at the project index. |
| `rbo uninstall --claude\|--codex\|--gemini\|--all` | Removes that block again. |
| `rbo version` | Prints the version. |

Every command accepts `--config PATH` to use a config file other than `~/.repobento/config.toml`.

## Project index

Workspaces pick their projects from a local index. `rbo scan` finds every git repository under the configured roots and writes it as compact Markdown (`~/.repobento/projects.md`, at most three lines per project) and as JSON:

```markdown
# Local Projects
<!-- Generated by repobento. Do not edit by hand; customize via ~/.repobento/config.toml -->
Updated: 2026-12-13

## Work
- **vocab-api** — `~/work/vocab-api` — Go · NestJS #active
  Backend API for the vocabulary learning app.
- **vocab-web** — `~/work/vocab-web` — TypeScript · Next.js
  Web frontend for the vocabulary learning app.

## Other
- **dotfiles** — `~/code/dotfiles`
```

The index is useful on its own too: `rbo install` points the global instruction files of Claude Code, Codex and Gemini CLI at it, so an agent can look up any of your projects when you mention it.

### How scanning works

- Any directory that contains `.git` (a directory, or a file as in worktrees and submodules) is a project. repobento does not descend further into it, so submodules are not listed separately.
- `node_modules`, `vendor`, `.venv`, `target`, `build`, `dist`, hidden directories, symlinks and anything listed in `exclude` are skipped.
- The default maximum depth is 4 below each root.
- Metadata is extracted concurrently; a thousand repositories take well under a second.

For each project, repobento records:

| Field | Source |
|---|---|
| `summary` | The first descriptive paragraph of `AGENTS.md` or `CLAUDE.md`. If neither has one, the first non-heading paragraph of `README*`. Otherwise the description in `package.json`, `pyproject.toml`, `Cargo.toml`, `pubspec.yaml` or `pom.xml`. Markdown, badges, HTML and tables of contents are stripped, and the result is cut to about 200 characters. |
| `stack` | Marker files: `go.mod` → Go; `package.json` → Node.js/TypeScript, plus frameworks such as Next.js, React, NestJS, Vue; `pom.xml`/`build.gradle*` → Java/Kotlin; `pyproject.toml`/`requirements.txt` → Python; `Cargo.toml` → Rust; `pubspec.yaml` → Flutter/Dart; `Package.swift` → Swift. |
| `remote` | The `origin` URL. Credentials embedded in it are removed. |
| `last_commit` | Date of the `HEAD` commit, read straight from `.git`. If the commit is packed, repobento falls back to the `git` binary. |
| `has_agent_docs` | Whether `AGENTS.md` or `CLAUDE.md` exists. |

repobento reads only the files listed above. It never opens `.env` files, keys or other secrets.

### Configuration

`~/.repobento/config.toml`, created by `rbo setup`:

```toml
roots = ["~/code", "~/work"]
max_depth = 4
exclude = ["~/code/archive"]
output = "~/.repobento/projects.md"   # projects.json is written next to it

# Group headings in the index, in this order. A project goes to the group with
# the most specific matching path; anything unmatched goes under "Other".
[groups]
"Work" = ["~/work"]
"Personal" = ["~/code"]

# Global instruction files for `rbo install`. Leave unset to auto-detect.
[targets]
# claude = "~/.claude/CLAUDE.md"

# Manual metadata that survives re-scans. Key by project name, or by path
# ("~/code/x") when two projects share a name.
[overrides."vocab-api"]
summary = "Backend API for the vocabulary learning app"
tags = ["active"]
```

Unknown keys (usually typos) and overrides that match no project are reported as warnings during a scan.

### Agent integration

`rbo install` adds this block to each agent's global instruction file:

```markdown
<!-- repobento:begin -->
Locations and summaries of all local projects are listed in ~/.repobento/projects.md.
When the user mentions a project, or you need to find code across projects, read that file first.
<!-- repobento:end -->
```

| Agent | File | Detection |
|---|---|---|
| Claude Code | `~/.claude/CLAUDE.md` | Honours `CLAUDE_CONFIG_DIR`. |
| Codex | `~/.codex/AGENTS.md` | Honours `CODEX_HOME`. Uses `AGENTS.override.md` instead when that file exists and is non-empty, because Codex reads only the override in that case. |
| Gemini CLI | `~/.gemini/GEMINI.md` | Honours `context.fileName` in `~/.gemini/settings.json`. |

Any of these paths can be pinned in the `[targets]` section of the config.

- **Idempotent.** If the block already exists, only the text between the markers is replaced. Running `install` twice leaves the file untouched.
- **Backed up.** Before an existing file is changed, it is copied to `<file>.bak`.
- **Reversible.** `uninstall` restores the file byte for byte. A file that `install` created is deleted again.
- **Careful.** Symlinked instruction files, such as those managed by a dotfiles repo, are edited through the link. A file with damaged or duplicated markers is left alone and reported.
- **`--all`** skips agents whose config directory does not exist. Naming an agent explicitly, for example `--codex`, creates the file anyway.
- **`--inline`** embeds the whole project list in the block instead of a reference. This saves the agent a file read but costs tokens in every session, so it suits a small number of projects. Inline blocks are kept current by every `rbo scan` or `rbo refresh`.

## Development

```sh
go build ./cmd/rbo
go test -race ./...
go vet ./...
```

The README demo is recorded with [vhs](https://github.com/charmbracelet/vhs): run `demo/record.sh`, which works in throwaway home directories. The VS Code frame is the screenshot `demo/vs-code.png`; retake it by hand if the workspace layout changes.

Test fixtures live in `testdata/`. Git refuses to track directories named `.git`, so fake repositories store theirs as `dotgit/`, and the test helpers rename it when copying a fixture into a temporary directory.

## License

[MIT](LICENSE)
