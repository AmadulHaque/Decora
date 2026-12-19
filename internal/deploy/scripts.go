package deploy

import (
	"fmt"
	"path"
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
	return fmt.Sprintf(`LOCK_NAME=%s
LOCK_ROOT="${XDG_RUNTIME_DIR:-$HOME/.cache}/decora-deploy"
if ! mkdir -p "$LOCK_ROOT" 2>/dev/null; then
  LOCK_ROOT="${TMPDIR:-/tmp}/decora-deploy-$(id -u)"
  if ! mkdir -p "$LOCK_ROOT" 2>/dev/null; then
    echo 'Decora could not create a private deploy lock folder for this user.' >&2
    exit 1
  fi
fi
LOCK_PATH="$LOCK_ROOT/$LOCK_NAME"
if command -v flock >/dev/null 2>&1; then
  if ! (exec 9>"$LOCK_PATH") 2>/dev/null; then
    echo "Decora cannot open its deploy lock at $LOCK_PATH. Check ownership of $LOCK_ROOT for user $(id -un)." >&2
    exit 1
  fi
  exec 9>"$LOCK_PATH"
  if ! flock -n 9; then
    echo "Another deploy is already running for this folder. Try again when it finishes. If no deploy is running, remove $LOCK_PATH and retry." >&2
    exit 1
  fi
else
  LOCK_DIR="${LOCK_PATH}.d"
  if ! mkdir "$LOCK_DIR" 2>/dev/null; then
    echo "Another deploy is already running for this folder. If no deploy is running, remove $LOCK_DIR and retry." >&2
    exit 1
  fi
  trap 'rmdir "$LOCK_DIR" 2>/dev/null || true' EXIT
fi
`, shQuote(path.Base(lockPath)))
}

func deployPermissionsPreamble() string {
	return `DEPLOY_USER=$(id -un)
WEB_USER="www-data"
id "$WEB_USER" >/dev/null 2>&1 || WEB_USER="nginx"
id "$WEB_USER" >/dev/null 2>&1 || WEB_USER="$DEPLOY_USER"
if [ "$(id -u)" = "0" ]; then SUDO=""; elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then SUDO="sudo -n"; else SUDO=""; fi
ensure_deploy_dir() {
  target="$1"
  if ! mkdir -p "$target" 2>/dev/null; then
    if [ -n "$SUDO" ] || [ "$(id -u)" = "0" ]; then
      $SUDO mkdir -p "$target" || {
        echo "Decora could not create $target even with sudo. Ask an administrator to create it and grant $DEPLOY_USER write access." >&2
        exit 1
      }
    else
      echo "Decora cannot create $target as $DEPLOY_USER (permission denied). Connect with root/sudo or grant write permission to $DEPLOY_USER." >&2
      exit 1
    fi
  fi
}
apply_app_ownership() {
  base="$1"
  stack="$2"
  if [ -n "$SUDO" ] || [ "$(id -u)" = "0" ]; then
    $SUDO chown -R "$DEPLOY_USER":"$WEB_USER" "$base" 2>/dev/null || $SUDO chown -R "$DEPLOY_USER" "$base" 2>/dev/null || true
    if [ "$stack" = "laravel" ]; then
      for dir in "$base/shared/storage" "$base/shared/storage/framework" "$base/shared/storage/framework/cache" "$base/shared/storage/framework/sessions" "$base/shared/storage/framework/views" "$base/shared/storage/logs"; do
        if [ -d "$dir" ]; then
          $SUDO chown -R "$DEPLOY_USER":"$WEB_USER" "$dir" 2>/dev/null || true
          $SUDO chmod -R ug+rwX,o+rX "$dir" 2>/dev/null || true
        fi
      done
    else
      $SUDO chmod -R a+rX,o-w "$base" 2>/dev/null || true
    fi
  else
    chmod -R u+rwX,go+rX "$base" 2>/dev/null || true
  fi
}
`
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
    python3 - "$ARCHIVE" "$work" <<'DECORA_UNZIP_PY'
import sys, zipfile
with zipfile.ZipFile(sys.argv[1]) as archive:
    archive.extractall(sys.argv[2])
DECORA_UNZIP_PY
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
    python3 - "$src" "$dest" <<'DECORA_REPLACE_PY'
import os, sys
os.replace(sys.argv[1], sys.argv[2])
DECORA_REPLACE_PY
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
