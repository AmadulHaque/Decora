package deploy

import (
	"fmt"
	"strings"
)

func BuildZipDeployScript(in DeployZipInput, deployID, releaseID, tmpDir, archivePath, archiveRoot string) string {
	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\nset -u\n")
	b.WriteString(deployEnvPreamble())
	b.WriteString("export DEPLOY_ID=" + shQuote(deployID) + "\n")
	b.WriteString("export DEPLOY_MODE=" + shQuote(in.Mode) + "\n")
	b.WriteString("export DEPLOY_STACK=" + shQuote(in.Stack) + "\n")
	b.WriteString("TMP_DIR=" + shQuote(tmpDir) + "\n")
	b.WriteString("ARCHIVE=" + shQuote(archivePath) + "\n")
	b.WriteString("BEFORE_SCRIPT=" + shQuote(tmpDir+"/before.sh") + "\n")
	b.WriteString("AFTER_SCRIPT=" + shQuote(tmpDir+"/after.sh") + "\n")
	b.WriteString("ARCHIVE_ROOT=" + shQuote(archiveRoot) + "\n")
	b.WriteString("BASE=" + shQuote(deployBasePath(in.TargetPath, in.RootFolder)) + "\n")
	b.WriteString("HEALTH_CHECK_URL=" + shQuote(in.HealthCheckURL) + "\n")
	b.WriteString(fmt.Sprintf("KEEP_RELEASES=%d\n", in.KeepReleases))
	b.WriteString("RELEASE_ID=" + shQuote(releaseID) + "\n")
	b.WriteString(deployLockPreamble(lockPathFor(in.TargetPath, in.RootFolder)))
	b.WriteString(deployExtractHelpers())
	b.WriteString(deployHealthHelper())
	b.WriteString(deployAtomicSymlinkHelper())
	b.WriteString(deployRunScriptHelper())
	b.WriteString(deployExportHelper())
	b.WriteString("export DEPLOY_PATH=\"$BASE\"\n")
	if in.Mode == "managed" {
		b.WriteString(zipManagedBody())
	} else {
		b.WriteString(zipSimpleBody())
	}
	return b.String()
}

func deployExportHelper() string {
	return `export RELEASE_PATH="$BASE"
`
}

func zipSimpleBody() string {
	return `mkdir -p "$BASE"
echo "Deploying directly to $BASE"
run_script "Before deploy" "$BEFORE_SCRIPT" "$BASE" || { echo 'Before deploy script failed. Nothing was extracted.' >&2; exit 1; }
if ! extract_archive "$BASE" "$TMP_DIR/extract"; then
  echo 'Extract failed. The target folder was not updated.' >&2
  exit 1
fi
export RELEASE_PATH="$BASE"
run_script "After deploy" "$AFTER_SCRIPT" "$BASE" || { echo 'After deploy script failed.' >&2; exit 1; }
if ! health_check; then
  echo 'Health check failed after direct deploy.' >&2
  exit 1
fi
echo "Deploy complete: $BASE"
`
}

func zipManagedBody() string {
	return `RELEASES="$BASE/releases"
SHARED="$BASE/shared"
CURRENT="$BASE/current"
RELEASE_DIR="$RELEASES/$RELEASE_ID"
mkdir -p "$RELEASES" "$SHARED/storage"
if [ -e "$RELEASE_DIR" ]; then
  echo "Release folder already exists: $RELEASE_DIR" >&2
  exit 1
fi
export RELEASE_PATH="$RELEASE_DIR"
export CURRENT_PATH="$CURRENT"
BEFORE_DIR="$BASE"
if [ -d "$CURRENT" ]; then
  BEFORE_DIR="$CURRENT"
fi
run_script "Before deploy" "$BEFORE_SCRIPT" "$BEFORE_DIR" || { echo 'Before deploy script failed. No release was created.' >&2; exit 1; }
mkdir -p "$RELEASE_DIR"
if ! extract_archive "$RELEASE_DIR" "$TMP_DIR/extract"; then
  rm -rf "$RELEASE_DIR"
  echo 'Extract failed. The current release was not changed.' >&2
  exit 1
fi
if [ -d "$RELEASE_DIR/storage" ] && [ ! -L "$RELEASE_DIR/storage" ]; then
  mkdir -p "$SHARED/storage"
  cp -a "$RELEASE_DIR/storage/." "$SHARED/storage/" 2>/dev/null || true
  rm -rf "$RELEASE_DIR/storage"
fi
mkdir -p "$SHARED/storage"
if [ ! -e "$RELEASE_DIR/storage" ]; then
  ln -s "$SHARED/storage" "$RELEASE_DIR/storage" || true
fi
run_script "After deploy" "$AFTER_SCRIPT" "$RELEASE_DIR" || { rm -rf "$RELEASE_DIR"; echo 'After deploy script failed. The current release was not changed.' >&2; exit 1; }
PREV_TARGET=""
if [ -L "$CURRENT" ]; then
  PREV_TARGET="$(readlink "$CURRENT")"
fi
ln -s "releases/$RELEASE_ID" "$CURRENT.next"
if ! replace_symlink "$CURRENT.next" "$CURRENT"; then
  rm -rf "$RELEASE_DIR"
  rm -f "$CURRENT.next"
  echo 'Could not switch the current symlink.' >&2
  exit 1
fi
if ! health_check; then
  echo "Health check failed for $RELEASE_ID. Rolling back." >&2
  if [ -n "$PREV_TARGET" ] && [ -d "$BASE/$PREV_TARGET" ]; then
    ln -s "$PREV_TARGET" "$CURRENT.next"
    replace_symlink "$CURRENT.next" "$CURRENT" 2>/dev/null || true
    echo "Rolled back to $PREV_TARGET" >&2
  else
    rm -f "$CURRENT"
  fi
  rm -rf "$RELEASE_DIR"
  exit 1
fi
ACTIVE="$(readlink "$CURRENT" 2>/dev/null | awk -F/ '{print $NF}')"
INDEX=0
for NAME in $(ls -1 "$RELEASES" 2>/dev/null | sort -r); do
  INDEX=$((INDEX + 1))
  if [ "$INDEX" -le "$KEEP_RELEASES" ] || [ "$NAME" = "$ACTIVE" ]; then
    continue
  fi
  rm -rf "$RELEASES/$NAME"
done
echo "Release $RELEASE_ID is live at $CURRENT"
`
}
