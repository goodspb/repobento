# Repobento

[![CI](https://img.shields.io/github/actions/workflow/status/goodspb/repobento/ci.yml?branch=main&label=CI)](https://github.com/goodspb/repobento/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/goodspb/repobento)](https://github.com/goodspb/repobento/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/goodspb/repobento)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

[English](README.md) · **简体中文** · [日本語](README_JA.md)

**把本地的多个仓库自由组合成可共享的工作区，供编程 Agent 使用。**

把 API、前端和它们共用的库打包成一个工作区，用一个 Claude Code、Codex 或 Gemini CLI 会话，或一个 VS Code 窗口打开。提交之后，每位队友拿到的都是同一个工作区，并且自动指向他们自己机器上的代码目录。

![Alice 把两个仓库打包成工作区；Bob 同步到自己的代码目录，在 VS Code 中打开，再用 worktree 同时开发两个需求](demo/demo.gif)

## 为什么需要它

实际工作经常横跨好几个仓库，而编程 Agent 的配置却是按单个仓库来的。

| | 没有 repobento | 有 repobento |
|---|---|---|
| **跨仓库工作** | 每次会话都手动添加文件夹，或者干脆把相关仓库都搬进一个大目录 | `rbo init` 原地组合任意几个本地仓库，一个 Agent 会话或一个编辑器窗口就能看到全部 |
| **并行开发** | 每个需求都把所有仓库复制一份（慢，项目大了根本复制不动），或者只能做完一个再做下一个 | `rbo worktree add <task>` 用 git worktree 把每个仓库切到需求分支：一个需求一个目录、一个 Agent 会话 |
| **共享配置** | `CLAUDE.md`、设置文件和 `.code-workspace` 里写的是绝对路径，只在你自己的机器上有效 | 工作区按 git remote 引用项目，`rbo sync` 会为每位队友找到他们各自的代码目录 |
| **项目文档** | Claude Code 不会加载附加目录里的 `CLAUDE.md`，Agent 根本看不到 | 工作区列出每个项目的技术栈、简介和文档，Agent 需要时再去读 |
| **找项目** | "那个仓库我 clone 到哪儿了？" | `rbo scan` 为所有本地仓库建立索引，`rbo install` 让 Claude Code、Codex 和 Gemini CLI 都能读到这份索引 |

## 特点

- **路径不出本机。** 项目通过 git remote 引用，不管每个人把代码放在哪里，同一个工作区都能用。
- **不复制，不克隆。** 工作区直接指向你正在用的代码目录，pull、commit、切分支都会立即反映出来。
- **离线运行，单个二进制。** 不联网，不调用 LLM，不需要安装任何运行时。
- **改动安全。** repobento 只修改属于它自己的内容，你的注释和设置逐字节保留，`rbo clean` / `rbo uninstall` 能把文件原样恢复。

## 安装

**Homebrew**（macOS 和 Linux）：

```sh
brew install goodspb/tap/repobento
```

**mise**：

```sh
mise use -g github:goodspb/repobento
```

**Linux 安装包**：每个 [GitHub release](https://github.com/goodspb/repobento/releases) 都附带 amd64 和 arm64 的 `.deb`、`.rpm` 和 `.apk` 包，例如 `sudo dpkg -i repobento_*_amd64.deb`。

**预编译包**：每个 [GitHub release](https://github.com/goodspb/repobento/releases) 都附带 macOS 和 Linux（amd64 和 arm64）的压缩包。解压后把 `rbo` 放到 `PATH` 中即可。

**从源码安装**（需要 Go 1.25 或更高版本）：

```sh
go install github.com/goodspb/repobento/cmd/rbo@latest
```

**Windows**：请在 [WSL](https://learn.microsoft.com/windows/wsl/) 中使用 repobento，用上面任意一种 Linux 安装方式安装，编程 Agent 也在 WSL 中运行。仓库请放在 WSL 自己的文件系统里（例如 `~/code`），不要放在 `/mnt/c` 下，后者慢得多。在 WSL 中运行 `code team.code-workspace`，VS Code 会通过 WSL 扩展打开工作区。目前还不支持原生 Windows。

命令名是 `rbo`。

## 快速上手

```sh
rbo setup                         # 选择存放项目的文件夹
rbo scan                          # 为其中的 git 仓库建立索引
mkdir ~/team && cd ~/team
rbo init -p api -p web            # 把两个已索引的项目组合进这个工作区
code team.code-workspace          # 或者：claude
```

提交工作区（`repobento.toml`、`AGENTS.md`、`CLAUDE.md`、`GEMINI.md`、`.gitignore`，以及你在 `.claude/` 下添加的共享设置）并推送。队友 clone 之后运行 `rbo sync`，工作区就会指向他们自己的代码目录。

## 工作区

共享清单 `repobento.toml` 用 git remote 来标识每个项目，从不使用路径：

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

`rbo sync` 会把每个项目和本地索引做匹配，然后写入以下只属于本机的文件，并确保它们都在 `.gitignore` 中：

| 文件 | 使用方 | 内容 |
|---|---|---|
| `CLAUDE.local.md` | Claude Code | 一个带标记的区块，列出每个项目的本地路径、技术栈、简介和 Agent 文档 |
| `.claude/settings.local.json` | Claude Code CLI | 写在 `permissions.additionalDirectories` 中的项目路径 |
| `.repobento/local.md` | Codex、Gemini CLI | 同样的项目列表，单独成一个文件 |
| `.codex/config.toml` | Codex | 写在 `sandbox_workspace_write.writable_roots` 中的项目路径，位于带标记的区块内 |
| `.gemini/settings.json` | Gemini CLI | 写在 `context.includeDirectories` 中的项目路径 |
| `<name>.code-workspace` | VS Code | 先是工作区本身，然后是各个项目，作为多个文件夹 |

共享指令写在 `AGENTS.md` 里，Codex 直接读取它；`init` 创建的 `CLAUDE.md` 和 `GEMINI.md` 只用 `@AGENTS.md` 引入它。`AGENTS.md` 会告诉 Agent 去读 `.repobento/local.md` 获取项目路径，因此一份提交的文件就能服务三个 Agent。Codex 只有在你信任该工作区之后，才会加载项目内的 `.codex/config.toml`。

Agent 不会加载其他目录里的指令文件，所以项目列表会提示 Agent：在某个项目里动手之前，先读它的文档。项目在真正用到之前不会加载任何内容。

`init`、`add` 和 `sync` 都支持 `--scan`，会先重新扫描已配置的根目录。

**匹配规则。** remote 会统一转成小写的 `host/path` 再比较，所以 `git@github.com:Acme/API.git` 和 `https://github.com/acme/api` 被视为同一个项目。没有 remote 的项目按名称匹配。如果一个项目有多份 checkout，或者放在 repobento 没有扫描的位置，可以在 `repobento.local.toml`（不提交）中固定它的路径：

```toml
[paths]
api = "~/forks/vocab-api"
```

本机缺少的项目会被列出来，并附上 `git clone` 建议。repobento 自己从不 clone 任何东西。

**安全编辑。** `sync` 只修改属于它的部分：`CLAUDE.local.md` 和 `.codex/config.toml` 中带标记的区块、`additionalDirectories` 和 `includeDirectories` 里它自己添加的条目（Claude Code 保存在同一文件中的权限规则会保留）、`.repobento/local.md`，以及 `.code-workspace` 文件中的 `folders` 字段。如果你的 `.codex/config.toml` 已经设置了 `sandbox_workspace_write`，`sync` 会停下来，请你自己把路径加进去。这些文件里的注释和其他设置（包括 VS Code 允许的注释和尾逗号）都逐字节保留。repobento 无法解析的文件会报告出来，并且不做任何改动。

**Git。** 每个项目仍然是各自位置上独立的仓库。工作区直接指向你的代码目录，不锁定任何版本，所以 pull、commit 和切换分支都会立即在工作区中体现。只有项目搬了位置或清单发生变化时，才需要重新运行 `sync`。

## 并行开发

在多个仓库上同时开发两个需求，通常意味着每个需求都要把仓库复制一份。`rbo worktree` 改为给每个需求建一个由 [git worktree](https://git-scm.com/docs/git-worktree) 组成的目录：

```sh
rbo worktree add feat-refund              # 为所有项目创建 worktree，检出在新分支 feat-refund
rbo worktree add fix-login -p acme-web    # 只为 acme-web 创建 worktree，其他项目作为只读参考
cd .worktrees/feat-refund && claude       # 每个需求一个 Agent 会话
rbo worktree list                         # 每个 worktree 的分支、未提交改动和合并状态
rbo worktree remove feat-refund           # 分支会保留
rbo worktree prune                        # 删除分支已全部合并的需求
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

- **快，且不占空间。** worktree 共享各仓库的对象数据，即使是大项目，建一个需求目录也只要几秒，几乎不占额外磁盘。
- **分支。** 你原来的仓库（主 checkout）保持在原分支上，不会被切换。git 不允许同一个分支同时在两处检出，所以每个 worktree 需要自己的分支：新分支从各主 checkout 的 `HEAD` 创建；`--base origin/main` 可以换起点，`--branch` 可以换分支名。分支已存在时直接检出。不会执行 fetch。
- **Agent 上下文。** 需求目录里的 `CLAUDE.local.md`、`AGENTS.md` 和 `GEMINI.md` 列出本需求的 worktree，并告诉 Agent 在这些路径里修改，而不是主 checkout。在需求目录里启动的 Claude Code、Codex 和 Gemini CLI 仍会从父目录加载工作区的指令。
- **合并后清理。** `rbo worktree list` 会显示每个分支是否已合并进默认分支（`origin/HEAD` 指向的分支，或者 `main`、`master`，本地或 `origin` 上的都算；可以用 `--into` 指定别的分支）。`rbo worktree prune` 会删除分支已全部合并的需求，分支保留。还没有任何提交的需求不会被当成已合并；`remove` 不加 `--force` 会拒绝的需求，`prune` 也会保留。squash 合并和 rebase 合并会改写提交，检测不出来，这类需求请用 `remove` 删除。rbo 不会 fetch，要识别在远端完成的合并，请先运行 `git fetch`；`--dry-run` 可以先看看会删除哪些。
- **安全。** 这是唯一会写入你的仓库的命令：它通过 `git` 命令添加 worktree 和分支。任何一个项目失败，`add` 都会撤销已创建的内容。`remove` 会先检查完所有内容再删除；遇到未提交改动、游离 HEAD 上的提交、未完成的 rebase 或 merge、被锁定的 worktree，或者你自己放进需求目录的文件时会拒绝，`--force` 会丢弃这些内容。被忽略的文件（如 `node_modules`）会随 worktree 一起删除，与 `git worktree remove` 一致。分支永远不会被删除，需求目录里的其他 git 仓库即使加了 `--force` 也不会被删除。
- **不进索引。** `.worktrees` 是隐藏目录，`rbo scan` 不会把这些 worktree 扫进索引。

## 命令

工作区命令会从当前目录向上查找工作区，也可以用 `-C DIR` 指定。

| 命令 | 作用 |
|---|---|
| `rbo init [dir] [-p NAME\|PATH]... [--name N]` | 创建清单、`.gitignore` 条目以及初始的 `AGENTS.md`、`CLAUDE.md` 和 `GEMINI.md`（已存在的保留不动），然后执行同步。不带 `-p` 时会列出索引，让你选择要包含的项目。 |
| `rbo add <name\|path>...` | 把已索引的项目加入清单，然后同步。 |
| `rbo remove <name>...` | 从清单中移除项目，然后同步。 |
| `rbo sync` | 在本机匹配项目并写入本地文件。内容没变的文件不会重写。 |
| `rbo status [--json]` | 显示每个项目的匹配情况，不写入任何文件。 |
| `rbo clean` | 删除 `sync` 写入的所有内容。清单和各指令文件保留。 |
| `rbo worktree add <task> [-p NAME]... [--branch B] [--base REF]` | 创建 `.worktrees/<task>`，为每个项目（或每个 `-p` 指定的项目）在需求分支上建立 git worktree，并写入该需求的本地文件。 |
| `rbo worktree list [--into REF]` | 列出各个需求，以及每个 worktree 的分支、未提交改动数和分支是否已合并。 |
| `rbo worktree remove <task> [--force]` | 删除该需求的 worktree 和目录。分支保留。 |
| `rbo worktree prune [--into REF] [--dry-run]` | 删除分支已全部合并、且不加 `--force` 也能用 `remove` 删除的需求。分支保留。 |
| `rbo setup` | 在 `~` 下查找包含仓库的文件夹，让你选择要扫描哪些。用 `--root DIR`（可重复）和 `--yes` 可以跳过交互提示。重复运行会保留你的 `exclude`、`output` 和 `overrides` 设置，旧文件另存为 `config.toml.bak`。 |
| `rbo scan [dir...]` | 扫描指定目录（未指定时扫描已配置的根目录）并写入索引。参数：`--max-depth N`、`-o/--output PATH`。 |
| `rbo refresh` | 等同于不带参数的 `rbo scan`。 |
| `rbo list [--json]` | 以表格或 JSON 列出已索引的项目。 |
| `rbo show <name\|path> [--json]` | 显示单个项目的详细信息。名称匹配会退而使用不区分大小写的方式。同名的项目会全部显示；找不到时会给出相近的候选。 |
| `rbo install --claude\|--codex\|--gemini\|--all [--inline]` | 让各 Agent 的全局指令文件指向项目索引。 |
| `rbo uninstall --claude\|--codex\|--gemini\|--all` | 移除该区块。 |
| `rbo version` | 打印版本号。 |

所有命令都支持 `--config PATH`，用来指定 `~/.repobento/config.toml` 以外的配置文件。

## 项目索引

工作区从本地索引中挑选项目。`rbo scan` 会找出已配置根目录下的所有 git 仓库，写成紧凑的 Markdown（`~/.repobento/projects.md`，每个项目最多三行）和 JSON：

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

索引本身也很有用：`rbo install` 会让 Claude Code、Codex 和 Gemini CLI 的全局指令文件指向它，这样你提到任何一个项目时，Agent 都能查到。

### 扫描规则

- 任何包含 `.git`（目录，或者 worktree 和 submodule 中的文件）的目录都算一个项目。repobento 不会再往里深入，所以 submodule 不会单独列出。
- 跳过 `node_modules`、`vendor`、`.venv`、`target`、`build`、`dist`、隐藏目录、符号链接，以及 `exclude` 中列出的路径。
- 默认在每个根目录下最多深入 4 层。
- 元数据并发提取，一千个仓库也远不到一秒。

repobento 为每个项目记录：

| 字段 | 来源 |
|---|---|
| `summary` | `AGENTS.md` 或 `CLAUDE.md` 中第一段描述性文字。两者都没有时，取 `README*` 中第一个非标题段落。再没有，就取 `package.json`、`pyproject.toml`、`Cargo.toml`、`pubspec.yaml` 或 `pom.xml` 中的 description。Markdown 语法、徽章、HTML 和目录会被去掉，结果截断到约 200 个字符。 |
| `stack` | 标志文件：`go.mod` → Go；`package.json` → Node.js/TypeScript，以及 Next.js、React、NestJS、Vue 等框架；`pom.xml`/`build.gradle*` → Java/Kotlin；`pyproject.toml`/`requirements.txt` → Python；`Cargo.toml` → Rust；`pubspec.yaml` → Flutter/Dart；`Package.swift` → Swift。 |
| `remote` | `origin` 的 URL，其中嵌入的凭据会被去掉。 |
| `last_commit` | `HEAD` 提交的日期，直接从 `.git` 读取。如果该提交已被打包，则退而调用 `git` 命令。 |
| `has_agent_docs` | 是否存在 `AGENTS.md` 或 `CLAUDE.md`。 |

repobento 只读取上面列出的文件，从不打开 `.env`、密钥或其他敏感文件。

### 配置

`~/.repobento/config.toml`，由 `rbo setup` 创建：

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

未知的配置项（通常是拼写错误）和匹配不到任何项目的 override，会在扫描时以警告形式报告。

### Agent 集成

`rbo install` 会在每个 Agent 的全局指令文件中加入这个区块：

```markdown
<!-- repobento:begin -->
Locations and summaries of all local projects are listed in ~/.repobento/projects.md.
When the user mentions a project, or you need to find code across projects, read that file first.
<!-- repobento:end -->
```

| Agent | 文件 | 检测方式 |
|---|---|---|
| Claude Code | `~/.claude/CLAUDE.md` | 遵循 `CLAUDE_CONFIG_DIR`。 |
| Codex | `~/.codex/AGENTS.md` | 遵循 `CODEX_HOME`。如果 `AGENTS.override.md` 存在且非空，则改写该文件，因为这种情况下 Codex 只读取 override。 |
| Gemini CLI | `~/.gemini/GEMINI.md` | 遵循 `~/.gemini/settings.json` 中的 `context.fileName`。 |

这些路径都可以在配置的 `[targets]` 部分手动指定。

- **幂等。** 区块已存在时，只替换标记之间的文本。连续运行两次 `install`，文件不会有任何变化。
- **有备份。** 修改已有文件之前，会先复制一份到 `<file>.bak`。
- **可还原。** `uninstall` 会逐字节恢复原文件。由 `install` 新建的文件会被删除。
- **谨慎。** 符号链接形式的指令文件（例如由 dotfiles 仓库管理的）会通过链接修改目标文件。标记损坏或重复的文件不会被修改，只会报告出来。
- **`--all`** 会跳过配置目录不存在的 Agent。明确指定某个 Agent（例如 `--codex`）时，即使文件不存在也会创建。
- **`--inline`** 把完整的项目列表直接嵌入区块，而不是引用索引文件。这样 Agent 省去一次读文件，但每次会话都要消耗相应的 token，适合项目数量不多的情况。每次运行 `rbo scan` 或 `rbo refresh` 都会更新内嵌的区块。

## 开发

```sh
go build ./cmd/rbo
go test -race ./...
go vet ./...
```

README 中的演示动图用 [vhs](https://github.com/charmbracelet/vhs) 录制：运行 `demo/record.sh`，它在临时的 home 目录中执行。其中的 VS Code 画面是截图 `demo/vs-code.png`，工作区布局变化时需要手动重新截图。

测试夹具位于 `testdata/`。Git 不允许跟踪名为 `.git` 的目录，所以假仓库把它存为 `dotgit/`，测试辅助函数在把夹具复制到临时目录时会将其改回 `.git`。

## 许可证

[MIT](LICENSE)
