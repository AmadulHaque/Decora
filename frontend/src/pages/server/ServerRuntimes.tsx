import { useCallback, useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import { toast } from "../../lib/toast";
import type { RuntimeVersion, RuntimeVersionOption, RuntimesStatus } from "../../lib/types";
import { EmptyState, Icon, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";
import { useCachedQuery } from "../../lib/cache";

const RUNTIME_TABS = ["node", "bun", "go", "php"];

function sourceLabel(source: string): string {
  if (source === "managed") return "installed here";
  if (source === "nvm") return "nvm";
  return "system";
}

export default function ServerRuntimes(props: { serverId: string; reloadKey?: number }) {
  const [runtime, setRuntime] = useState("node");
  const [busy, setBusy] = useState("");
  const [options, setOptions] = useState<RuntimeVersionOption[]>([]);
  const [selectedVersion, setSelectedVersion] = useState("");
  const [nvmUser, setNvmUser] = useState("root");
  const [removeVersion, setRemoveVersion] = useState<RuntimeVersion | null>(null);

  const query = useCachedQuery<RuntimesStatus>(
    `server:${props.serverId}:runtimes`,
    () => api.runtimesStatus(props.serverId),
    props.reloadKey ?? 0,
  );
  const status = query.data ?? null;
  const loading = query.loading;
  const error = query.error;
  const load = query.revalidate;

  useEffect(() => {
    let active = true;
    api
      .availableRuntimeVersions("node")
      .then((list) => {
        if (active) setOptions(list);
      })
      .catch(() => {
        if (active) setOptions([]);
      });
    return () => {
      active = false;
    };
  }, []);

  const runtimes = status?.runtimes ?? [];
  const users = status?.users ?? ["root"];
  const current = runtimes.find((entry) => entry.runtime === runtime);
  const label = current?.label ?? runtime;
  const versions = useMemo(() => current?.versions ?? [], [current]);

  useEffect(() => {
    if (!status) return;
    if (!status.users.includes(nvmUser)) setNvmUser(status.users[0] ?? "root");
  }, [status, nvmUser]);

  useEffect(() => {
    if (!selectedVersion && options.length > 0) setSelectedVersion(options[0].version);
  }, [options, selectedVersion]);

  const act = useCallback(
    async (key: string, task: () => Promise<{ message: string }>) => {
      setBusy(key);
      try {
        const result = await task();
        toast(result.message || "Done");
        await load();
      } catch (e) {
        toast(errorMessage(e), { tone: "error" });
      } finally {
        setBusy("");
      }
    },
    [load],
  );

  function install() {
    const version = runtime === "node" ? selectedVersion : "";
    if (runtime === "node" && !version) {
      toast("Choose a version to install", { tone: "error" });
      return;
    }
    void act(`install:${runtime}`, () =>
      api.installRuntimeVersion(props.serverId, { runtime, version, user: nvmUser }),
    );
  }

  if (loading && !status) {
    return (
      <div className="svc-page">
        <div className="ws-loading">
          <Spinner size={18} /> Reading runtimes…
        </div>
      </div>
    );
  }

  if (error && !status) {
    return (
      <div className="svc-page">
        <div className="svc-card svc-empty-large">
          <EmptyState
            title="Could not read runtimes"
            hint={error}
            mark={<Icon name="shield" size={20} />}
            action={
              <button type="button" className="btn secondary" onClick={() => void load()}>
                Try again
              </button>
            }
          />
        </div>
      </div>
    );
  }

  return (
    <div className="svc-page">
      <div className="svc-subbar">
        <div className="segmented">
          {RUNTIME_TABS.map((id) => {
            const info = runtimes.find((entry) => entry.runtime === id);
            return (
              <button key={id} type="button" className={runtime === id ? "active" : ""} onClick={() => setRuntime(id)}>
                {info?.label ?? id}
                {info && (id === "node" || id === "bun") && info.versions.length > 0 && (
                  <span className="svc-tab-count">{info.versions.length}</span>
                )}
              </button>
            );
          })}
        </div>
        <div className="ws-grow" />
        {loading && <Spinner size={14} />}
      </div>

      {error && <div className="form-error">{error}</div>}

      <section className="ws-section">
        <div className="ws-section-head">
          <h3>Installed versions</h3>
        </div>
        {versions.length === 0 ? (
          <div className="svc-card svc-empty-large">
            <EmptyState
              title={`No ${label} version installed yet`}
              mark={<Icon name="code" size={20} />}
            />
          </div>
        ) : (
          <div className="svc-list">
            {versions.map((version) => (
              <div className="svc-row" key={`${version.source}:${version.version}:${version.path}`}>
                <div className="svc-row-main">
                  <div className="svc-row-title mono">{version.version}</div>
                  <div className="svc-row-meta">
                    {sourceLabel(version.source)}
                    {version.path ? ` · ${version.path}` : ""}
                  </div>
                </div>
                <div className="svc-row-actions">
                  {version.default && <span className="ws-chip ok">Default</span>}
                  <span className="ws-chip">{sourceLabel(version.source)}</span>
                  {version.source === "managed" && !version.default && (
                    <button
                      type="button"
                      className="btn ghost small"
                      disabled={busy === `default:${version.version}`}
                      onClick={() =>
                        void act(`default:${version.version}`, () =>
                          api.setRuntimeDefault(props.serverId, "node", version.version),
                        )
                      }
                    >
                      Set default
                    </button>
                  )}
                  {version.source === "managed" && (
                    <button
                      type="button"
                      className="icon-button small danger"
                      title={`Uninstall ${version.version}`}
                      onClick={() => setRemoveVersion(version)}
                    >
                      <Icon name="trash" size={14} />
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      <section className="ws-section">
        <div className="ws-section-head">
          <h3>Install a version</h3>
        </div>
        <div className="svc-card svc-card-pad">
          <div className="svc-install">
            {runtime === "node" ? (
              <>
                <select
                  className="text-input svc-select"
                  value={selectedVersion}
                  disabled={options.length === 0}
                  onChange={(event) => setSelectedVersion(event.target.value)}
                >
                  {options.length === 0 ? (
                    <option value="">Could not load versions</option>
                  ) : (
                    options.map((option) => (
                      <option key={option.version} value={option.version}>
                        {option.label}
                      </option>
                    ))
                  )}
                </select>
                <button
                  type="button"
                  className="btn primary"
                  disabled={busy === "install:node" || !selectedVersion}
                  onClick={install}
                >
                  {busy === "install:node" ? <Spinner size={13} /> : <Icon name="download" size={14} />} Install
                </button>
              </>
            ) : runtime === "bun" ? (
              <>
                <label className="svc-inline-field">
                  <span>Install for</span>
                  <select className="text-input svc-select" value={nvmUser} onChange={(event) => setNvmUser(event.target.value)}>
                    {users.map((user) => (
                      <option key={user} value={user}>
                        {user}
                      </option>
                    ))}
                  </select>
                </label>
                <button type="button" className="btn primary" disabled={busy === "install:bun"} onClick={install}>
                  {busy === "install:bun" ? <Spinner size={13} /> : <Icon name="download" size={14} />} Install Bun
                </button>
              </>
            ) : (
              <button type="button" className="btn primary" disabled={busy === `install:${runtime}`} onClick={install}>
                {busy === `install:${runtime}` ? <Spinner size={13} /> : <Icon name="download" size={14} />} Install {label}
              </button>
            )}
          </div>
        </div>
      </section>

      {runtime === "node" && (
        <section className="ws-section">
          <div className="ws-section-head">
            <h3>nvm</h3>
          </div>
          <div className="svc-card svc-card-pad">
            <div className="svc-install">
              <label className="svc-inline-field">
                <span>Install nvm for</span>
                <select className="text-input svc-select" value={nvmUser} onChange={(event) => setNvmUser(event.target.value)}>
                  {users.map((user) => (
                    <option key={user} value={user}>
                      {user === "root" ? "root (you)" : user}
                    </option>
                  ))}
                </select>
              </label>
              <button
                type="button"
                className="btn secondary"
                disabled={busy === `nvm:${nvmUser}`}
                onClick={() =>
                  void act(`nvm:${nvmUser}`, () => api.installNvm(props.serverId, nvmUser))
                }
              >
                {busy === `nvm:${nvmUser}` ? <Spinner size={13} /> : <Icon name="download" size={14} />} Install nvm
              </button>
            </div>
          </div>
        </section>
      )}

      {removeVersion && (
        <ConfirmDialog
          title={`Uninstall Node.js ${removeVersion.version}`}
          message={<p>This removes the installed files for this version. Other versions are not touched.</p>}
          confirmLabel="Uninstall version"
          danger
          onConfirm={async () => {
            const result = await api.uninstallRuntimeVersion(props.serverId, "node", removeVersion.version);
            toast(result.message || "Removed");
            await load();
          }}
          onClose={() => setRemoveVersion(null)}
        />
      )}
    </div>
  );
}
