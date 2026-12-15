#!/usr/bin/env bash
# Builds two fake home directories for the demo recording:
#   $DEMO_ROOT/alice  repos under ~/code
#   $DEMO_ROOT/bob    the same repos under ~/src/acme, with different folder names
# Nothing outside $DEMO_ROOT is touched.
set -euo pipefail

DEMO_ROOT=${DEMO_ROOT:?set DEMO_ROOT to an empty scratch directory}

export GIT_AUTHOR_NAME=demo GIT_AUTHOR_EMAIL=demo@example.com
export GIT_COMMITTER_NAME=demo GIT_COMMITTER_EMAIL=demo@example.com
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1

make_repo() { # dir remote kind summary
  local dir=$1 remote=$2 kind=$3 summary=$4
  mkdir -p "$dir"
  printf '# %s\n\n%s\n' "$(basename "$dir")" "$summary" >"$dir/README.md"
  case $kind in
    go) printf 'module github.com/acme/api\n\ngo 1.25\n' >"$dir/go.mod" ;;
    next) printf '{"name":"web","dependencies":{"next":"15.0.0","react":"19.0.0"}}\n' >"$dir/package.json" ;;
    rust) printf '[package]\nname = "billing"\nversion = "0.1.0"\n' >"$dir/Cargo.toml" ;;
  esac
  git -C "$dir" init -q -b main
  git -C "$dir" remote add origin "$remote"
  git -C "$dir" add -A
  git -C "$dir" commit -qm init
}

rm -rf "$DEMO_ROOT"
mkdir -p "$DEMO_ROOT"

a=$DEMO_ROOT/alice
make_repo "$a/code/acme-api" git@github.com:acme/api.git go "REST API for the Acme store."
make_repo "$a/code/acme-web" git@github.com:acme/web.git next "Storefront built with Next.js."
make_repo "$a/code/billing" git@github.com:acme/billing.git rust "Invoicing and payment service."

b=$DEMO_ROOT/bob
make_repo "$b/src/acme/backend" https://github.com/acme/api go "REST API for the Acme store."
make_repo "$b/src/acme/frontend" https://github.com/acme/web next "Storefront built with Next.js."

HOME=$a rbo setup --root "$a/code" --yes >/dev/null
HOME=$b rbo setup --root "$b/src" --yes >/dev/null
HOME=$b rbo scan >/dev/null
