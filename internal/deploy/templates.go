package deploy

import (
	"fmt"
	"path"
	"strings"
)

var stackTemplateCommands = map[string]string{
	"laravel": `if ! command -v composer >/dev/null 2>&1; then
  echo 'Composer is required to deploy Laravel.' >&2
  exit 1
fi
composer install --no-dev --prefer-dist --optimize-autoloader --no-interaction
php artisan migrate --force
php artisan config:cache
php artisan route:cache
php artisan view:cache
if command -v systemctl >/dev/null 2>&1; then
  for svc in $(systemctl list-unit-files --type=service 2>/dev/null | awk '/php.*fpm.*service/ {print $1}'); do
    sudo systemctl reload "$svc" 2>/dev/null || true
  done
fi
`,
	"nextjs": `if [ -f package-lock.json ]; then
  npm ci
elif [ -f pnpm-lock.yaml ] && command -v pnpm >/dev/null 2>&1; then
  pnpm install --frozen-lockfile
elif [ -f yarn.lock ] && command -v yarn >/dev/null 2>&1; then
  yarn install --immutable
else
  npm install
fi
npm run build --if-present
if command -v pm2 >/dev/null 2>&1; then
  pm2 reload "$APP_NAME" --update-env 2>/dev/null || true
fi
`,
	"wordpress": `if ! command -v php >/dev/null 2>&1; then
  echo 'PHP is required to run WordPress.' >&2
  exit 1
fi
if command -v wp >/dev/null 2>&1; then
  wp core update-db --allow-root 2>/dev/null || true
fi
chmod -R u+rwX wp-content 2>/dev/null || true
echo 'WordPress files are ready.'
`,
	"go": `if ! command -v go >/dev/null 2>&1; then
  echo 'Go is required to build this project.' >&2
  exit 1
fi
mkdir -p bin
go build -o bin/app .
echo 'Go binary built at bin/app.'
`,
	"rust": `if ! command -v cargo >/dev/null 2>&1; then
  echo 'Cargo is required to build this project.' >&2
  exit 1
fi
cargo build --release
echo 'Rust binary built under target/release.'
`,
	"rails": `if ! command -v bundle >/dev/null 2>&1; then
  echo 'Bundler is required to deploy Rails.' >&2
  exit 1
fi
bundle install
RAILS_ENV=production bundle exec rails assets:precompile
RAILS_ENV=production bundle exec rails db:migrate
echo 'Rails release is ready.'
`,
	"spring": `if [ -x ./mvnw ]; then
  ./mvnw -q -DskipTests package
elif command -v mvn >/dev/null 2>&1; then
  mvn -q -DskipTests package
elif [ -x ./gradlew ]; then
  ./gradlew bootJar -x test
elif command -v gradle >/dev/null 2>&1; then
  gradle bootJar -x test
else
  echo 'Maven or Gradle is required to build Spring Boot.' >&2
  exit 1
fi
echo 'Spring Boot artifact built.'
`,
	"dotnet": `if ! command -v dotnet >/dev/null 2>&1; then
  echo 'The .NET SDK is required.' >&2
  exit 1
fi
dotnet publish -c Release -o publish
echo 'Published .NET app to publish/.'
`,
	"node": `if [ -f package-lock.json ]; then
  npm ci --omit=dev
elif command -v pnpm >/dev/null 2>&1 && [ -f pnpm-lock.yaml ]; then
  pnpm install --prod --frozen-lockfile
else
  npm install --omit=dev
fi
npm run build --if-present >/dev/null 2>&1 || true
if command -v pm2 >/dev/null 2>&1; then
  pm2 reload "$APP_NAME" --update-env 2>/dev/null || true
fi
`,
	"python": `if [ ! -d .venv ]; then
  python3 -m venv .venv
fi
. .venv/bin/activate
python -m pip install --upgrade pip
if [ -f requirements.txt ]; then
  pip install -r requirements.txt
elif [ -f pyproject.toml ]; then
  pip install .
else
  echo 'No requirements.txt or pyproject.toml found.' >&2
  exit 1
fi
if [ -f manage.py ]; then
  python manage.py migrate --noinput
fi
echo 'Python app is ready.'
`,
	"php": `if [ -f composer.json ]; then
  if ! command -v composer >/dev/null 2>&1; then
    echo 'Composer is required for this PHP project.' >&2
    exit 1
  fi
  composer install --no-dev --prefer-dist --optimize-autoloader --no-interaction
fi
if command -v systemctl >/dev/null 2>&1; then
  for svc in $(systemctl list-unit-files --type=service 2>/dev/null | awk '/php.*fpm.*service/ {print $1}'); do
    sudo systemctl reload "$svc" 2>/dev/null || true
  done
fi
echo 'PHP files deployed.'
`,
	"static": `if [ -f package.json ]; then
  npm ci
  npm run build --if-present
else
  echo 'Static files are ready.'
fi
`,
}

func GenerateTemplate(in DeployTemplateInput) (DeployTemplateResult, error) {
	in, err := normalizeTemplateInput(in)
	if err != nil {
		return DeployTemplateResult{}, err
	}
	spec, _ := stackSpec(in.Stack)
	return DeployTemplateResult{
		WorkflowPath: ".github/workflows/daystack-deploy.yml",
		Workflow:     buildWorkflowTemplate(in, spec),
		ScriptPath:   "deploy.sh",
		Script:       buildTemplateScript(in, spec),
	}, nil
}

func templateRepoDir(in DeployTemplateInput) string {
	base := deployBasePath(in.TargetPath, in.RootFolder)
	if in.Mode == "managed" {
		return path.Join(base, "repo")
	}
	return base
}

func templateRepoLabel(in DeployTemplateInput) string {
	if strings.TrimSpace(in.Repository) == "" {
		return "owner/repo"
	}
	return in.Repository
}

func buildWorkflowTemplate(in DeployTemplateInput, spec StackSpec) string {
	repoDir := templateRepoDir(in)
	repoLabel := templateRepoLabel(in)
	var b strings.Builder
	b.WriteString("name: Deploy " + spec.Label + " to server\n\n")
	b.WriteString("on:\n  push:\n    branches:\n      - " + in.Branch + "\n  workflow_dispatch:\n\n")
	b.WriteString("concurrency:\n  group: deploy-" + in.RootFolder + "\n  cancel-in-progress: false\n\n")
	b.WriteString("jobs:\n  deploy:\n    runs-on: ubuntu-latest\n")
	b.WriteString("    env:\n      DEPLOY_STACK: " + in.Stack + "\n      DEPLOY_MODE: " + in.Mode + "\n")
	b.WriteString("    steps:\n      - name: Pull latest code and run deploy.sh on server\n")
	b.WriteString("        uses: appleboy/ssh-action@v1.0.3\n")
	b.WriteString("        with:\n")
	b.WriteString("          host: ${{ secrets.DEPLOY_HOST }}\n")
	b.WriteString("          username: ${{ secrets.DEPLOY_USER }}\n")
	b.WriteString("          key: ${{ secrets.DEPLOY_SSH_KEY }}\n")
	b.WriteString("          script_stop: true\n")
	b.WriteString("          script: |\n")
	b.WriteString("            set -euo pipefail\n")
	b.WriteString("            cd " + shQuote(repoDir) + "\n")
	b.WriteString("            git fetch --prune origin " + shQuote(in.Branch) + "\n")
	b.WriteString("            git checkout -B " + shQuote(in.Branch) + " " + shQuote("origin/"+in.Branch) + "\n")
	b.WriteString("            bash deploy.sh\n\n")
	b.WriteString("# Daystack does not set up the server.\n")
	b.WriteString("# On the server, clone " + repoLabel + " into " + repoDir + ".\n")
	b.WriteString("# Add DEPLOY_HOST, DEPLOY_USER and DEPLOY_SSH_KEY as GitHub repository secrets.\n")
	return b.String()
}

func uniqueMarker(body, base string) string {
	marker := base
	for strings.Contains(body, marker) {
		marker += "_X"
	}
	return marker
}

func buildTemplateScript(in DeployTemplateInput, spec StackSpec) string {
	stackBody := stackTemplateCommands[in.Stack]
	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\nset -u\n")
	b.WriteString(`if [ "${DAYSTACK_TIMEOUT_GUARD:-}" != "1" ] && command -v timeout >/dev/null 2>&1; then
  export DAYSTACK_TIMEOUT_GUARD=1
  exec timeout 300 bash "$0" "$@"
fi
`)
	b.WriteString(deployEnvPreamble())
	b.WriteString("APP_NAME=" + shQuote(in.RootFolder) + "\n")
	b.WriteString("BASE=" + shQuote(deployBasePath(in.TargetPath, in.RootFolder)) + "\n")
	b.WriteString("HEALTH_CHECK_URL=" + shQuote(in.HealthCheckURL) + "\n")
	b.WriteString(fmt.Sprintf("KEEP_RELEASES=%d\n", in.KeepReleases))
	b.WriteString("BEFORE_FILE=\"/tmp/daystack-deploy-before-$$.sh\"\n")
	b.WriteString("AFTER_FILE=\"/tmp/daystack-deploy-after-$$.sh\"\n")
	b.WriteString(deployLockPreamble(lockPathFor(in.TargetPath, in.RootFolder)))
	b.WriteString(`trap 'rm -f "$BEFORE_FILE" "$AFTER_FILE"; if [ -n "${LOCK_DIR:-}" ]; then rmdir "$LOCK_DIR" 2>/dev/null || true; fi' EXIT
`)
	beforeMarker := uniqueMarker(in.BeforeScript, "DAYSTACK_BEFORE_END")
	afterMarker := uniqueMarker(in.AfterScript, "DAYSTACK_AFTER_END")
	b.WriteString("cat > \"$BEFORE_FILE\" <<'" + beforeMarker + "'\n")
	b.WriteString(in.BeforeScript)
	if !strings.HasSuffix(in.BeforeScript, "\n") {
		b.WriteString("\n")
	}
	b.WriteString(beforeMarker + "\n")
	b.WriteString("cat > \"$AFTER_FILE\" <<'" + afterMarker + "'\n")
	b.WriteString(in.AfterScript)
	if !strings.HasSuffix(in.AfterScript, "\n") {
		b.WriteString("\n")
	}
	b.WriteString(afterMarker + "\n")
	b.WriteString(deployHealthHelper())
	b.WriteString(deployAtomicSymlinkHelper())
	b.WriteString(deployRunScriptHelper())
	if in.Mode == "managed" {
		b.WriteString(templateManagedBody(stackBody))
	} else {
		b.WriteString(templateSimpleBody(stackBody))
	}
	_ = spec
	return b.String()
}

func templateSimpleBody(stackBody string) string {
	var b strings.Builder
	b.WriteString(`APP_DIR="$BASE"
if [ ! -d "$APP_DIR" ]; then
  echo "App folder was not found: $APP_DIR" >&2
  exit 1
fi
cd "$APP_DIR"
export DEPLOY_PATH="$APP_DIR"
export RELEASE_PATH="$APP_DIR"
run_script "Before deploy" "$BEFORE_FILE" "$APP_DIR" || { echo 'Before deploy script failed. Nothing was built or updated.' >&2; exit 1; }
(
  set -e
`)
	b.WriteString(stackBody)
	b.WriteString(`) || { echo 'Stack build failed. The app was not updated.' >&2; exit 1; }
run_script "After deploy" "$AFTER_FILE" "$APP_DIR" || { echo 'After deploy script failed.' >&2; exit 1; }
if ! health_check; then
  echo 'Health check failed after deploy.' >&2
  exit 1
fi
echo "Deploy complete in $APP_DIR"
`)
	return b.String()
}

func templateManagedBody(stackBody string) string {
	var b strings.Builder
	b.WriteString(`SOURCE_DIR="$(pwd -P)"
RELEASES="$BASE/releases"
SHARED="$BASE/shared"
CURRENT="$BASE/current"
RELEASE_ID="$(date -u +%Y%m%d-%H%M%S)-$$"
RELEASE_DIR="$RELEASES/$RELEASE_ID"
mkdir -p "$RELEASES" "$SHARED/storage"
if [ -e "$RELEASE_DIR" ]; then
  echo "Release folder already exists: $RELEASE_DIR" >&2
  exit 1
fi
export DEPLOY_PATH="$BASE"
export RELEASE_PATH="$RELEASE_DIR"
export CURRENT_PATH="$CURRENT"
BEFORE_DIR="$BASE"
if [ -d "$CURRENT" ]; then
  BEFORE_DIR="$CURRENT"
fi
run_script "Before deploy" "$BEFORE_FILE" "$BEFORE_DIR" || { echo 'Before deploy script failed. No release was created.' >&2; exit 1; }
mkdir -p "$RELEASE_DIR"
if ! cp -a "$SOURCE_DIR/." "$RELEASE_DIR/"; then
  rm -rf "$RELEASE_DIR"
  echo 'Could not copy the repository into the release folder.' >&2
  exit 1
fi
rm -rf "$RELEASE_DIR/.git"
if [ -d "$RELEASE_DIR/storage" ] && [ ! -L "$RELEASE_DIR/storage" ]; then
  mkdir -p "$SHARED/storage"
  cp -a "$RELEASE_DIR/storage/." "$SHARED/storage/" 2>/dev/null || true
  rm -rf "$RELEASE_DIR/storage"
fi
mkdir -p "$SHARED/storage"
if [ ! -e "$RELEASE_DIR/storage" ]; then
  ln -s "$SHARED/storage" "$RELEASE_DIR/storage" || true
fi
(
  cd "$RELEASE_DIR"
  set -e
`)
	b.WriteString(stackBody)
	b.WriteString(`) || { rm -rf "$RELEASE_DIR"; echo 'Stack build failed. The current release was not changed.' >&2; exit 1; }
run_script "After deploy" "$AFTER_FILE" "$RELEASE_DIR" || { rm -rf "$RELEASE_DIR"; echo 'After deploy script failed. The current release was not changed.' >&2; exit 1; }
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
`)
	return b.String()
}
