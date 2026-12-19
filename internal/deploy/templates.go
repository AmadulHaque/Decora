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
	"python": `if ! command -v python3 >/dev/null 2>&1; then
  echo 'Python 3 is required to deploy this Python app.' >&2
  exit 1
fi
if [ ! -d .venv ]; then
  python3 -m venv .venv || { echo 'Could not create the Python virtual environment. Install python3-venv on the server.' >&2; exit 1; }
fi
. .venv/bin/activate
python -m pip install --upgrade pip >/dev/null 2>&1 || true
if [ -f requirements.txt ]; then
  pip install -r requirements.txt || { echo 'Could not install the packages in requirements.txt.' >&2; exit 1; }
elif [ -f pyproject.toml ]; then
  if ! pip install . >/dev/null 2>&1; then
    DEPS=$(mktemp /tmp/decora-py-deps-XXXXXX 2>/dev/null || echo /tmp/decora-py-deps.txt)
    python - "$DEPS" <<'DECORA_PYPROJECT_DEPS'
import sys
try:
    import tomllib
except Exception:
    tomllib = None
deps = []
if tomllib:
    try:
        data = tomllib.load(open('pyproject.toml', 'rb'))
        project = data.get('project') or {}
        deps = list(project.get('dependencies') or [])
        poetry = ((data.get('tool') or {}).get('poetry') or {}).get('dependencies') or {}
        for name, value in poetry.items():
            if name.lower() == 'python':
                continue
            if isinstance(value, str):
                deps.append(name + (value if value[:1] in '=<>~^' else '==' + value))
            elif isinstance(value, dict) and value.get('version'):
                deps.append(name + value['version'])
            else:
                deps.append(name)
    except Exception:
        pass
clean = []
for dep in deps:
    dep = dep.strip()
    if not dep:
        continue
    if dep.startswith('^'):
        dep = '>=' + dep[1:]
    clean.append(dep)
open(sys.argv[1], 'w', encoding='utf-8').write('\n'.join(clean) + ('\n' if clean else ''))
DECORA_PYPROJECT_DEPS
    if [ -s "$DEPS" ] && pip install -r "$DEPS"; then
      rm -f "$DEPS"
    else
      rm -f "$DEPS"
      echo 'Could not install the Python project from pyproject.toml.' >&2
      exit 1
    fi
  fi
else
  echo 'No requirements.txt or pyproject.toml found.' >&2
  exit 1
fi
ENGINE=""
if grep -qiE 'fastapi|starlette' requirements.txt pyproject.toml Pipfile 2>/dev/null || grep -rqiE 'FastAPI\(|from fastapi|import fastapi' --include='*.py' --exclude-dir=.venv --exclude-dir=venv --exclude-dir=.git . 2>/dev/null; then
  ENGINE="uvicorn"
elif grep -qiE 'flask|django' requirements.txt pyproject.toml Pipfile 2>/dev/null || [ -f manage.py ] || grep -rqiE 'Flask\(|from flask|import flask' --include='*.py' --exclude-dir=.venv --exclude-dir=venv --exclude-dir=.git . 2>/dev/null; then
  ENGINE="gunicorn"
elif [ -f main.py ]; then
  ENGINE="uvicorn"
else
  ENGINE="gunicorn"
fi
if ! python -c "import $ENGINE" >/dev/null 2>&1; then
  pip install "$ENGINE" || { echo "Could not install $ENGINE in the project environment." >&2; exit 1; }
fi
echo "Python engine ready: $ENGINE"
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
	"docker": `if ! command -v docker >/dev/null 2>&1; then
  echo 'Docker is required on the server for Docker deploys.' >&2
  exit 1
fi
if [ -f docker-compose.yml ] || [ -f compose.yml ]; then
  docker compose build
elif [ -f Dockerfile ]; then
  docker build -t "$APP_NAME:latest" .
else
  echo 'No docker-compose.yml or Dockerfile found.' >&2
  exit 1
fi
echo 'Docker image build is ready.'
`,
}

func GenerateTemplate(in DeployTemplateInput) (DeployTemplateResult, error) {
	in, err := normalizeTemplateInput(in)
	if err != nil {
		return DeployTemplateResult{}, err
	}
	spec, _ := stackSpec(in.Stack)
	return DeployTemplateResult{
		WorkflowPath: ".github/workflows/decora-deploy.yml",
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

func buildWorkflowTemplate(in DeployTemplateInput, spec StackSpec) string {
	repoDir := templateRepoDir(in)
	var b strings.Builder
	b.WriteString("name: Deploy " + spec.Label + " to server\n\n")
	switch in.Trigger {
	case "tag":
		b.WriteString("on:\n  push:\n    tags:\n      - 'v*'\n  workflow_dispatch:\n\n")
	case "manual":
		b.WriteString("on:\n  workflow_dispatch:\n\n")
	default:
		b.WriteString("on:\n  push:\n    branches:\n      - " + in.Branch + "\n  workflow_dispatch:\n\n")
	}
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
	b.WriteString("            bash deploy.sh\n")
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
	b.WriteString(`if [ "${DECORA_TIMEOUT_GUARD:-}" != "1" ] && command -v timeout >/dev/null 2>&1; then
  export DECORA_TIMEOUT_GUARD=1
  exec timeout 300 bash "$0" "$@"
fi
`)
	b.WriteString(deployEnvPreamble())
	b.WriteString("APP_NAME=" + shQuote(in.RootFolder) + "\n")
	b.WriteString("BASE=" + shQuote(deployBasePath(in.TargetPath, in.RootFolder)) + "\n")
	b.WriteString("HEALTH_CHECK_URL=" + shQuote(in.HealthCheckURL) + "\n")
	b.WriteString(fmt.Sprintf("KEEP_RELEASES=%d\n", in.KeepReleases))
	b.WriteString("BEFORE_FILE=\"/tmp/decora-deploy-before-$$.sh\"\n")
	b.WriteString("AFTER_FILE=\"/tmp/decora-deploy-after-$$.sh\"\n")
	b.WriteString(deployLockPreamble(lockPathFor(in.TargetPath, in.RootFolder)))
	b.WriteString(`trap 'rm -f "$BEFORE_FILE" "$AFTER_FILE"; if [ -n "${LOCK_DIR:-}" ]; then rmdir "$LOCK_DIR" 2>/dev/null || true; fi' EXIT
`)
	beforeMarker := uniqueMarker(in.BeforeScript, "DECORA_BEFORE_END")
	afterMarker := uniqueMarker(in.AfterScript, "DECORA_AFTER_END")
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
if ! health_check; then
  rm -rf "$RELEASE_DIR"
  echo 'Health check failed before switching. The current version was not changed.' >&2
  exit 1
fi
ln -s "releases/$RELEASE_ID" "$CURRENT.next"
if ! replace_symlink "$CURRENT.next" "$CURRENT"; then
  rm -rf "$RELEASE_DIR"
  rm -f "$CURRENT.next"
  echo 'Could not switch the current symlink.' >&2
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
