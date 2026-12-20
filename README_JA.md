# Repobento

[![CI](https://img.shields.io/github/actions/workflow/status/goodspb/repobento/ci.yml?branch=main&label=CI)](https://github.com/goodspb/repobento/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/goodspb/repobento)](https://github.com/goodspb/repobento/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/goodspb/repobento)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

[English](README.md) · [简体中文](README_CN.md) · **日本語**

**ローカルの複数リポジトリを自由に組み合わせ、コーディングエージェント向けの共有ワークスペースにまとめます。**

API、フロントエンド、それらが共有するライブラリを 1 つのワークスペースにまとめ、1 つの Claude Code、Codex、Gemini CLI のセッションや 1 つの VS Code ウィンドウで開けます。ワークスペースをコミットすれば、チームメイト全員が同じワークスペースを使え、それぞれのマシン上のチェックアウトが自動で参照されます。

![Alice が 2 つのリポジトリをワークスペースにまとめ、Bob が自分のチェックアウトに同期して VS Code で開き、worktree で 2 つのタスクを同時に進める様子](demo/demo.gif)

## なぜ必要か

実際の作業は複数のリポジトリにまたがることが多いのに、コーディングエージェントの設定はリポジトリ単位です。

| | repobento なし | repobento あり |
|---|---|---|
| **複数リポジトリでの作業** | セッションのたびにフォルダを手で追加するか、関連リポジトリを 1 つの大きなフォルダに移す | `rbo init` でローカルリポジトリをその場で組み合わせ、1 つのエージェントセッションやエディタウィンドウからすべてを扱える |
| **並行開発** | タスクごとに全リポジトリをコピーする（遅く、大きなプロジェクトでは現実的でない）か、1 つずつ順番に片付ける | `rbo worktree add <task>` が git worktree で各リポジトリをタスクのブランチに切り替える。1 タスクに 1 フォルダ、1 エージェントセッション |
| **設定の共有** | `CLAUDE.md`、設定ファイル、`.code-workspace` に書いた絶対パスは自分のマシンでしか通用しない | ワークスペースはプロジェクトを git remote で参照し、`rbo sync` が各メンバーのチェックアウトを解決する |
| **プロジェクトのドキュメント** | Claude Code は追加ディレクトリの `CLAUDE.md` を読み込まないため、エージェントの目に入らない | ワークスペースが各プロジェクトの技術スタック、概要、ドキュメントを一覧にし、エージェントは必要なときに読む |
| **プロジェクトを探す** | 「あのリポジトリ、どこに clone したっけ？」 | `rbo scan` がローカルの全リポジトリをインデックス化し、`rbo install` で Claude Code、Codex、Gemini CLI からそのインデックスを参照できる |

## 特徴

- **パスはマシンの外に出ません。** プロジェクトは git remote で参照するので、コードをどこに置いていても同じワークスペースが使えます。
- **コピーも clone もしません。** ワークスペースは実際のチェックアウトを直接指すので、pull、コミット、ブランチの切り替えがすぐに反映されます。
- **オフライン動作、シングルバイナリ。** ネットワークアクセスも LLM 呼び出しもなく、ランタイムのインストールも不要です。
- **安全な編集。** repobento は自分が管理する部分だけを変更し、コメントや設定はバイト単位でそのまま残します。`rbo clean` / `rbo uninstall` でファイルを元どおりに戻せます。

## インストール

**Homebrew**（macOS と Linux）：

```sh
brew install goodspb/tap/repobento
```

**mise**：

```sh
mise use -g github:goodspb/repobento
```

**Linux パッケージ**：amd64 と arm64 向けの `.deb`、`.rpm`、`.apk` パッケージを各 [GitHub release](https://github.com/goodspb/repobento/releases) に添付しています。例：`sudo dpkg -i repobento_*_amd64.deb`。

**ビルド済みアーカイブ**：macOS と Linux（amd64 と arm64）向けのアーカイブを各 [GitHub release](https://github.com/goodspb/repobento/releases) に添付しています。展開して `rbo` を `PATH` に置いてください。

**ソースから**（Go 1.25 以降が必要）：

```sh
go install github.com/goodspb/repobento/cmd/rbo@latest
```

**Windows**：repobento は [WSL](https://learn.microsoft.com/windows/wsl/) の中で使ってください。上記のいずれかの Linux 向けの方法でインストールし、コーディングエージェントも WSL 内で動かします。リポジトリは `/mnt/c` 以下ではなく、WSL のファイルシステム（例：`~/code`）に置いてください。`/mnt/c` はかなり遅くなります。WSL から `code team.code-workspace` を実行すると、VS Code の WSL 拡張機能経由でワークスペースが開きます。ネイティブの Windows にはまだ対応していません。

コマンド名は `rbo` です。

## クイックスタート

```sh
rbo setup                         # プロジェクトを置いているフォルダを選ぶ
rbo scan                          # その中の git リポジトリをインデックス化する
mkdir ~/team && cd ~/team
rbo init -p api -p web            # インデックス済みの 2 プロジェクトをこのワークスペースにまとめる
code team.code-workspace          # または: claude
```

ワークスペース（`repobento.toml`、`AGENTS.md`、`CLAUDE.md`、`GEMINI.md`、`.gitignore`、`.claude/` に追加した共有設定）をコミットしてプッシュします。チームメイトはそれを clone して `rbo sync` を実行すれば、自分のチェックアウトを指すようになります。

## ワークスペース

共有マニフェスト `repobento.toml` は、各プロジェクトをパスではなく git remote で指定します：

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

`rbo sync` は各プロジェクトをローカルのインデックスと照合し、次のマシン固有のファイルを書き出し、それらが `.gitignore` に入っていることを保証します：

| ファイル | 利用者 | 内容 |
|---|---|---|
| `CLAUDE.local.md` | Claude Code | 各プロジェクトのローカルパス、技術スタック、概要、エージェント向けドキュメントを並べたマーカー付きブロック |
| `.claude/settings.local.json` | Claude Code CLI | `permissions.additionalDirectories` に書かれたプロジェクトのパス |
| `.repobento/local.md` | Codex、Gemini CLI | 同じプロジェクト一覧を独立したファイルにしたもの |
| `.codex/config.toml` | Codex | マーカー付きブロック内の `sandbox_workspace_write.writable_roots` に書かれたプロジェクトのパス |
| `.gemini/settings.json` | Gemini CLI | `context.includeDirectories` に書かれたプロジェクトのパス |
| `<name>.code-workspace` | VS Code | ワークスペース自身と各プロジェクトをフォルダとして列挙 |

共有の指示は `AGENTS.md` に書きます。Codex はこれを直接読み、`init` が作る `CLAUDE.md` と `GEMINI.md` は `@AGENTS.md` で取り込むだけです。`AGENTS.md` はプロジェクトのパスを `.repobento/local.md` から読むようエージェントに指示するので、コミットする 1 つのファイルで 3 つのエージェントに対応できます。Codex がプロジェクトの `.codex/config.toml` を読み込むのは、そのワークスペースを信頼した後だけです。

エージェントは他のディレクトリの指示ファイルを読み込まないため、プロジェクト一覧は「作業を始める前にそのプロジェクトのドキュメントを読む」ようエージェントに指示します。プロジェクトが実際に必要になるまで、何も読み込まれません。

`init`、`add`、`sync` は `--scan` を受け付け、設定済みのルートを先に再スキャンします。

**照合ルール。** remote は小文字の `host/path` に正規化して比較するので、`git@github.com:Acme/API.git` と `https://github.com/acme/api` は同じプロジェクトとして扱われます。remote のないプロジェクトは名前で照合します。プロジェクトのチェックアウトが複数ある場合や、repobento がスキャンしない場所にある場合は、`repobento.local.toml`（コミットしない）でパスを固定できます：

```toml
[paths]
api = "~/forks/vocab-api"
```

このマシンにないプロジェクトは、`git clone` の提案とともに報告されます。repobento 自身が clone することはありません。

**安全な編集。** `sync` が変更するのは自分が管理する部分だけです。`CLAUDE.local.md` と `.codex/config.toml` のマーカー付きブロック、`additionalDirectories` と `includeDirectories` 内の自分のエントリ（同じファイルに Claude Code が保存した権限ルールは残ります）、`.repobento/local.md`、そして `.code-workspace` ファイルの `folders` の値です。`.codex/config.toml` がすでに `sandbox_workspace_write` を設定している場合、`sync` は停止し、パスを自分で追加するよう求めます。これらのファイル内のコメントやその他の設定（VS Code が許可するコメントや末尾カンマを含む）はバイト単位でそのまま残ります。repobento が解析できないファイルは報告だけして、変更しません。

**Git。** 各プロジェクトは元の場所にある独立したリポジトリのままです。ワークスペースはチェックアウトを直接指し、バージョンを固定しないので、pull、コミット、ブランチの切り替えはすぐにワークスペースに反映されます。`sync` を再実行する必要があるのは、プロジェクトを移動したときかマニフェストを変更したときだけです。

## 並行開発

複数のリポジトリにまたがる 2 つの機能を同時に進めるには、たいていタスクごとにリポジトリをコピーすることになります。`rbo worktree` は代わりに、タスクごとに [git worktree](https://git-scm.com/docs/git-worktree) をまとめたフォルダを作ります：

```sh
rbo worktree add feat-refund              # 全プロジェクトの worktree を新しいブランチ feat-refund で作成
rbo worktree add fix-login -p acme-web    # acme-web だけ worktree を作成。他は読み取り専用の参照
cd .worktrees/feat-refund && claude       # タスクごとに 1 つのエージェントセッション
rbo worktree list                         # 各 worktree のブランチ、未コミットの変更、マージ状態
rbo worktree remove feat-refund           # ブランチは残る
rbo worktree prune                        # ブランチがすべてマージ済みのタスクを削除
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

- **速く、軽い。** worktree は各リポジトリのオブジェクトを共有するので、大きなプロジェクトでもタスクの作成は数秒で、ディスクもほとんど使いません。
- **ブランチ。** 元のリポジトリ（メインチェックアウト）はブランチを切り替えません。git は 1 つのブランチを 1 か所でしかチェックアウトできないため、各 worktree には専用のブランチが必要です。新しいブランチは各メインチェックアウトの `HEAD` から作成します。`--base origin/main` で起点を、`--branch` で名前を変えられます。既存のブランチはそのままチェックアウトします。fetch はしません。
- **エージェントのコンテキスト。** タスクの `CLAUDE.local.md`、`AGENTS.md`、`GEMINI.md` はそのタスクの worktree を一覧にし、メインチェックアウトではなくそこで作業するようエージェントに指示します。タスクフォルダで起動した Claude Code、Codex、Gemini CLI は、親ディレクトリにあるワークスペースの指示も読み込みます。
- **マージ後の片付け。** `rbo worktree list` は各ブランチがデフォルトブランチ（`origin/HEAD` が指すブランチ、または `main` か `master`。ローカルでも `origin` 上でも可。`--into` で別のブランチを指定可）にマージ済みかを表示し、`rbo worktree prune` はブランチがすべてマージ済みのタスクを削除します（ブランチは残ります）。まだ何もコミットしていないタスクをマージ済みと見なすことはなく、`--force` なしの `remove` が拒否するタスクも `prune` は残します。squash マージや rebase マージはコミットを書き換えるため検出できません。そうしたタスクは `remove` で削除してください。fetch はしないので、リモートでのマージを反映するには先に `git fetch` を実行してください。`--dry-run` で削除対象を確認できます。
- **安全。** リポジトリに書き込むのはこのコマンドだけで、`git` コマンドで worktree とブランチを追加します。どれか 1 つのプロジェクトで失敗すると、`add` は作成したものを取り消します。`remove` は何かを削除する前にすべてを確認し、未コミットの変更、detached HEAD 上のコミット、途中の rebase や merge、ロックされた worktree、タスクフォルダに自分で置いたファイルがあると拒否します（`--force` で破棄）。`node_modules` などの無視されたファイルは、`git worktree remove` と同じく worktree と一緒に削除されます。ブランチは決して削除せず、タスク内にある他の git リポジトリも `--force` を付けても削除しません。
- **インデックスに入らない。** `.worktrees` は隠しディレクトリなので、`rbo scan` がこれらの worktree をインデックスに入れることはありません。

## コマンド

ワークスペース系のコマンドは、カレントディレクトリから上に向かってワークスペースを探します。`-C DIR` で指定することもできます。

| コマンド | 動作 |
|---|---|
| `rbo init [dir] [-p NAME\|PATH]... [--name N]` | マニフェスト、`.gitignore` のエントリ、初期の `AGENTS.md`、`CLAUDE.md`、`GEMINI.md`（既存のものはそのまま）を作成し、同期します。`-p` を省略するとインデックスを表示し、含めるプロジェクトを尋ねます。 |
| `rbo add <name\|path>...` | インデックス済みのプロジェクトをマニフェストに追加し、同期します。 |
| `rbo remove <name>...` | マニフェストからプロジェクトを削除し、同期します。 |
| `rbo sync` | このマシン上のプロジェクトを照合し、ローカルファイルを書き出します。内容が変わらないファイルは書き換えません。 |
| `rbo status [--json]` | 各プロジェクトの照合結果を表示します。何も書き込みません。 |
| `rbo clean` | `sync` が書き出したものをすべて削除します。マニフェストと指示ファイルは残ります。 |
| `rbo worktree add <task> [-p NAME]... [--branch B] [--base REF]` | `.worktrees/<task>` を作成し、各プロジェクト（または `-p` で指定したプロジェクト）の git worktree をタスクのブランチで作り、タスクのローカルファイルを書き出します。 |
| `rbo worktree list [--into REF]` | タスクを一覧表示し、各 worktree のブランチ、未コミットの変更数、ブランチがマージ済みかを示します。 |
| `rbo worktree remove <task> [--force]` | タスクの worktree とフォルダを削除します。ブランチは残ります。 |
| `rbo worktree prune [--into REF] [--dry-run]` | ブランチがすべてマージ済みで、`--force` なしの `remove` で削除できるタスクを削除します。ブランチは残ります。 |
| `rbo setup` | `~` 以下でリポジトリを含むフォルダを探し、どれをスキャンするか選ばせます。`--root DIR`（複数指定可）と `--yes` で対話を省略できます。再実行しても `exclude`、`output`、`overrides` の設定は保持され、以前のファイルは `config.toml.bak` として保存されます。 |
| `rbo scan [dir...]` | 指定したディレクトリ（省略時は設定済みのルート）をスキャンし、インデックスを書き出します。フラグ：`--max-depth N`、`-o/--output PATH`。 |
| `rbo refresh` | 引数なしの `rbo scan` と同じです。 |
| `rbo list [--json]` | インデックス済みのプロジェクトを表または JSON で一覧表示します。 |
| `rbo show <name\|path> [--json]` | 1 つのプロジェクトの詳細を表示します。名前が一致しない場合は大文字小文字を区別せずに照合します。同名のプロジェクトはすべて表示し、見つからないときは近い候補を提案します。 |
| `rbo install --claude\|--codex\|--gemini\|--all [--inline]` | 各エージェントのグローバル指示ファイルがプロジェクトインデックスを参照するようにします。 |
| `rbo uninstall --claude\|--codex\|--gemini\|--all` | そのブロックを削除します。 |
| `rbo version` | バージョンを表示します。 |

すべてのコマンドで `--config PATH` を指定すると、`~/.repobento/config.toml` 以外の設定ファイルを使えます。

## プロジェクトインデックス

ワークスペースはローカルのインデックスからプロジェクトを選びます。`rbo scan` は設定済みのルート以下にあるすべての git リポジトリを探し、コンパクトな Markdown（`~/.repobento/projects.md`、1 プロジェクト最大 3 行）と JSON に書き出します：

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

インデックスは単体でも役立ちます。`rbo install` で Claude Code、Codex、Gemini CLI のグローバル指示ファイルがインデックスを参照するようになり、どのプロジェクトの名前を出してもエージェントが場所を調べられます。

### スキャンの仕組み

- `.git`（ディレクトリ、または worktree や submodule のようなファイル）を含むディレクトリをプロジェクトとみなします。それより下には潜らないため、submodule は個別に表示されません。
- `node_modules`、`vendor`、`.venv`、`target`、`build`、`dist`、隠しディレクトリ、シンボリックリンク、`exclude` に指定したものはスキップします。
- 既定の最大深さは各ルートから 4 階層です。
- メタデータは並行して抽出され、1,000 個のリポジトリでも 1 秒を大きく下回ります。

repobento が各プロジェクトについて記録する内容：

| フィールド | 取得元 |
|---|---|
| `summary` | `AGENTS.md` または `CLAUDE.md` の最初の説明段落。どちらにもなければ `README*` の見出し以外の最初の段落。それもなければ `package.json`、`pyproject.toml`、`Cargo.toml`、`pubspec.yaml`、`pom.xml` の description。Markdown 記法、バッジ、HTML、目次は取り除き、約 200 文字に切り詰めます。 |
| `stack` | 目印となるファイル：`go.mod` → Go、`package.json` → Node.js/TypeScript と Next.js、React、NestJS、Vue などのフレームワーク、`pom.xml`/`build.gradle*` → Java/Kotlin、`pyproject.toml`/`requirements.txt` → Python、`Cargo.toml` → Rust、`pubspec.yaml` → Flutter/Dart、`Package.swift` → Swift。 |
| `remote` | `origin` の URL。埋め込まれた認証情報は取り除きます。 |
| `last_commit` | `HEAD` コミットの日付。`.git` から直接読み取ります。コミットが pack されている場合は `git` コマンドにフォールバックします。 |
| `has_agent_docs` | `AGENTS.md` または `CLAUDE.md` が存在するかどうか。 |

repobento が読むのは上記のファイルだけです。`.env`、鍵、その他の秘密情報を開くことはありません。

### 設定

`~/.repobento/config.toml`（`rbo setup` が作成します）：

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

未知のキー（たいていはタイプミス）や、どのプロジェクトにも一致しない override は、スキャン時に警告として報告されます。

### エージェント連携

`rbo install` は各エージェントのグローバル指示ファイルに次のブロックを追加します：

```markdown
<!-- repobento:begin -->
Locations and summaries of all local projects are listed in ~/.repobento/projects.md.
When the user mentions a project, or you need to find code across projects, read that file first.
<!-- repobento:end -->
```

| エージェント | ファイル | 検出方法 |
|---|---|---|
| Claude Code | `~/.claude/CLAUDE.md` | `CLAUDE_CONFIG_DIR` に従います。 |
| Codex | `~/.codex/AGENTS.md` | `CODEX_HOME` に従います。`AGENTS.override.md` が存在して空でない場合は、そちらを書き換えます。その場合 Codex は override しか読まないためです。 |
| Gemini CLI | `~/.gemini/GEMINI.md` | `~/.gemini/settings.json` の `context.fileName` に従います。 |

これらのパスは、設定の `[targets]` セクションで固定できます。

- **冪等。** ブロックがすでにあれば、マーカー間のテキストだけを置き換えます。`install` を 2 回実行してもファイルは変わりません。
- **バックアップ。** 既存のファイルを変更する前に `<file>.bak` にコピーします。
- **元に戻せる。** `uninstall` はファイルをバイト単位で復元します。`install` が新規作成したファイルは削除します。
- **慎重。** dotfiles リポジトリで管理しているようなシンボリックリンクの指示ファイルは、リンク先を編集します。マーカーが壊れていたり重複していたりするファイルは変更せず、報告だけします。
- **`--all`** は設定ディレクトリが存在しないエージェントをスキップします。`--codex` のようにエージェントを明示した場合は、ファイルがなくても作成します。
- **`--inline`** はインデックスへの参照ではなく、プロジェクト一覧全体をブロックに埋め込みます。エージェントのファイル読み込みが 1 回減る代わりに、毎セッションでトークンを消費するので、プロジェクト数が少ない場合に向いています。埋め込みブロックは `rbo scan` や `rbo refresh` のたびに最新化されます。

## 開発

```sh
go build ./cmd/rbo
go test -race ./...
go vet ./...
```

README のデモは [vhs](https://github.com/charmbracelet/vhs) で録画しています。`demo/record.sh` を実行すると、使い捨てのホームディレクトリ内で録画されます。途中の VS Code の画面はスクリーンショット `demo/vs-code.png` なので、ワークスペースのレイアウトが変わったら手動で撮り直してください。

テスト用フィクスチャは `testdata/` にあります。Git は `.git` という名前のディレクトリを追跡できないため、偽のリポジトリでは `dotgit/` として保存し、テストヘルパーがフィクスチャを一時ディレクトリにコピーするときに名前を戻します。

## ライセンス

[MIT](LICENSE)
