# repobento

**Mix and match local repositories into shareable workspaces for coding agents.**

Your projects live in different folders, but the work often spans several of them: an API and its frontend, a service and the library it depends on. repobento lets you pick any combination of local git repositories and bundle them into a workspace, so one Claude Code session or one VS Code window can work across all of them. The workspace is itself a small git repository with its own `CLAUDE.md` and `.claude/` settings, so you can share it with teammates, even though everyone keeps the projects in different places.

- Projects are referenced by git remote, never by path: each machine resolves them to its own checkouts
- Nothing is copied or cloned: the workspace points at your live repositories
- Single binary, runs entirely offline: no network access, no LLM calls
- Edits to your files are idempotent, keep your comments and settings, and are fully reversible

## Install

**Homebrew** (macOS and Linux):

```sh
brew install goodspb/tap/repobento
```

**Prebuilt archives** for macOS and Linux (amd64 and arm64) are attached to every [GitHub release](https://github.com/goodspb/repobento/releases). Extract the archive and put `rbo` on your `PATH`.

**From source** (requires Go 1.25 or later):

```sh
go install github.com/goodspb/repobento/cmd/rbo@latest
```

The command is `rbo`.

## Quick start

```sh
rbo setup                        # pick the folders that hold your projects
rbo scan                         # index the git repositories in them
rbo init ~/team -p api -p web    # bundle two indexed projects into a workspace
code ~/team/team.code-workspace  # or: cd ~/team && claude
```

Commit the workspace (`repobento.toml`, `CLAUDE.md`, `.gitignore`, and any shared settings you add under `.claude/`) and push it. A teammate clones it and runs `rbo sync` to point it at their own checkouts.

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

`rbo sync` matches every project against the local index and writes three machine-local files, which `init` adds to `.gitignore`:

| File | Used by | Contents |
|---|---|---|
| `CLAUDE.local.md` | Claude Code | A marked block listing each project's local path, stack, summary and agent docs |
| `.claude/settings.local.json` | Claude Code CLI | The project paths in `permissions.additionalDirectories` |
| `<name>.code-workspace` | VS Code | The workspace first, then each project, as folders |

Claude Code does not load `CLAUDE.md` files from additional directories, so the block tells the agent to read a project's docs before working in it. Nothing is loaded until a project is actually needed.

`init`, `add` and `sync` accept `--scan` to re-scan the configured roots first.

**Matching.** Remotes are compared as `host/path` in lower case, so `git@github.com:Acme/API.git` and `https://github.com/acme/api` are the same project. A project without a remote is matched by name. When a project has several checkouts, or lives somewhere repobento does not scan, pin it in `repobento.local.toml` (not committed):

```toml
[paths]
api = "~/forks/vocab-api"
```

Projects missing from this machine are reported with a `git clone` suggestion. repobento never clones anything itself.

**Editing safely.** `sync` changes only what it owns: the marked block in `CLAUDE.local.md`, its own entries in `additionalDirectories` (permission rules Claude Code saved in the same file are kept), and the `folders` value in the `.code-workspace` file. Comments and other settings in these files, including the comments and trailing commas VS Code allows, are left byte for byte. A file repobento cannot parse is reported and left alone.

**Git.** Each project stays an independent repository in its own location. Pulls, commits and branch switches show up in the workspace immediately, because it points at your checkouts and pins no versions. Run `sync` again only when a project moves or the manifest changes.

## Commands

Workspace commands find the workspace by searching upward from the current directory, or take `-C DIR`.

| Command | What it does |
|---|---|
| `rbo init [dir] [-p NAME\|PATH]... [--name N]` | Creates the manifest, `.gitignore` entries and a starter `CLAUDE.md`, then syncs. Without `-p` it lists the index and asks which projects to include. |
| `rbo add <name\|path>...` | Adds indexed projects to the manifest, then syncs. |
| `rbo remove <name>...` | Removes projects from the manifest, then syncs. |
| `rbo sync` | Matches the projects on this machine and writes the local files. Unchanged files are not rewritten. |
| `rbo status [--json]` | Shows how each project matched, without writing anything. |
| `rbo clean` | Removes everything `sync` wrote. The manifest and `CLAUDE.md` stay. |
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

Test fixtures live in `testdata/`. Git refuses to track directories named `.git`, so fake repositories store theirs as `dotgit/`, and the test helpers rename it when copying a fixture into a temporary directory.

## License

[MIT](LICENSE)
