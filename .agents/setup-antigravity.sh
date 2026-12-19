#!/usr/bin/env bash
# Non-interactive, idempotent bootstrap for Google Antigravity cloud VMs.
# Invoked automatically from the repo root via .agents/environment.json.
set -euo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PODMAN_MIN=4.0

PNPM_PIN="$(sed -n 's/.*"packageManager": *"pnpm@\([0-9.]*\)".*/\1/p' "$REPO_DIR/package.json" 2>/dev/null | head -1)"
PNPM_PIN="${PNPM_PIN:-11.8.0}"

# Oldest Node the repo accepts. The full version, not the major: an early 26 has known security holes.
NODE_MIN="$(sed -n 's/.*"node": *">=\([0-9.]*\).*/\1/p' "$REPO_DIR/package.json" 2>/dev/null | head -1)"
[ -n "$NODE_MIN" ] || { echo "ERR: package.json engines.node missing or unreadable" >&2; exit 1; }
NODE_MAJOR="${NODE_MIN%%.*}"

GO_INSTALL_VERSION="$(tr -d '[:space:]' < "$REPO_DIR/ts-go-runtypes/.go-version" 2>/dev/null)"
[ -n "$GO_INSTALL_VERSION" ] || { echo "ERR: ts-go-runtypes/.go-version missing or empty" >&2; exit 1; }
GO_MIN="$(sed -n 's/^go \([0-9][0-9.]*\).*/\1/p' "$REPO_DIR/ts-go-runtypes/go.mod" 2>/dev/null | head -1)"
GO_MIN="${GO_MIN:-$GO_INSTALL_VERSION}"

SUDO=""
[ "$(id -u)" -ne 0 ] && command -v sudo >/dev/null 2>&1 && SUDO="sudo"

bold() { printf '\n\033[1m%s\033[0m\n' "$*"; }
ok()   { printf '  \033[32mOK\033[0m  %s\n' "$*"; }
warn() { printf '  \033[33m!\033[0m   %s\n' "$*"; }
err()  { printf '  \033[31mERR\033[0m %s\n' "$*" >&2; }

version_ge() { [ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n1)" = "$2" ]; }
node_version() { node -p 'process.versions.node' 2>/dev/null || echo 0; }

# Persist user-local tool paths in ~/.bashrc (sourced by Antigravity's non-interactive bash shells).
wire_shell_path() {
  mkdir -p "$HOME/.local/bin"
  touch "$HOME/.bashrc"
  sed -i '/case \$- in/,/esac/d' "$HOME/.bashrc" 2>/dev/null || true
  local path_line='export PATH="$HOME/.local/bin:$HOME/.local/node26/bin:$HOME/.local/go/bin:$PATH"'
  grep -qxF "$path_line" "$HOME/.bashrc" 2>/dev/null || printf '\n%s\n' "$path_line" >> "$HOME/.bashrc"
  export PATH="$HOME/.local/bin:$HOME/.local/node26/bin:$HOME/.local/go/bin:$PATH"
}

provision_node() {
  bold "Node >= $NODE_MIN + pnpm@$PNPM_PIN"
  if ! version_ge "$(node_version)" "$NODE_MIN"; then
    local nodearch
    case "$(uname -m)" in
      x86_64) nodearch=x64 ;;
      aarch64|arm64) nodearch=arm64 ;;
      *) err "unsupported arch $(uname -m) for Node"; exit 1 ;;
    esac
    local ver
    ver="$(curl -fsSL "https://nodejs.org/dist/index.json" \
      | sed -n 's/.*"version":"v\('"$NODE_MAJOR"'\.[0-9.]*\)".*/\1/p' | head -1)"
    [ -n "$ver" ] || { err "could not resolve Node $NODE_MAJOR release"; exit 1; }
    local tarball="node-v${ver}-linux-${nodearch}.tar.xz"
    curl -fsSL "https://nodejs.org/dist/v${ver}/${tarball}" -o "/tmp/${tarball}"
    rm -rf "$HOME/.local/node26" && mkdir -p "$HOME/.local/node26"
    tar -C "$HOME/.local/node26" --strip-components=1 -xf "/tmp/${tarball}"
    rm -f "/tmp/${tarball}"
  fi
  hash -r 2>/dev/null || true
  version_ge "$(node_version)" "$NODE_MIN" || { err "Node still < $NODE_MIN on PATH"; exit 1; }

  local cur_pnpm=""
  cur_pnpm="$(pnpm --version 2>/dev/null || true)"
  if [ "$cur_pnpm" != "$PNPM_PIN" ]; then
    npm install -g --no-audit --no-fund "pnpm@${PNPM_PIN}" >/dev/null
    hash -r 2>/dev/null || true
  fi
  ok "Node $(node --version), pnpm $(pnpm --version)"
}

ensure_podman() {
  bold "podman (>= $PODMAN_MIN)"
  if command -v podman >/dev/null 2>&1; then
    local cur
    cur="$(podman --version 2>/dev/null | awk '{print $3}')"
    if version_ge "${cur:-0}" "$PODMAN_MIN"; then
      ok "podman $cur"
      return 0
    fi
  fi
  $SUDO DEBIAN_FRONTEND=noninteractive apt-get update -qq || warn "apt-get update reported unrelated repo errors - continuing"
  $SUDO DEBIAN_FRONTEND=noninteractive apt-get install -y -qq podman
  ok "podman $(podman --version 2>/dev/null | awk '{print $3}')"
}

ensure_go() {
  bold "Go $GO_INSTALL_VERSION (>= $GO_MIN)"
  local cur=""
  if command -v go >/dev/null 2>&1; then
    cur="$(go version 2>/dev/null | awk '{print $3}' | sed 's/^go//')"
    if version_ge "${cur:-0}" "$GO_INSTALL_VERSION"; then
      ok "go $cur"
      return 0
    fi
  fi

  local goarch
  case "$(uname -m)" in
    x86_64) goarch=amd64 ;;
    aarch64|arm64) goarch=arm64 ;;
    *) err "unsupported arch $(uname -m) for Go"; exit 1 ;;
  esac
  local tgz="go${GO_INSTALL_VERSION}.linux-${goarch}.tar.gz"
  if curl -fsSL "https://go.dev/dl/${tgz}" -o "/tmp/${tgz}"; then
    rm -rf "$HOME/.local/go" && mkdir -p "$HOME/.local/go"
    tar -C "$HOME/.local/go" --strip-components=1 -xzf "/tmp/${tgz}"
    rm -f "/tmp/${tgz}"
  elif command -v go >/dev/null 2>&1; then
    warn "go.dev tarball unavailable - falling back to GOTOOLCHAIN"
    local root
    root="$(GOTOOLCHAIN="go${GO_INSTALL_VERSION}" go env GOROOT)"
    for exe in "$root"/bin/*; do ln -sfn "$exe" "$HOME/.local/bin/$(basename "$exe")"; done
  else
    err "failed to install Go $GO_INSTALL_VERSION"
    exit 1
  fi

  hash -r 2>/dev/null || true
  cur="$(go version 2>/dev/null | awk '{print $3}' | sed 's/^go//')"
  version_ge "${cur:-0}" "$GO_MIN" || { err "go on PATH is $cur (< $GO_MIN)"; exit 1; }
  ok "go $cur ($(command -v go))"
}

provision_submodules() {
  bold "Submodules + tsgolint patches"
  local tsgolint="$REPO_DIR/ts-go-runtypes/third_party/tsgolint"
  local tsgo="$tsgolint/typescript-go"

  # Non-recursive init skips the 620MB nested microsoft/TypeScript conformance corpus.
  if [ ! -f "$tsgolint/go.mod" ] || { [ ! -d "$tsgo/.git" ] && [ ! -f "$tsgo/.git" ]; }; then
    ( cd "$REPO_DIR" && git submodule update --init ts-go-runtypes/third_party/tsgolint )
    ( cd "$tsgolint" && git submodule update --init typescript-go )
  fi

  local patches=("$tsgolint/patches"/*.patch)
  if [ -e "${patches[0]}" ]; then
    local patch
    for patch in "${patches[@]}"; do
      if ( cd "$tsgo" && git apply --reverse --check "$patch" >/dev/null 2>&1 ); then
        continue
      fi
      ( cd "$tsgo" && git apply --3way "$patch" )
    done
  fi

  ( cd "$REPO_DIR" && node scripts/core/ensure-tsgolint.mjs )
  ok "submodules + patches ready"
}

bootstrap_workspace() {
  bold "Workspace deps + hooks + scriptc"
  if [ ! -f "$REPO_DIR/node_modules/.modules.yaml" ]; then
    ( cd "$REPO_DIR" && pnpm install --frozen-lockfile )
  fi
  if [ "$(git -C "$REPO_DIR" config --get core.hooksPath 2>/dev/null || true)" != ".husky/_" ]; then
    ( cd "$REPO_DIR" && pnpm exec husky ) || warn "husky wiring skipped"
  fi
  if [ -x "$REPO_DIR/node_modules/.bin/scriptc" ] && ! "$REPO_DIR/node_modules/.bin/scriptc" --version >/dev/null 2>&1; then
    ( cd "$REPO_DIR" && pnpm rebuild scriptc )
  fi
  ok "workspace deps ready"
}

build_artifacts() {
  bold "Go binaries + workspace dists + uWS + Playwright Chromium"
  ( cd "$REPO_DIR" && pnpm run check:builds )
  ( cd "$REPO_DIR" && node scripts/lib/playwright-chromium.mjs )
  ok "artifacts ready"
}

ghcr_login() {
  [ -n "${GHCR_PAT:-}" ] || return 0
  command -v podman >/dev/null 2>&1 || return 0
  local reg="${GHCR_REGISTRY:-ghcr.io}" user="${GHCR_USER:-x-access-token}"
  if printf '%s' "$GHCR_PAT" | podman login "$reg" -u "$user" --password-stdin >/dev/null 2>&1; then
    ok "logged in to $reg"
  else
    warn "GHCR login failed (check GHCR_PAT / network policy)"
  fi
}

main() {
  bold "mion Antigravity setup ($REPO_DIR)"
  wire_shell_path
  provision_node
  ensure_podman
  ensure_go
  provision_submodules
  bootstrap_workspace
  build_artifacts
  ghcr_login
  bold "Setup OK."
}

main "$@"
