import { useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import { useCachedQuery } from "../../lib/cache";
import { toast } from "../../lib/toast";
import type {
  DeployKeyResult,
  DeployRecord,
  DeployRelease,
  DeployResult,
  DeployStack,
  DeployStatus,
  DeployTemplateInput,
  DeployTemplateResult,
  DeployZipScan,
  GitHubTestResult,
  ServerRecord,
} from "../../lib/types";
import { Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";

type SourceKind = "" | "zip" | "github";
type DeployMode = "simple" | "managed";

const DEFAULT_STACKS: DeployStack[] = [
  { id: "laravel", label: "Laravel", description: "PHP framework with Artisan, queues and migrations.", icon: "layers" },
  { id: "nextjs", label: "Next.js", description: "React framework with server rendering or static export.", icon: "globe" },
  { id: "wordpress", label: "WordPress", description: "PHP content sites, themes and plugins.", icon: "edit" },
  { id: "go", label: "Go", description: "Compiled Go binary or web service.", icon: "terminal" },
  { id: "rust", label: "Rust", description: "Compiled Cargo binary or web service.", icon: "gear" },
  { id: "rails", label: "Ruby on Rails", description: "Ruby web app with migrations and assets.", icon: "notes" },
  { id: "spring", label: "Spring Boot", description: "Java or Kotlin service built with Maven or Gradle.", icon: "bolt" },
  { id: "dotnet", label: ".NET", description: "ASP.NET Core app published with dotnet.", icon: "code" },
  { id: "node", label: "Node.js", description: "JavaScript or TypeScript server and npm scripts.", icon: "package" },
  { id: "python", label: "Python", description: "Django, Flask, FastAPI or other WSGI apps.", icon: "activity" },
  { id: "php", label: "PHP", description: "Plain PHP apps and Composer projects.", icon: "code" },
  { id: "static", label: "Static site", description: "Prebuilt HTML, CSS and browser assets.", icon: "file" },
];

function formatBytes(size: number): string {
  if (size <= 0) return "—";
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / (1024 * 1024)).toFixed(1)} MB`;
}

function formatWhen(value: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(
    date.getHours(),
  )}:${pad(date.getMinutes())}`;
}

function ScriptField(props: {
  label: string;
  value: string;
  placeholder: string;
  hint: string;
  onChange: (value: string) => void;
}) {
  return (
    <label className="dp-script-field">
      <span className="dp-field-head">
        <strong>{props.label}</strong>
        <span className="dp-field-badge">bash · 5 minute timeout</span>
      </span>
      <textarea
        className="dp-script-editor"
        value={props.value}
        placeholder={props.placeholder}
        spellCheck={false}
        rows={7}
        wrap="off"
        onChange={(event) => props.onChange(event.target.value)}
      />
      <span className="dp-field-hint">{props.hint}</span>
    </label>
  );
}

export default function ServerDeploy(props: { server: ServerRecord; reloadKey?: number }) {
  const serverId = props.server.id;
  const query = useCachedQuery<DeployStatus>(
    `server:${serverId}:deploy`,
    () => api.deployStatus(serverId),
    props.reloadKey ?? 0,
  );
  const status = query.data ?? null;
  const loading = query.loading;
  const stacks = status?.stacks?.length ? status.stacks : DEFAULT_STACKS;
  const deployments = status?.deployments ?? [];
  const releases = status?.releases ?? [];
  const github = status?.github ?? { connected: false, login: "" };

  const [source, setSource] = useState<SourceKind>("");
  const [stack, setStack] = useState("laravel");
  const [mode, setMode] = useState<DeployMode>("managed");
  const [targetPath, setTargetPath] = useState("/var/www");
  const [rootFolder, setRootFolder] = useState("app");
  const [beforeScript, setBeforeScript] = useState("");
  const [afterScript, setAfterScript] = useState("");
  const [healthCheckUrl, setHealthCheckUrl] = useState("");
  const [keepReleases, setKeepReleases] = useState(5);
  const [zipScan, setZipScan] = useState<DeployZipScan | null>(null);
  const [repository, setRepository] = useState("");
  const [branch, setBranch] = useState("main");
  const [isPrivate, setIsPrivate] = useState(false);
  const [githubToken, setGithubToken] = useState("");
  const [deployKey, setDeployKey] = useState<DeployKeyResult | null>(null);
  const [keyFeedback, setKeyFeedback] = useState<{ tone: "ok" | "error" | "info"; text: string } | null>(null);
  const [templates, setTemplates] = useState<DeployTemplateResult | null>(null);
  const [busy, setBusy] = useState("");
  const [result, setResult] = useState<DeployResult | null>(null);
  const [historyOutput, setHistoryOutput] = useState<DeployRecord | null>(null);
  const [rollbackTarget, setRollbackTarget] = useState<DeployRelease | null>(null);

  useEffect(() => {
    setTemplates(null);
  }, [stack, mode, repository, branch, targetPath, rootFolder, beforeScript, afterScript, healthCheckUrl, keepReleases]);

  const stackSpec = stacks.find((item) => item.id === stack) ?? stacks[0];
  const basePath = `${targetPath.trim().replace(/\/+$/, "")}/${rootFolder.trim() || "app"}`;
  const zipReady = Boolean(
    zipScan &&
      zipScan.path &&
      stack &&
      /^\/[A-Za-z0-9._/@+-]+$/.test(targetPath.trim() || "/") &&
      /^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(rootFolder.trim()),
  );
  const templateReady = Boolean(
    stack &&
      /^\/[A-Za-z0-9._/@+-]+$/.test(targetPath.trim() || "/") &&
      /^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(rootFolder.trim()) &&
      (repository.trim() === "" || /^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/.test(repository.trim())) &&
      /^[A-Za-z0-9._/-]+$/.test(branch.trim() || "main"),
  );

  const releaseGroups = useMemo(() => {
    const map = new Map<string, { targetPath: string; rootFolder: string; releases: DeployRelease[] }>();
    for (const release of releases) {
      const key = `${release.targetPath}|${release.rootFolder}`;
      const group = map.get(key) ?? {
        targetPath: release.targetPath,
        rootFolder: release.rootFolder,
        releases: [],
      };
      group.releases.push(release);
      map.set(key, group);
    }
    return [...map.values()];
  }, [releases]);

  async function chooseZip() {
    setBusy("pick-zip");
    try {
      const scan = await api.pickDeployZip();
      if (!scan || !scan.path) return;
      setZipScan(scan);
      if (scan.stack) setStack(scan.stack);
      if (scan.suggestedFolder) setRootFolder(scan.suggestedFolder);
      toast(`Detected ${scan.stackLabel || "archive"} (${scan.fileCount} files)`);
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function rescanZip() {
    if (!zipScan) return;
    setBusy("pick-zip");
    try {
      const scan = await api.scanDeployZip(zipScan.path);
      setZipScan(scan);
      if (scan.stack) setStack(scan.stack);
      if (scan.suggestedFolder) {
        setRootFolder((current) =>
          !current || current === zipScan.suggestedFolder ? scan.suggestedFolder : current,
        );
      }
      toast(scan.stackLabel ? `Detected ${scan.stackLabel}` : "Archive scanned");
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function runZipDeploy() {
    if (!zipScan || !zipReady) return;
    setBusy("deploy");
    setResult(null);
    try {
      const response = await api.deployZip(serverId, {
        sourcePath: zipScan.path,
        targetPath: targetPath.trim(),
        rootFolder: rootFolder.trim(),
        stack,
        mode,
        beforeScript,
        afterScript,
        healthCheckUrl: healthCheckUrl.trim(),
        keepReleases,
      });
      setResult(response);
      if (response.success) toast(response.message || "Deploy complete");
      else toast(response.message || "Deploy failed", { tone: "error" });
      await query.revalidate();
    } catch (e) {
      const message = errorMessage(e);
      setResult({
        success: false,
        message,
        output: "",
        exitCode: -1,
        release: "",
      });
      toast(message, { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function connectGitHub() {
    if (!githubToken.trim()) {
      toast("Enter a GitHub token first", { tone: "error" });
      return;
    }
    setBusy("github-connect");
    try {
      const next = await api.connectGitHub(githubToken.trim());
      setGithubToken("");
      await query.revalidate();
      toast(`Connected to GitHub as @${next.login}`);
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function disconnectGitHub() {
    setBusy("github-connect");
    try {
      await api.disconnectGitHub();
      await query.revalidate();
      toast("Disconnected from GitHub");
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function generateDeployKey() {
    const repo = repository.trim();
    setBusy("key");
    setKeyFeedback(null);
    try {
      const key = await api.generateDeployKey(
        repo,
        repo ? `${repo.split("/")[1] || "repo"}-daystack` : "Daystack deploy key",
      );
      setDeployKey(key);
      if (github.connected && repo) {
        try {
          await api.addGitHubDeployKey(repo, key.publicKey, key.title);
          setKeyFeedback({
            tone: "ok",
            text: `Deploy key generated and added to ${repo} via GitHub API (read-only).`,
          });
        } catch (e) {
          setKeyFeedback({
            tone: "error",
            text: `Key generated, but automatic add failed: ${errorMessage(e)} Use the manual steps below.`,
          });
        }
      } else {
        setKeyFeedback({
          tone: "info",
          text: "Deploy key generated. Copy the public key to GitHub using the manual steps below.",
        });
      }
    } catch (e) {
      setKeyFeedback({ tone: "error", text: errorMessage(e) });
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function addKeyViaAPI() {
    if (!deployKey || !repository.trim()) {
      toast("Generate a deploy key and enter a repository first", { tone: "error" });
      return;
    }
    setBusy("key-add");
    setKeyFeedback(null);
    try {
      await api.addGitHubDeployKey(repository.trim(), deployKey.publicKey, deployKey.title);
      setKeyFeedback({
        tone: "ok",
        text: `Deploy key added to ${repository.trim()} via GitHub API (read-only).`,
      });
    } catch (e) {
      setKeyFeedback({ tone: "error", text: errorMessage(e) });
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function savePrivateKey() {
    if (!deployKey) return;
    setBusy("key-save");
    try {
      const path = await api.saveDeployKey(deployKey.privateKey, repository.trim());
      if (path) toast(`Saved private key to ${path}`);
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function testGitHubConnection() {
    if (!repository.trim()) {
      toast("Enter a repository like owner/repo first", { tone: "error" });
      return;
    }
    setBusy("github-test");
    setKeyFeedback(null);
    try {
      const check: GitHubTestResult = await api.testGitHubConnection(
        repository.trim(),
        deployKey?.publicKey ?? "",
      );
      setKeyFeedback({ tone: check.ok ? "ok" : "error", text: check.message });
      toast(check.message, { tone: check.ok ? "success" : "error" });
    } catch (e) {
      const message = errorMessage(e);
      setKeyFeedback({ tone: "error", text: message });
      toast(message, { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function generateTemplates() {
    if (!templateReady) return;
    setBusy("template");
    try {
      const input: DeployTemplateInput = {
        stack,
        mode,
        repository: repository.trim(),
        branch: branch.trim() || "main",
        targetPath: targetPath.trim(),
        rootFolder: rootFolder.trim(),
        beforeScript,
        afterScript,
        healthCheckUrl: healthCheckUrl.trim(),
        keepReleases,
      };
      const generated = await api.deployTemplate(input);
      setTemplates(generated);
      toast("Workflow and deploy.sh templates generated");
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function runRollback(target: DeployRelease) {
    setBusy("rollback");
    setResult(null);
    try {
      const response = await api.deployRollback(
        serverId,
        target.targetPath,
        target.rootFolder,
        target.release,
      );
      setResult(response);
      if (response.success) toast(response.message || `Rolled back to ${target.release}`);
      else toast(response.message || "Rollback failed", { tone: "error" });
      await query.revalidate();
    } catch (e) {
      const message = errorMessage(e);
      setResult({ success: false, message, output: "", exitCode: -1, release: target.release });
      toast(message, { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function copyText(text: string, label: string) {
    try {
      await navigator.clipboard.writeText(text);
      toast(`${label} copied`);
    } catch {
      toast("Could not copy", { tone: "error" });
    }
  }

  const stackLabelFor = (id: string) => stacks.find((item) => item.id === id)?.label ?? id;
  const successCount = deployments.filter((item) => item.status === "success").length;

  if (loading && !status) {
    return (
      <div className="dp-page">
        <div className="ws-loading">
          <Spinner size={18} /> Reading deploy history…
        </div>
      </div>
    );
  }

  return (
    <div className="dp-page">
      {query.error && <div className="form-error">{query.error}</div>}

      <section className="dp-hero">
        <div className="dp-hero-main">
          <span className="dp-hero-mark" aria-hidden="true">
            <Icon name="upload" size={22} />
          </span>
          <div className="dp-hero-text">
            <div className="dp-hero-title-row">
              <h2>Deploy</h2>
              <span className="ws-chip accent">{props.server.name}</span>
              <span className={`ws-chip ${github.connected ? "ok" : "off"}`}>
                <Icon name="link" size={11} /> {github.connected ? `GitHub @${github.login}` : "GitHub optional"}
              </span>
            </div>
            <p>Ship an app from a zip or set up automatic deploys from GitHub. Deploys run inside this connected server.</p>
          </div>
        </div>
        <div className="dp-hero-stats">
          <div className="dp-stat">
            <span>Deployments</span>
            <strong>{deployments.length}</strong>
          </div>
          <div className="dp-stat">
            <span>Successful</span>
            <strong>{successCount}</strong>
          </div>
          <div className="dp-stat">
            <span>Releases</span>
            <strong>{releases.length}</strong>
          </div>
        </div>
      </section>

      {result && (
        <section className={`dp-result ${result.success ? "ok" : "error"}`} role="status">
          <div className="dp-result-head">
            <span className="dp-result-icon">
              <Icon name={result.success ? "check" : "warning"} size={18} />
            </span>
            <div className="dp-result-text">
              <h3>{result.success ? "Deploy complete" : "Deploy failed"}</h3>
              <p>{result.message}</p>
            </div>
            <button
              type="button"
              className="icon-button"
              aria-label="Dismiss deploy result"
              onClick={() => setResult(null)}
            >
              <Icon name="close" size={14} />
            </button>
          </div>
          <div className="dp-result-meta">
            <span className={`dp-badge ${result.success ? "ok" : "failed"}`}>
              {result.success ? "success" : "failed"}
            </span>
            <span className="ws-chip">{result.exitCode === 0 ? "Exit code 0" : `Exit code ${result.exitCode}`}</span>
            {result.release && <span className="ws-chip accent">Release {result.release}</span>}
            {result.deployment && (
              <span className="ws-chip">
                {stackLabelFor(result.deployment.stack)} · {result.deployment.mode}
              </span>
            )}
          </div>
          {result.output && (
            <div className="dp-result-output">
              <span>Deploy output</span>
              <pre className="dp-code">{result.output}</pre>
            </div>
          )}
        </section>
      )}

      <section className="dp-section">
        <div className="dp-step-head">
          <span className="dp-step-number">1</span>
          <div>
            <h3>Choose a source</h3>
            <p>Start with where your app files come from.</p>
          </div>
        </div>
        <div className="dp-source-grid">
          <button
            type="button"
            className={`dp-source-card ${source === "zip" ? "selected" : ""}`}
            onClick={() => setSource("zip")}
            aria-pressed={source === "zip"}
          >
            <span className="dp-source-icon">
              <Icon name="package" size={21} />
            </span>
            <span className="dp-source-body">
              <span className="dp-source-title-row">
                <strong>Local zip</strong>
                {source === "zip" && <span className="ws-chip accent">Selected</span>}
              </span>
              <span className="dp-source-desc">
                Choose a zip file, detect its stack, pick target path and root folder, then upload and run deploy scripts inside this server.
              </span>
              <span className="dp-source-points">
                <span><Icon name="check" size={12} /> Scan &amp; auto-detect stack</span>
                <span><Icon name="check" size={12} /> Unzip on server</span>
              </span>
            </span>
          </button>
          <button
            type="button"
            className={`dp-source-card ${source === "github" ? "selected" : ""}`}
            onClick={() => setSource("github")}
            aria-pressed={source === "github"}
          >
            <span className="dp-source-icon github">
              <Icon name="code" size={21} />
            </span>
            <span className="dp-source-body">
              <span className="dp-source-title-row">
                <strong>GitHub repository</strong>
                {source === "github" && <span className="ws-chip accent">Selected</span>}
              </span>
              <span className="dp-source-desc">
                Auto-deploy on push with a workflow and deploy.sh template per stack. Daystack does not configure the server.
              </span>
              <span className="dp-source-points">
                <span><Icon name="check" size={12} /> .github/workflows template</span>
                <span><Icon name="check" size={12} /> Deploy-key steps</span>
              </span>
            </span>
          </button>
        </div>
      </section>

      {source === "zip" && (
        <section className="dp-section">
          <div className="dp-step-head">
            <span className="dp-step-number">2</span>
            <div>
              <h3>Zip archive</h3>
              <p>Choose a zip and scan it to detect the stack before uploading.</p>
            </div>
          </div>
          <div className="dp-card">
            {!zipScan ? (
              <div className="dp-upload-empty">
                <span className="dp-upload-icon">
                  <Icon name="upload" size={22} />
                </span>
                <strong>Choose a .zip archive</strong>
                <p>The file is scanned locally first; nothing is uploaded until you press Upload &amp; deploy.</p>
                <button
                  type="button"
                  className="btn primary"
                  onClick={() => void chooseZip()}
                  disabled={busy === "pick-zip"}
                >
                  {busy === "pick-zip" ? <Spinner size={14} /> : <Icon name="folder" size={14} />}
                  Choose zip file
                </button>
              </div>
            ) : (
              <div className="dp-scan">
                <div className="dp-scan-head">
                  <span className="dp-file-icon">
                    <Icon name="package" size={20} />
                  </span>
                  <div className="dp-scan-title">
                    <strong>{zipScan.name}</strong>
                    <span>
                      {formatBytes(zipScan.size)} · {zipScan.fileCount} files
                      {zipScan.archiveRoot ? ` · archive root ${zipScan.archiveRoot}` : ""}
                    </span>
                  </div>
                  <div className="dp-scan-actions">
                    <button
                      type="button"
                      className="btn secondary small"
                      onClick={() => void rescanZip()}
                      disabled={busy === "pick-zip"}
                    >
                      {busy === "pick-zip" ? <Spinner size={12} /> : <Icon name="refresh" size={13} />}
                      Rescan
                    </button>
                    <button
                      type="button"
                      className="btn ghost small"
                      onClick={() => void chooseZip()}
                      disabled={busy === "pick-zip"}
                    >
                      Change zip
                    </button>
                  </div>
                </div>
                <div className={`dp-detected-stack ${zipScan.stack ? "found" : ""}`}>
                  <Icon name={zipScan.stack ? "check" : "info"} size={15} />
                  <div>
                    <strong>
                      {zipScan.stackLabel ? `Detected ${zipScan.stackLabel}` : "Stack not detected — choose one below"}
                    </strong>
                    {zipScan.detectedSignals.length > 0 && (
                      <span>{zipScan.detectedSignals.join(" · ")}</span>
                    )}
                  </div>
                </div>
              </div>
            )}
          </div>
        </section>
      )}

      {source === "github" && (
        <section className="dp-section">
          <div className="dp-step-head">
            <span className="dp-step-number">2</span>
            <div>
              <h3>GitHub repository</h3>
              <p>Daystack generates the workflow and deploy script; it does not connect to or change the server.</p>
            </div>
          </div>
          <div className="dp-card dp-github-card">
            <div className="dp-form-grid">
              <label className="field">
                <span>Repository</span>
                <input
                  className="text-input mono"
                  value={repository}
                  onChange={(event) => setRepository(event.target.value)}
                  placeholder="owner/repo"
                  aria-label="GitHub repository"
                  spellCheck={false}
                />
              </label>
              <label className="field">
                <span>Branch</span>
                <input
                  className="text-input mono"
                  value={branch}
                  onChange={(event) => setBranch(event.target.value)}
                  placeholder="main"
                  aria-label="Deploy branch"
                  spellCheck={false}
                />
              </label>
            </div>

            <label className="dp-check">
              <input
                type="checkbox"
                checked={isPrivate}
                onChange={(event) => setIsPrivate(event.target.checked)}
              />
              <span>
                <strong>This repository is private</strong>
                <small>Show read-only deploy-key setup steps and automatic GitHub API support.</small>
              </span>
            </label>

            <div className="dp-github-connect">
              <div className="dp-subhead">
                <Icon name="link" size={15} />
                <span>GitHub connection</span>
                <span className={`ws-chip ${github.connected ? "ok" : "off"}`}>
                  {github.connected ? `Connected as @${github.login}` : "Not connected"}
                </span>
              </div>
              <p className="dp-muted">
                Optional — connect a personal access token to add deploy keys with the API and
                test repository access. Manual steps below always work.
              </p>
              {github.connected ? (
                <div className="dp-connected-row">
                  <span>
                    <Icon name="key" size={13} /> Connected as <strong>@{github.login}</strong>
                  </span>
                  <button
                    type="button"
                    className="btn secondary small"
                    onClick={() => void disconnectGitHub()}
                    disabled={busy === "github-connect"}
                  >
                    {busy === "github-connect" && <Spinner size={12} />} Disconnect
                  </button>
                </div>
              ) : (
                <form
                  className="dp-token-form"
                  onSubmit={(event) => {
                    event.preventDefault();
                    void connectGitHub();
                  }}
                >
                  <input
                    type="password"
                    className="text-input"
                    value={githubToken}
                    onChange={(event) => setGithubToken(event.target.value)}
                    placeholder="Personal access token (repo scope)"
                    aria-label="GitHub personal access token"
                    autoComplete="off"
                  />
                  <button
                    type="submit"
                    className="btn secondary"
                    disabled={busy === "github-connect" || !githubToken.trim()}
                  >
                    {busy === "github-connect" ? <Spinner size={13} /> : <Icon name="link" size={13} />}
                    Connect GitHub
                  </button>
                </form>
              )}
            </div>

            {isPrivate && (
              <div className="dp-deploykey">
                <div className="dp-subhead">
                  <Icon name="key" size={15} />
                  <span>Private repository deploy key</span>
                  <button
                    type="button"
                    className="btn secondary small"
                    onClick={() => void generateDeployKey()}
                    disabled={busy === "key"}
                  >
                    {busy === "key" ? <Spinner size={12} /> : <Icon name="key" size={13} />}
                    {deployKey ? "Generate new key" : "Generate deploy key"}
                  </button>
                </div>
                <p className="dp-muted">
                  A deploy key lets the server pull this private repository read-only. Daystack
                  generates the key pair for you.
                </p>
                {deployKey && (
                  <div className="dp-key-panel">
                    <div className="dp-key-row">
                      <span>Public key</span>
                      <button
                        type="button"
                        className="btn ghost small"
                        onClick={() => void copyText(deployKey.publicKey, "Public key")}
                      >
                        <Icon name="copy" size={13} /> Copy public key
                      </button>
                    </div>
                    <pre className="dp-key-value" aria-label="Generated public key">
                      {deployKey.publicKey}
                    </pre>
                    <div className="dp-key-meta">
                      <span>{deployKey.title}</span>
                      <span className="mono">{deployKey.fingerprint}</span>
                    </div>
                    <div className="dp-key-actions">
                      {github.connected && repository.trim() && (
                        <button
                          type="button"
                          className="btn secondary small"
                          onClick={() => void addKeyViaAPI()}
                          disabled={busy === "key-add"}
                        >
                          {busy === "key-add" ? <Spinner size={12} /> : <Icon name="link" size={13} />}
                          Add deploy key to GitHub
                        </button>
                      )}
                      <button
                        type="button"
                        className="btn ghost small"
                        onClick={() => void savePrivateKey()}
                        disabled={busy === "key-save"}
                      >
                        {busy === "key-save" ? <Spinner size={12} /> : <Icon name="download" size={13} />}
                        Save matching private key
                      </button>
                    </div>
                  </div>
                )}
                {keyFeedback && (
                  <div className={`dp-feedback ${keyFeedback.tone}`} role="status">
                    <Icon
                      name={keyFeedback.tone === "ok" ? "check" : keyFeedback.tone === "error" ? "warning" : "info"}
                      size={14}
                    />
                    <span>{keyFeedback.text}</span>
                  </div>
                )}
                <ol className="dp-steps">
                  <li>
                    <strong>Copy the public key</strong> above.
                  </li>
                  <li>
                    On GitHub open the repository, then <strong>Settings → Deploy keys → Add deploy key</strong>.
                  </li>
                  <li>
                    Paste the key, add a title, leave <strong>Allow write access</strong> off
                    (add read-only), then click <strong>Add key</strong>.
                  </li>
                  <li>
                    Put the matching private key on your server manually (for example{" "}
                    <span className="mono">~/.ssh/daystack_deploy</span>, chmod 600). Daystack does
                    not configure the server.
                  </li>
                  <li>
                    Click <strong>Test connection</strong> to verify repository access and the deploy key.
                  </li>
                </ol>
                <div className="dp-steps-actions">
                  <button
                    type="button"
                    className="btn secondary small"
                    onClick={() => void testGitHubConnection()}
                    disabled={busy === "github-test" || !repository.trim()}
                  >
                    {busy === "github-test" ? <Spinner size={12} /> : <Icon name="shield" size={13} />}
                    Test connection
                  </button>
                </div>
              </div>
            )}
          </div>
        </section>
      )}

      {source && (
        <>
          <section className="dp-section">
            <div className="dp-step-head">
              <span className="dp-step-number">3</span>
              <div>
                <h3>Stack &amp; deploy target</h3>
                <p>Pick the framework, deploy type, and folder on this server.</p>
              </div>
            </div>
            <div className="dp-card">
              <div className="dp-subhead">
                <Icon name="layers" size={15} />
                <span>Stack</span>
                <span className="dp-hint">
                  {source === "zip" && zipScan?.stack
                    ? `Detected ${zipScan.stackLabel || stack} in the zip — you can override it`
                    : "12 supported stacks with ready templates"}
                </span>
              </div>
              <div className="dp-stack-grid">
                {stacks.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    className={`dp-stack-card ${stack === item.id ? "selected" : ""}`}
                    aria-pressed={stack === item.id}
                    onClick={() => setStack(item.id)}
                  >
                    <span className="dp-stack-icon">
                      <Icon name={item.icon} size={16} />
                    </span>
                    <span className="dp-stack-text">
                      <strong>{item.label}</strong>
                      <small>{item.description}</small>
                    </span>
                    {stack === item.id && (
                      <span className="dp-stack-check">
                        <Icon name="check" size={12} />
                      </span>
                    )}
                  </button>
                ))}
              </div>

              <div className="dp-subhead">
                <Icon name="server" size={15} />
                <span>Deploy type</span>
              </div>
              <div className="dp-mode-grid">
                <button
                  type="button"
                  className={`dp-mode-card ${mode === "managed" ? "selected" : ""}`}
                  aria-pressed={mode === "managed"}
                  onClick={() => setMode("managed")}
                >
                  <span className="dp-mode-icon">
                    <Icon name="layers" size={18} />
                  </span>
                  <span className="dp-mode-text">
                    <strong>
                      Managed releases <em>Recommended</em>
                    </strong>
                    <span>
                      Creates <code>releases/&lt;time&gt;</code>, keeps{" "}
                      <code>shared/storage</code>, and switches <code>current</code> atomically
                      after a successful release. Easy rollback from history.
                    </span>
                  </span>
                </button>
                <button
                  type="button"
                  className={`dp-mode-card ${mode === "simple" ? "selected" : ""}`}
                  aria-pressed={mode === "simple"}
                  onClick={() => setMode("simple")}
                >
                  <span className="dp-mode-icon">
                    <Icon name="folder" size={18} />
                  </span>
                  <span className="dp-mode-text">
                    <strong>Simple direct</strong>
                    <span>
                      Extracts files directly into the target folder. Faster for small sites; no
                      releases or automatic rollback.
                    </span>
                  </span>
                </button>
              </div>

              <div className="dp-form-grid">
                <label className="field">
                  <span>Target path</span>
                  <input
                    className="text-input mono"
                    value={targetPath}
                    onChange={(event) => setTargetPath(event.target.value)}
                    placeholder="/var/www"
                    aria-label="Target path"
                    spellCheck={false}
                  />
                </label>
                <label className="field">
                  <span>Root folder name</span>
                  <input
                    className="text-input mono"
                    value={rootFolder}
                    onChange={(event) => setRootFolder(event.target.value)}
                    placeholder="myapp"
                    aria-label="Root folder name"
                    spellCheck={false}
                  />
                </label>
              </div>
              <div className={`dp-path-preview ${mode}`}>
                <span className="dp-path-icon">
                  <Icon name="folder" size={16} />
                </span>
                <div>
                  <span>{mode === "managed" ? "Managed layout" : "Direct target"}</span>
                  <strong className="mono">
                    {mode === "managed" ? `${basePath}/current` : basePath}
                  </strong>
                  <small>
                    {mode === "managed"
                      ? `${basePath}/releases/ · ${basePath}/shared/storage/ · current symlink switched atomically`
                      : "Files are copied over this folder in place; create backups in Before deploy if needed"}
                  </small>
                </div>
              </div>
            </div>
          </section>

          <section className="dp-section">
            <div className="dp-step-head">
              <span className="dp-step-number">4</span>
              <div>
                <h3>Scripts &amp; safeguards</h3>
                <p>Two custom scripts run inside the server; no middle script is needed.</p>
              </div>
            </div>
            <div className="dp-card">
              <div className="dp-subhead">
                <Icon name="terminal" size={15} />
                <span>Custom scripts</span>
                <span className="dp-hint">Exactly two — Before deploy and After deploy</span>
              </div>
              <div className="dp-scripts-grid">
                <ScriptField
                  label="Before deploy"
                  value={beforeScript}
                  onChange={setBeforeScript}
                  placeholder="#!/usr/bin/env bash&#10;# Runs inside the server before files are released.&#10;echo 'Preparing deploy...'"
                  hint="Runs inside the server before the new release is activated. Good for backups or maintenance mode."
                />
                <ScriptField
                  label="After deploy"
                  value={afterScript}
                  onChange={setAfterScript}
                  placeholder="#!/usr/bin/env bash&#10;# Runs inside the new release after files are unpacked.&#10;echo 'Finishing deploy...'"
                  hint="Runs after files are unpacked and before the health check. Good for migrations or cache clears."
                />
              </div>

              <div className="dp-safeguards">
                <div className="dp-safeguard">
                  <span>Timeout</span>
                  <strong>5 minutes</strong>
                  <small>Applies to the deploy script.</small>
                </div>
                <div className="dp-safeguard">
                  <span>Environment</span>
                  <strong>production</strong>
                  <small>APP_ENV, NODE_ENV and RAILS_ENV set.</small>
                </div>
                <div className="dp-safeguard">
                  <span>Deploy lock</span>
                  <strong>One at a time</strong>
                  <small>Concurrent deploys to the same folder are blocked.</small>
                </div>
                <div className="dp-safeguard">
                  <span>Failure state</span>
                  <strong>Recorded</strong>
                  <small>Status, message and output stay in history.</small>
                </div>
              </div>

              <div className="dp-form-grid">
                <label className="field">
                  <span>
                    Health check URL <small>optional</small>
                  </span>
                  <input
                    className="text-input mono"
                    value={healthCheckUrl}
                    onChange={(event) => setHealthCheckUrl(event.target.value)}
                    placeholder="https://example.com/health"
                    aria-label="Health check URL"
                    spellCheck={false}
                  />
                  <small className="dp-field-hint">
                    Checked after deploy; a failed check rolls managed releases back.
                  </small>
                </label>
                <label className="field">
                  <span>Keep releases</span>
                  <input
                    type="number"
                    min={1}
                    max={20}
                    value={keepReleases}
                    disabled={mode === "simple"}
                    onChange={(event) =>
                      setKeepReleases(Math.max(1, Math.min(50, Number(event.target.value) || 1)))
                    }
                    aria-label="Keep releases"
                  />
                  <small className="dp-field-hint">
                    {mode === "managed"
                      ? "Older release folders beyond this limit are pruned after success."
                      : "Used by managed releases only."}
                  </small>
                </label>
              </div>
            </div>
          </section>

          {source === "zip" && (
            <section className="dp-section">
              <div className="dp-step-head">
                <span className="dp-step-number">5</span>
                <div>
                  <h3>Upload &amp; deploy</h3>
                  <p>Daystack uploads the zip, unzips it on the server, then runs your scripts inside the server.</p>
                </div>
              </div>
              <div className="dp-launch-card">
                <div className="dp-launch-summary">
                  <Icon name="upload" size={18} />
                  <div>
                    <strong>
                      {stackSpec?.label || stack} · {mode === "managed" ? "Managed releases" : "Simple direct"}
                    </strong>
                    <span className="mono">{mode === "managed" ? `${basePath}/current` : basePath}</span>
                  </div>
                </div>
                <button
                  type="button"
                  className="btn primary"
                  onClick={() => void runZipDeploy()}
                  disabled={!zipReady || busy === "deploy"}
                >
                  {busy === "deploy" ? <Spinner size={14} /> : <Icon name="upload" size={14} />}
                  {busy === "deploy" ? "Uploading and deploying…" : "Upload & deploy"}
                </button>
              </div>
              {!zipReady && (
                <p className="dp-launch-hint">
                  Choose a zip and fill in a valid target path and root folder name.
                </p>
              )}
            </section>
          )}

          {source === "github" && (
            <section className="dp-section">
              <div className="dp-step-head">
                <span className="dp-step-number">5</span>
                <div>
                  <h3>GitHub Actions templates</h3>
                  <p>
                    Commit both files and push to <span className="mono">{branch.trim() || "main"}</span>.
                    The workflow pulls on the server and executes <span className="mono">deploy.sh</span> inside it.
                  </p>
                </div>
              </div>
              <div className="dp-launch-card">
                <div className="dp-launch-summary">
                  <Icon name="code" size={18} />
                  <div>
                    <strong>
                      {stackSpec?.label || stack} · {mode === "managed" ? "Managed releases" : "Simple direct"}
                    </strong>
                    <span>
                      {repository.trim() || "owner/repo"} · .github/workflows/daystack-deploy.yml + deploy.sh
                    </span>
                  </div>
                </div>
                <button
                  type="button"
                  className="btn primary"
                  onClick={() => void generateTemplates()}
                  disabled={!templateReady || busy === "template"}
                >
                  {busy === "template" ? <Spinner size={14} /> : <Icon name="sparkle" size={14} />}
                  Generate templates
                </button>
              </div>
              {templates && (
                <div className="dp-template-grid">
                  <article className="dp-template-card">
                    <div className="dp-template-head">
                      <span>
                        <Icon name="code" size={14} /> {templates.workflowPath}
                      </span>
                      <button
                        type="button"
                        className="btn ghost small"
                        onClick={() => void copyText(templates.workflow, "Workflow")}
                      >
                        <Icon name="copy" size={13} /> Copy workflow
                      </button>
                    </div>
                    <pre className="dp-code" aria-label="GitHub workflow template">
                      {templates.workflow}
                    </pre>
                  </article>
                  <article className="dp-template-card">
                    <div className="dp-template-head">
                      <span>
                        <Icon name="terminal" size={14} /> {templates.scriptPath}
                      </span>
                      <button
                        type="button"
                        className="btn ghost small"
                        onClick={() => void copyText(templates.script, "deploy.sh")}
                      >
                        <Icon name="copy" size={13} /> Copy deploy.sh
                      </button>
                    </div>
                    <pre className="dp-code" aria-label="deploy.sh template">
                      {templates.script}
                    </pre>
                  </article>
                </div>
              )}
            </section>
          )}
        </>
      )}

      <section className="dp-section">
        <div className="dp-step-head">
          <span className="dp-step-icon">
            <Icon name="clock" size={16} />
          </span>
          <div>
            <h3>
              Recent deployments <span className="ws-count">{deployments.length}</span>
            </h3>
            <p>Every deploy attempt, its state, output and managed release history.</p>
          </div>
          <div className="dp-head-tools">
            {query.refreshing && <Spinner size={13} />}
            <button
              type="button"
              className="icon-button"
              title="Refresh deployments"
              aria-label="Refresh deployments"
              onClick={() => void query.revalidate()}
            >
              <Icon name="refresh" size={15} />
            </button>
          </div>
        </div>

        {releaseGroups.length > 0 && (
          <div className="dp-release-groups">
            {releaseGroups.map((group) => (
              <div className="dp-release-group" key={`${group.targetPath}|${group.rootFolder}`}>
                <div className="dp-release-head">
                  <span>
                    <Icon name="layers" size={14} /> {group.targetPath}/{group.rootFolder}
                  </span>
                  <span className="ws-chip accent">
                    {group.releases.find((item) => item.active)?.release || "No active release"}
                  </span>
                </div>
                <div className="dp-release-list">
                  {group.releases.map((release) => (
                    <div
                      className={`dp-release-row ${release.active ? "active" : ""}`}
                      key={release.id}
                    >
                      <span className="mono">{release.release}</span>
                      <span className="dp-release-state">
                        {release.active ? (
                          <span className="dp-badge ok">Current</span>
                        ) : (
                          <span className="dp-muted">{formatWhen(release.createdAt)}</span>
                        )}
                      </span>
                      {!release.active && (
                        <button
                          type="button"
                          className="btn secondary small"
                          disabled={busy === "rollback"}
                          onClick={() => setRollbackTarget(release)}
                        >
                          <Icon name="refresh" size={13} /> Rollback
                        </button>
                      )}
                    </div>
                  ))}
                </div>
              </div>
            ))}
          </div>
        )}

        {deployments.length === 0 ? (
          <div className="dp-card dp-empty">
            <Icon name="upload" size={20} />
            <strong>No deployments yet</strong>
            <p>Choose a source above to ship your first release.</p>
          </div>
        ) : (
          <div className="dp-history-list">
            {deployments.map((deployment) => (
              <article className="dp-history-row" key={deployment.id}>
                <span className={`dp-status-dot ${deployment.status}`} />
                <div className="dp-history-main">
                  <div className="dp-history-title">
                    <strong>
                      {stackLabelFor(deployment.stack)} · {deployment.rootFolder}
                    </strong>
                    <span className={`dp-badge ${deployment.status}`}>{deployment.status}</span>
                    <span className="ws-chip">{deployment.mode}</span>
                    <span className="ws-chip">{deployment.source}</span>
                  </div>
                  <p className="dp-history-path mono">
                    {deployment.targetPath}/{deployment.rootFolder}
                    {deployment.mode === "managed" ? "/current" : ""}
                    {deployment.repository ? ` · ${deployment.repository}` : ""}
                  </p>
                  <p className="dp-history-msg">{deployment.message}</p>
                </div>
                <div className="dp-history-meta">
                  <span>{formatWhen(deployment.createdAt)}</span>
                  <button
                    type="button"
                    className="btn ghost small"
                    onClick={() => setHistoryOutput(deployment)}
                  >
                    <Icon name="file" size={13} /> Output
                  </button>
                </div>
              </article>
            ))}
          </div>
        )}
      </section>

      {historyOutput && (
        <Modal
          title={`Deployment output — ${historyOutput.rootFolder}`}
          onClose={() => setHistoryOutput(null)}
          wide
          footer={
            <button type="button" className="btn secondary" onClick={() => setHistoryOutput(null)}>
              Close
            </button>
          }
        >
          <div className="dp-output-modal">
            <div className="dp-output-summary">
              <span className={`dp-badge ${historyOutput.status}`}>{historyOutput.status}</span>
              <span>{stackLabelFor(historyOutput.stack)}</span>
              <span>{historyOutput.mode}</span>
              <span className="mono">
                {historyOutput.targetPath}/{historyOutput.rootFolder}
              </span>
              {historyOutput.release && <span className="mono">release {historyOutput.release}</span>}
            </div>
            <pre className="dp-code">{historyOutput.output || "No output recorded."}</pre>
          </div>
        </Modal>
      )}

      {rollbackTarget && (
        <ConfirmDialog
          title={`Roll back to ${rollbackTarget.release}?`}
          message={
            <p>
              Switch <span className="mono">{rollbackTarget.targetPath}/{rollbackTarget.rootFolder}/current</span>{" "}
              to release <span className="mono">{rollbackTarget.release}</span>? The current
              release stays in releases/ and can be rolled forward again.
            </p>
          }
          confirmLabel="Roll back"
          onConfirm={async () => {
            const target = rollbackTarget;
            setRollbackTarget(null);
            await runRollback(target);
          }}
          onClose={() => setRollbackTarget(null)}
        />
      )}
    </div>
  );
}
