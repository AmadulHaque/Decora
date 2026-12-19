package deploy

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

func mergeEnvLines(groups ...[]string) []string {
	order := []string{}
	values := map[string]string{}
	for _, group := range groups {
		for _, line := range group {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			idx := strings.Index(line, "=")
			if idx <= 0 {
				continue
			}
			key := line[:idx]
			if _, ok := values[key]; !ok {
				order = append(order, key)
			}
			values[key] = line[idx+1:]
		}
	}
	lines := make([]string, 0, len(order))
	for _, key := range order {
		lines = append(lines, key+"="+values[key])
	}
	return lines
}

func (r *deployRun) getCode(stepIndex int) error {
	if r.project.Source == "zip" {
		archiveRemote := r.tmpDir + "/archive.zip"
		if err := r.svc.remote.UploadDeployArchive(context.Background(), r.serverID, r.project.ZipPath, archiveRemote); err != nil {
			return fmt.Errorf("The zip file could not be uploaded: %w", err)
		}
		scan, err := ScanZip(r.project.ZipPath)
		if err != nil {
			return fmt.Errorf("The zip file could not be read: %w", err)
		}
		r.archiveRoot = scan.ArchiveRoot
		r.logStep(stepIndex, fmt.Sprintf("Uploaded %s (%d files).", r.project.ZipName, scan.FileCount))
		script := "set -u\n" +
			"ARCHIVE=" + shQuote(archiveRemote) + "\n" +
			"ARCHIVE_ROOT=" + shQuote(r.archiveRoot) + "\n" +
			"TMP_DIR=" + shQuote(r.tmpDir) + "\n" +
			deployExtractHelpers() +
			"extract_archive \"$TMP_DIR/src\" \"$TMP_DIR/extract\"\n"
		_, code, err := r.runRemoteScript(stepIndex, "code", script, r.timeoutSecs)
		if err != nil {
			return fmt.Errorf("Could not extract the zip file: %w", err)
		}
		if code != 0 {
			return errors.New("Could not extract the zip file. Check that unzip or python3 is installed on the server.")
		}
		return nil
	}

	url := "https://github.com/" + r.project.Repository + ".git"
	if r.project.Private {
		token, err := r.svc.storedGitHubToken()
		if err != nil {
			return err
		}
		if token == "" {
			return errors.New("Could not connect to GitHub. Check the deploy key and Test connection.")
		}
		url = "https://x-access-token:" + token + "@github.com/" + r.project.Repository + ".git"
		r.secrets = append(r.secrets, token)
	}
	r.logStep(stepIndex, "Cloning "+r.project.Repository+" ("+r.project.Branch+")…")
	script := "set -u\n" +
		"if ! command -v git >/dev/null 2>&1; then echo 'git is required on the server to deploy from GitHub.' >&2; exit 1; fi\n" +
		"rm -rf " + shQuote(r.tmpDir+"/src") + "\n" +
		"mkdir -p " + shQuote(r.tmpDir) + "\n" +
		"GIT_TERMINAL_PROMPT=0 git clone --depth 1 --single-branch --branch " + shQuote(r.project.Branch) + " " + shQuote(url) + " " + shQuote(r.tmpDir+"/src") + "\n" +
		"rm -rf " + shQuote(r.tmpDir+"/src/.git") + "\n"
	_, code, err := r.runRemoteScript(stepIndex, "code", script, r.timeoutSecs)
	if err != nil {
		return fmt.Errorf("Could not get the code: %w", err)
	}
	if code != 0 {
		if r.project.Private {
			return errors.New("Could not connect to GitHub. Check the deploy key and Test connection.")
		}
		return errors.New("Could not clone the repository. Check the repository URL and branch.")
	}
	return nil
}

func (r *deployRun) prepareVersion(stepIndex int) error {
	lock := deployLockPreamble(lockPathFor(r.project.TargetPath, r.project.RootFolder))
	if r.project.Mode == "managed" {
		r.releaseDir = r.base + "/releases/" + r.releaseID
		r.workDir = r.releaseDir
		storagePrep := ""
		storageLink := ""
		if r.project.Stack != "docker" {
			storagePrep = "if [ -d \"$RELEASE_DIR/storage\" ] && [ ! -L \"$RELEASE_DIR/storage\" ]; then\n  cp -a \"$RELEASE_DIR/storage/.\" \"$BASE/shared/storage/\" 2>/dev/null || true\n  rm -rf \"$RELEASE_DIR/storage\"\nfi\n"
			storageLink = "if [ ! -e \"$RELEASE_DIR/storage\" ]; then ln -s \"$BASE/shared/storage\" \"$RELEASE_DIR/storage\" || true; fi\n"
		}
		script := "set -e\n" +
			lock +
			deployPermissionsPreamble() +
			"BASE=" + shQuote(r.base) + "\n" +
			"STACK=" + shQuote(r.project.Stack) + "\n" +
			"RELEASE_ID=" + shQuote(r.releaseID) + "\n" +
			"RELEASE_DIR=" + shQuote(r.releaseDir) + "\n" +
			"TMP_SRC=" + shQuote(r.tmpDir+"/src") + "\n" +
			"ensure_deploy_dir \"$BASE/releases\"\n" +
			"ensure_deploy_dir \"$BASE/shared/storage\"\n" +
			"rm -rf \"$RELEASE_DIR\"\n" +
			"mkdir -p \"$RELEASE_DIR\"\n" +
			"cp -a \"$TMP_SRC\"/. \"$RELEASE_DIR\"/\n" +
			"rm -rf \"$RELEASE_DIR/.git\"\n" +
			storagePrep +
			"mkdir -p \"$BASE/shared/storage\"\n" +
			storageLink +
			"if [ -d \"$RELEASE_DIR/bootstrap/cache\" ]; then $SUDO chown -R \"$DEPLOY_USER\":\"$WEB_USER\" \"$RELEASE_DIR/bootstrap/cache\" 2>/dev/null || true; $SUDO chmod -R ug+rwX \"$RELEASE_DIR/bootstrap/cache\" 2>/dev/null || true; fi\n" +
			"apply_app_ownership \"$BASE\" \"$STACK\"\n"
		_, code, err := r.runRemoteScript(stepIndex, "prepare", script, r.timeoutSecs)
		if err != nil {
			return fmt.Errorf("Could not prepare the new version: %w", err)
		}
		if code != 0 {
			return errors.New("Could not prepare the new version. The current version was not changed.")
		}
	} else {
		r.workDir = r.base
		script := "set -e\n" +
			lock +
			deployPermissionsPreamble() +
			"BASE=" + shQuote(r.base) + "\n" +
			"STACK=" + shQuote(r.project.Stack) + "\n" +
			"TMP_SRC=" + shQuote(r.tmpDir+"/src") + "\n" +
			"ensure_deploy_dir \"$BASE\"\n" +
			"cp -a \"$TMP_SRC\"/. \"$BASE\"/\n" +
			"rm -rf \"$BASE/.git\"\n" +
			"apply_app_ownership \"$BASE\" \"$STACK\"\n"
		_, code, err := r.runRemoteScript(stepIndex, "prepare", script, r.timeoutSecs)
		if err != nil {
			return fmt.Errorf("Could not prepare the deployment folder: %w", err)
		}
		if code != 0 {
			return errors.New("Could not prepare the deployment folder.")
		}
	}

	envLines := mergeEnvLines(buildServiceEnv(r.project, r.base), r.env.Env)
	if len(envLines) > 0 && r.project.Stack != "docker" {
		envPath := r.base + "/.env"
		if r.project.Mode == "managed" {
			envPath = r.base + "/shared/.env"
		}
		result, err := r.svc.remote.Exec(context.Background(), r.serverID, "test -f "+shQuote(envPath)+" && echo yes || echo no")
		if err != nil {
			return fmt.Errorf("Could not check the .env file: %w", err)
		}
		if strings.TrimSpace(result.Output) == "yes" {
			r.logStep(stepIndex, "Existing .env kept unchanged.")
		} else {
			content := strings.Join(envLines, "\n") + "\n"
			if err := r.svc.remote.WriteDeployFile(context.Background(), r.serverID, envPath, []byte(content)); err != nil {
				return fmt.Errorf("Could not write the .env file: %w", err)
			}
			r.logStep(stepIndex, "Wrote "+envPath+" for attached services.")
		}
	}
	if r.project.Mode == "managed" {
		script := "if [ -f " + shQuote(r.base+"/shared/.env") + " ] && [ ! -e " + shQuote(r.releaseDir+"/.env") + " ]; then ln -s " + shQuote(r.base+"/shared/.env") + " " + shQuote(r.releaseDir+"/.env") + "; fi\n"
		_, _, _ = r.runRemoteCommand(stepIndex, script)
	}
	r.logStep(stepIndex, "Prepared "+r.workDir)
	return nil
}

func (r *deployRun) runBefore(stepIndex int) error {
	beforeDir := r.base
	if r.project.Mode == "managed" {
		beforeDir = r.base + "/current"
	}
	script := "set -u\n" +
		deployEnvPreamble() +
		"export APP_NAME=" + shQuote(r.project.RootFolder) + "\n" +
		"if [ -d " + shQuote(beforeDir) + " ]; then cd " + shQuote(beforeDir) + "; else cd " + shQuote(r.base) + "; fi\n" +
		r.project.BeforeScript + "\n"
	_, code, err := r.runRemoteScript(stepIndex, "before", script, r.timeoutSecs)
	if err != nil {
		return fmt.Errorf("The Before script could not run: %w", err)
	}
	if code == 124 {
		return errors.New(timeoutReason("Before script", r.timeoutSecs))
	}
	if code != 0 {
		return errors.New("The Before script failed. The log shows the exact error.")
	}
	return nil
}

func (r *deployRun) runBuild(stepIndex int) error {
	if r.project.Stack == "docker" {
		return r.dockerBuild(stepIndex)
	}
	script := "set -u\n" +
		deployEnvPreamble() +
		"export APP_NAME=" + shQuote(r.project.RootFolder) + "\n" +
		"cd " + shQuote(r.workDir) + "\n" +
		"set -e\n" +
		stackTemplateCommands[r.project.Stack] + "\n"
	_, code, err := r.runRemoteScript(stepIndex, "build", script, r.timeoutSecs)
	if err != nil {
		return fmt.Errorf("The build could not run: %w", err)
	}
	if code == 124 {
		return errors.New(timeoutReason("build", r.timeoutSecs))
	}
	if code != 0 {
		return errors.New("The build failed. The log shows the exact error.")
	}
	return nil
}

func (r *deployRun) runAfter(stepIndex int) error {
	script := "set -u\n" +
		deployEnvPreamble() +
		"export APP_NAME=" + shQuote(r.project.RootFolder) + "\n" +
		"cd " + shQuote(r.workDir) + "\n" +
		r.project.AfterScript + "\n"
	_, code, err := r.runRemoteScript(stepIndex, "after", script, r.timeoutSecs)
	if err != nil {
		return fmt.Errorf("The After script could not run: %w", err)
	}
	if code == 124 {
		return errors.New(timeoutReason("After script", r.timeoutSecs))
	}
	if code != 0 {
		return errors.New("The After script failed. The log shows the exact error.")
	}
	return nil
}

func (r *deployRun) runHealth(stepIndex int) error {
	script := "set -u\n" +
		"if ! command -v curl >/dev/null 2>&1; then echo 'curl is required for the health check.' >&2; exit 1; fi\n" +
		"curl -fsS --max-time 10 --retry 5 --retry-delay 2 " + shQuote(r.project.HealthCheckURL) + " >/dev/null\n"
	_, code, err := r.runRemoteScript(stepIndex, "health", script, 120)
	if err != nil {
		return fmt.Errorf("The health check could not run: %w", err)
	}
	if code != 0 {
		if r.project.Mode == "managed" {
			return errors.New("The site did not answer at the health check URL. The current version was not changed.")
		}
		return errors.New("The site did not answer at the health check URL.")
	}
	return nil
}

func (r *deployRun) runSwitch(stepIndex int) error {
	script := "set -e\n" +
		"BASE=" + shQuote(r.base) + "\n" +
		"RELEASE_ID=" + shQuote(r.releaseID) + "\n" +
		deployLockPreamble(lockPathFor(r.project.TargetPath, r.project.RootFolder)) +
		deployAtomicSymlinkHelper() +
		"CURRENT=\"$BASE/current\"\n" +
		"RELEASES=\"$BASE/releases\"\n"
	if r.project.Stack == "python" {
		script += "PREV=$(readlink \"$CURRENT\" 2>/dev/null || true)\n" +
			"if [ -n \"$PREV\" ]; then printf '%s' \"$PREV\" > " + shQuote(pythonPrevTargetFile(r.base)) + "; else rm -f " + shQuote(pythonPrevTargetFile(r.base)) + "; fi\n"
	}
	script += "ln -s \"releases/$RELEASE_ID\" \"$CURRENT.next\"\n" +
		"if ! replace_symlink \"$CURRENT.next\" \"$CURRENT\"; then\n" +
		"  rm -f \"$CURRENT.next\"\n" +
		"  echo 'Could not switch the current symlink.' >&2\n" +
		"  exit 1\n" +
		"fi\n" +
		"ACTIVE=\"$(readlink \"$CURRENT\" 2>/dev/null | awk -F/ '{print $NF}')\"\n" +
		"INDEX=0\n" +
		"for NAME in $(ls -1 \"$RELEASES\" 2>/dev/null | sort -r); do\n" +
		"  INDEX=$((INDEX + 1))\n" +
		"  if [ \"$INDEX\" -le " + fmt.Sprintf("%d", r.project.KeepReleases) + " ] || [ \"$NAME\" = \"$ACTIVE\" ] || [ \"$NAME\" = \"$RELEASE_ID\" ]; then\n" +
		"    continue\n" +
		"  fi\n" +
		"  rm -rf \"$RELEASES/$NAME\"\n" +
		"done\n" +
		"echo \"Release $RELEASE_ID is live at $CURRENT\"\n"
	_, code, err := r.runRemoteScript(stepIndex, "switch", script, r.timeoutSecs)
	if err != nil {
		return fmt.Errorf("Could not switch to the new version: %w", err)
	}
	if code != 0 {
		return errors.New("Could not switch to the new version. The old version is still live.")
	}
	return nil
}
