package deploy

import "strings"

func BuildRollbackScript(targetPath, rootFolder, release, healthURL string) string {
	base := deployBasePath(targetPath, rootFolder)
	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\nset -u\n")
	b.WriteString(deployEnvPreamble())
	b.WriteString("BASE=" + shQuote(base) + "\n")
	b.WriteString("RELEASE_ID=" + shQuote(release) + "\n")
	b.WriteString("HEALTH_CHECK_URL=" + shQuote(healthURL) + "\n")
	b.WriteString(deployLockPreamble(lockPathFor(targetPath, rootFolder)))
	b.WriteString(deployHealthHelper())
	b.WriteString(deployAtomicSymlinkHelper())
	b.WriteString(`RELEASES="$BASE/releases"
CURRENT="$BASE/current"
RELEASE_DIR="$RELEASES/$RELEASE_ID"
`)
	b.WriteString(`if [ ! -d "$RELEASE_DIR" ]; then
  echo "Release not found: $RELEASE_ID" >&2
  exit 1
fi
`)
	b.WriteString(`if [ ! -L "$CURRENT" ]; then
  echo "There is no current symlink. This is not a managed deployment." >&2
  exit 1
fi
`)
	b.WriteString(`PREV_TARGET="$(readlink "$CURRENT")"
if [ "$PREV_TARGET" = "releases/$RELEASE_ID" ]; then
  echo "Release $RELEASE_ID is already current." >&2
  exit 0
fi
`)
	b.WriteString(`ln -s "releases/$RELEASE_ID" "$CURRENT.next"
if ! replace_symlink "$CURRENT.next" "$CURRENT"; then
  rm -f "$CURRENT.next"
  echo "Could not switch the current symlink." >&2
  exit 1
fi
`)
	b.WriteString(`if ! health_check; then
  echo "Health check failed after rollback. Restoring previous release." >&2
  ln -s "$PREV_TARGET" "$CURRENT.next"
  replace_symlink "$CURRENT.next" "$CURRENT" 2>/dev/null || true
  exit 1
fi
`)
	b.WriteString("echo " + shQuote("Rolled back to "+release+".") + "\n")
	return b.String()
}
