package deploy

import (
	"fmt"
	"strings"
)

func shQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func deployEnvPreamble() string {
	return `export APP_ENV=production
export NODE_ENV=production
export RAILS_ENV=production
export DEPLOY_ENV=production
`
}

func deployLockPreamble(lockPath string) string {
	return fmt.Sprintf(`LOCK_PATH=%s
if command -v flock >/dev/null 2>&1; then
  exec 9>"$LOCK_PATH"
  if ! flock -n 9; then
    echo 'Another deploy is already running for this folder. Try again when it finishes.' >&2
    exit 1
  fi
else
  LOCK_DIR="${LOCK_PATH}.d"
  if ! mkdir "$LOCK_DIR" 2>/dev/null; then
    echo 'Another deploy is already running for this folder. Try again when it finishes.' >&2
    exit 1
  fi
  trap 'rmdir "$LOCK_DIR" 2>/dev/null || true' EXIT
fi
`, shQuote(lockPath))
}

func deployExtractHelpers() string {
	return `extract_archive() {
  dest="$1"
  work="$2"
  rm -rf "$work"
  mkdir -p "$work"
  if command -v unzip >/dev/null 2>&1; then
    unzip -q "$ARCHIVE" -d "$work" || { echo 'Could not extract the zip archive.' >&2; return 1; }
  elif command -v python3 >/dev/null 2>&1; then
    python3 - "$ARCHIVE" "$work" <<'DAYSTACK_UNZIP_PY'
import sys, zipfile
with zipfile.ZipFile(sys.argv[1]) as archive:
    archive.extractall(sys.argv[2])
DAYSTACK_UNZIP_PY
  elif command -v busybox >/dev/null 2>&1; then
    busybox unzip -q "$ARCHIVE" -d "$work" || { echo 'Could not extract the zip archive.' >&2; return 1; }
  else
    echo 'unzip or python3 is required on the server to extract zip files.' >&2
    return 1
  fi
  src="$work"
  if [ -n "$ARCHIVE_ROOT" ]; then
    src="$work/$ARCHIVE_ROOT"
  fi
  if [ ! -d "$src" ]; then
    echo "Zip root folder was not found: $ARCHIVE_ROOT" >&2
    return 1
  fi
  mkdir -p "$dest"
  cp -a "$src"/. "$dest"/ || return 1
}
`
}

func deployHealthHelper() string {
	return `health_check() {
  if [ -z "$HEALTH_CHECK_URL" ]; then
    return 0
  fi
  if ! command -v curl >/dev/null 2>&1; then
    echo 'Health check requires curl on the server.' >&2
    return 1
  fi
  echo "Checking health URL: $HEALTH_CHECK_URL"
  curl -fsS --max-time 10 --retry 5 --retry-delay 2 "$HEALTH_CHECK_URL" >/dev/null 2>&1
}
`
}

func deployAtomicSymlinkHelper() string {
	return `replace_symlink() {
  src="$1"
  dest="$2"
  if mv --help 2>&1 | grep -q -- '-T'; then
    mv -Tf "$src" "$dest"
  elif command -v python3 >/dev/null 2>&1; then
    python3 - "$src" "$dest" <<'DAYSTACK_REPLACE_PY'
import os, sys
os.replace(sys.argv[1], sys.argv[2])
DAYSTACK_REPLACE_PY
  else
    ln -sfn "$(readlink "$src")" "$dest" && rm -f "$src"
  fi
}
`
}

func deployRunScriptHelper() string {
	return `run_script() {
  label="$1"
  file="$2"
  dir="$3"
  if [ ! -s "$file" ]; then
    return 0
  fi
  echo "==> $label"
  if command -v timeout >/dev/null 2>&1; then
    ( cd "$dir" && timeout 300 bash "$file" )
  else
    ( cd "$dir" && bash "$file" )
  fi
}
`
}
