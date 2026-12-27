#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

GO_BIN="${GO:-go}"
GOFMT_BIN="${GOFMT:-$("$GO_BIN" env GOROOT)/bin/gofmt}"
GOFLAGS_VAL="${GOFLAGS:--mod=readonly -tags=probe_singbox,with_quic,with_wireguard,with_utls,with_gvisor}"

changed_files="$(
  {
    git diff --name-only --diff-filter=ACMR HEAD 2>/dev/null || true
    git ls-files --others --exclude-standard 2>/dev/null || true
  } | sort -u
)"

if [ -z "$changed_files" ]; then
  printf '%s\n' "check-fast: working tree clean, nothing to verify incrementally."
  exit 0
fi

go_files=()
go_pkgs=()
web_code_files=()

while IFS= read -r file; do
  [ -n "$file" ] || continue
  [ -f "$file" ] || continue
  case "$file" in
    *.go)
      go_files+=("$file")
      dir="$(dirname "$file")"
      go_pkgs+=("./$dir")
      ;;
    web/*.ts|web/*.tsx|web/*.js|web/*.jsx|web/*.mjs)
      web_code_files+=("${file#web/}")
      ;;
  esac
done <<< "$changed_files"

pids=()
labels=()

run_bg() {
  local label="$1"
  shift
  "$@" &
  pids+=("$!")
  labels+=("$label")
}

if [ "${#go_files[@]}" -gt 0 ]; then
  unformatted="$("$GOFMT_BIN" -l "${go_files[@]}")"
  if [ -n "$unformatted" ]; then
    printf 'check-fast: unformatted Go files:\n%s\n' "$unformatted" >&2
    exit 1
  fi
  unique_pkgs=()
  while IFS= read -r pkg; do
    [ -n "$pkg" ] && unique_pkgs+=("$pkg")
  done < <(printf '%s\n' "${go_pkgs[@]}" | sort -u)

  # shellcheck disable=SC2086
  run_bg "go-vet+test" bash -c '"$1" vet $2 "${@:3}" && "$1" test $2 "${@:3}"' _ "$GO_BIN" "$GOFLAGS_VAL" "${unique_pkgs[@]}"
fi

if [ "${#web_code_files[@]}" -gt 0 ]; then
  run_bg "web-lint+vitest" bash -c '
    cd web
    pnpm exec eslint --cache --cache-location node_modules/.cache/eslint/ "$@"
    app_files=()
    for f in "$@"; do
      case "$f" in
        app/*) app_files+=("$f") ;;
      esac
    done
    if [ "${#app_files[@]}" -gt 0 ]; then
      pnpm exec vitest related --run --passWithNoTests "${app_files[@]}"
    fi
  ' _ "${web_code_files[@]}"
fi

status=0
for i in "${!pids[@]}"; do
  if ! wait "${pids[$i]}"; then
    printf 'check-fast: %s failed\n' "${labels[$i]}" >&2
    status=1
  fi
done

exit "$status"
