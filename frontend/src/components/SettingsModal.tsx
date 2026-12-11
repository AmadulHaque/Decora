import { useEffect, useState } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import { formatDate } from "../lib/money";
import type { BackupInfo, SettingsMap } from "../lib/types";
import type { ThemeMode } from "../lib/theme";
import { ALL_SERVICES, SERVICE_META, type ServiceId } from "../lib/services";
import { formatSavedTime, getSavedAt, subscribeSaved } from "../lib/saved";
import { DEFAULT_BRAND_ICON } from "../lib/brand";
import { Icon, Modal, Spinner } from "./ui";

export type SettingsSection = "general" | "services" | "security" | "updates" | "backup";

const SECTIONS: { id: SettingsSection; label: string; icon: string }[] = [
  { id: "general", label: "General", icon: "gear" },
  { id: "services", label: "Services", icon: "layers" },
  { id: "security", label: "Security", icon: "shield" },
  { id: "updates", label: "Updates", icon: "download" },
  { id: "backup", label: "Backup", icon: "save" },
];

export default function SettingsModal(props: {
  i18n: I18n;
  settings: SettingsMap;
  themeMode: ThemeMode;
  version: string;
  initialSection?: SettingsSection;
  enabledServices: ServiceId[];
  onServicesChange: (services: ServiceId[]) => Promise<void>;
  onChange: (key: string, value: string) => Promise<void>;
  onThemeChange: (mode: ThemeMode) => void;
  onClose: () => void;
}) {
  const { t } = props.i18n;
  const [section, setSection] = useState<SettingsSection>(
    props.initialSection ?? "general",
  );

  return (
    <Modal
      title={t("settings.title")}
      onClose={props.onClose}
      className="settings-modal"
      wide
    >
      <nav className="settings-nav" aria-label="Settings sections">
        {SECTIONS.map((item) => (
          <button
            key={item.id}
            type="button"
            className={`nav-item ${section === item.id ? "active" : ""}`}
            onClick={() => setSection(item.id)}
          >
            <Icon name={item.icon} size={15} />
            <span>{item.label}</span>
          </button>
        ))}
      </nav>
      <div className="settings-content">
        {section === "general" && (
          <General
            i18n={props.i18n}
            settings={props.settings}
            themeMode={props.themeMode}
            version={props.version}
            onChange={props.onChange}
            onThemeChange={props.onThemeChange}
          />
        )}
        {section === "services" && (
          <Services
            enabled={props.enabledServices}
            onChange={props.onServicesChange}
          />
        )}
        {section === "security" && <Security />}
        {section === "updates" && <Updates i18n={props.i18n} version={props.version} />}
        {section === "backup" && <Backup i18n={props.i18n} />}
      </div>
    </Modal>
  );
}

function General(props: {
  i18n: I18n;
  settings: SettingsMap;
  themeMode: ThemeMode;
  version: string;
  onChange: (key: string, value: string) => Promise<void>;
  onThemeChange: (mode: ThemeMode) => void;
}) {
  const { t } = props.i18n;
  const settings = props.settings;
  const brandName = settings.brand_name || "Daystack";
  const brandIcon = settings.brand_icon || "";

  const [name, setName] = useState(brandName);
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");
  const [folder, setFolder] = useState("");
  const [savedAt, setSavedAt] = useState<number | null>(() => getSavedAt());

  useEffect(() => setName(settings.brand_name || "Daystack"), [settings.brand_name]);

  useEffect(() => {
    api
      .dataFolder()
      .then(setFolder)
      .catch(() => setFolder(""));
    return subscribeSaved(() => setSavedAt(getSavedAt()));
  }, []);

  async function saveName() {
    const next = name.trim() || "Daystack";
    if (next === brandName) return;
    try {
      await props.onChange("brand_name", next);
      setStatus("Saved");
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  async function pickIcon(file: File | undefined) {
    setError("");
    if (!file) return;
    if (!file.type.startsWith("image/")) {
      setError("Choose an image file (PNG, SVG, JPG).");
      return;
    }
    if (file.size > 512 * 1024) {
      setError("Icon must be smaller than 512 KB.");
      return;
    }
    const reader = new FileReader();
    reader.onload = async () => {
      try {
        await props.onChange("brand_icon", String(reader.result || ""));
        setStatus("Icon updated");
      } catch (e) {
        setError(errorMessage(e));
      }
    };
    reader.readAsDataURL(file);
  }

  return (
    <>
      <h3 className="settings-section-title">Appearance</h3>
      <p className="settings-section-hint">
        Choose how {brandName} looks. Match system follows your operating system.
      </p>
      <div className="theme-cards">
        {(
          [
            ["light", "sun", "Light"],
            ["dark", "moon", "Dark"],
            ["system", "monitor", "Match system"],
          ] as [ThemeMode, string, string][]
        ).map(([mode, icon, label]) => (
          <button
            key={mode}
            type="button"
            className={`theme-card ${props.themeMode === mode ? "active" : ""}`}
            onClick={() => props.onThemeChange(mode)}
          >
            <span className={`theme-swatch ${mode}`}>
              <span className="swatch-bar" />
            </span>
            <span>
              <Icon name={icon} size={13} /> {label}
            </span>
          </button>
        ))}
      </div>

      <div className="divider" />

      <h3 className="settings-section-title">Branding</h3>
      <p className="settings-section-hint">
        Name and icon are yours. They are used in the window title, Home, Settings and the
        favicon.
      </p>
      <div className="brand-row">
        <span className="brand-preview" style={{ width: 48, height: 48 }}>
          {brandIcon ? <img src={brandIcon} alt="" /> : <Icon name="layers" size={20} />}
        </span>
        <div className="field" style={{ flex: 1, minWidth: 0 }}>
          <span>App name</span>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            onBlur={() => void saveName()}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                (e.target as HTMLInputElement).blur();
              }
            }}
          />
        </div>
        <label className="btn secondary" style={{ cursor: "pointer" }}>
          <Icon name="upload" size={14} /> Change icon
          <input
            type="file"
            accept="image/*"
            hidden
            onChange={(e) => void pickIcon(e.target.files?.[0])}
          />
        </label>
        {brandIcon && (
          <button
            className="btn ghost"
            onClick={() => void props.onChange("brand_icon", "").then(() => setStatus("Icon reset"))}
          >
            Reset
          </button>
        )}
      </div>
      <div className="brand-hint">
        <span className="text-faint text-small">Default icon</span>
        <img src={DEFAULT_BRAND_ICON} alt="" className="brand-hint-icon" />
        {status && <span className="text-faint text-small">· {status}</span>}
      </div>
      {error && (
        <div className="form-error" style={{ marginTop: 10 }}>
          {error}
        </div>
      )}

      <div className="divider" />

      <div className="setting-row">
        <div>
          <div className="setting-label">Ask before quitting while tabs are open</div>
          <div className="setting-hint">
            Shows a confirmation when closing the window with service tabs open.
          </div>
        </div>
        <label className="switch">
          <input
            type="checkbox"
            checked={settings.confirm_quit !== "false"}
            onChange={(e) => props.onChange("confirm_quit", e.target.checked ? "true" : "false")}
          />
          <span />
        </label>
      </div>

      <div className="setting-row">
        <div>
          <div className="setting-label">Number format</div>
          <div className="setting-hint">How amounts are displayed. Currency stays ৳ BDT.</div>
        </div>
        <div className="segmented">
          <button
            className={settings.numerals !== "bn" ? "active" : ""}
            onClick={() => props.onChange("numerals", "latin")}
          >
            123
          </button>
          <button
            className={settings.numerals === "bn" ? "active" : ""}
            onClick={() => props.onChange("numerals", "bn")}
          >
            ১২৩
          </button>
        </div>
      </div>

      <div className="setting-row">
        <div>
          <div className="setting-label">About</div>
          <div className="setting-hint">
            {brandName} · {t("settings.version")} {props.version || "—"} · SQLite · offline
          </div>
        </div>
      </div>
      <div className="setting-row">
        <div className="setting-hint">{t("settings.dataNote")}</div>
      </div>

      <div className="divider" />

      <h3 className="settings-section-title">Data & saving</h3>
      <p className="settings-section-hint">
        Every action writes straight to SQLite before its toast appears. Notes autosave 700
        ms after you stop typing, and also on blur.
      </p>
      <div className="card saving-card">
        <div className="kv-list">
          <dt>Database</dt>
          <dd className="mono">{folder ? `${folder}/hisab.db` : "—"}</dd>
          <dt>Journal</dt>
          <dd>SQLite WAL · synchronous NORMAL</dd>
          <dt>Last save</dt>
          <dd>
            {savedAt ? formatSavedTime(savedAt) : "No changes yet this session"}
          </dd>
        </div>
      </div>
      <p className="text-faint text-small">
        Force quit keeps committed writes; only the last notes keystrokes (up to 700 ms) can
        be lost. Backups are manual snapshots in <span className="mono">backups/</span>;
        restore is manual.
      </p>
    </>
  );
}

function Services(props: {
  enabled: ServiceId[];
  onChange: (services: ServiceId[]) => Promise<void>;
}) {
  const [busy, setBusy] = useState<ServiceId | null>(null);
  const [error, setError] = useState("");

  async function toggle(id: ServiceId, on: boolean) {
    const next = new Set(props.enabled);
    if (on) next.add(id);
    else next.delete(id);
    if (next.size === 0) {
      setError("At least one service must stay enabled.");
      return;
    }
    setBusy(id);
    setError("");
    try {
      await props.onChange(ALL_SERVICES.filter((service) => next.has(service)));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(null);
    }
  }

  return (
    <>
      <h3 className="settings-section-title">Your services</h3>
      <p className="settings-section-hint">
        Choose which services appear on Home and in the tab menu. Only enabled services show
        up; you can change this at any time.
      </p>

      <div className="service-settings-list">
        {SERVICE_META.map((service) => {
          const checked = props.enabled.includes(service.id);
          const isLast = checked && props.enabled.length === 1;
          return (
            <div className={`service-settings-row service-${service.id}`} key={service.id}>
              <span className="service-settings-icon">
                <Icon name={service.icon} size={16} />
              </span>
              <div className="service-settings-main">
                <div className="setting-label">{service.label}</div>
                <div className="setting-hint">{service.description}</div>
              </div>
              {busy === service.id ? (
                <Spinner size={14} />
              ) : (
                <label
                  className="switch"
                  title={
                    isLast ? "At least one service must stay enabled" : undefined
                  }
                >
                  <input
                    type="checkbox"
                    checked={checked}
                    disabled={isLast}
                    aria-label={`Enable ${service.label}`}
                    onChange={(e) => void toggle(service.id, e.target.checked)}
                  />
                  <span />
                </label>
              )}
            </div>
          );
        })}
      </div>

      <p className="form-note" style={{ marginTop: 10 }}>
        At least one service must stay enabled. Disabled services are hidden from Home and
        their tabs close immediately; re-enabling brings them back.
      </p>
      {error && <div className="form-error">{error}</div>}
    </>
  );
}

function Security() {
  const [folder, setFolder] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    api
      .dataFolder()
      .then(setFolder)
      .catch((e) => setError(errorMessage(e)));
  }, []);

  async function reveal() {
    try {
      await api.revealDataFolder();
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  return (
    <>
      <h3 className="settings-section-title">Security</h3>
      <p className="settings-section-hint">
        Your data stays on this computer. There are no accounts, no cloud sync and no
        network calls.
      </p>

      <div className="card" style={{ marginBottom: 12 }}>
        <div className="panel-title">Local-only storage</div>
        <p className="text-muted text-small">
          Everything is stored in a SQLite database. Server and database credentials are
          stored locally too and are never returned by the app's API.
        </p>
        {folder && <div className="mono text-faint" style={{ marginTop: 8 }}>{folder}</div>}
        <button className="btn secondary small" style={{ marginTop: 10 }} onClick={reveal}>
          <Icon name="folder" size={13} /> Open data folder
        </button>
      </div>

      <div className="card">
        <div className="panel-title">App lock</div>
        <p className="text-muted text-small">
          PIN lock and database encryption are not part of this build. The data file is
          protected by your operating system user account. A PIN would add a gate to the UI,
          not encryption, so it has not been shipped as a security feature yet.
        </p>
      </div>

      {error && (
        <div className="form-error" style={{ marginTop: 12 }}>
          {error}
        </div>
      )}
    </>
  );
}

function Updates(props: { i18n: I18n; version: string }) {
  const { t } = props.i18n;
  return (
    <>
      <h3 className="settings-section-title">Updates</h3>
      <p className="settings-section-hint">
        This is a local desktop build. There is no automatic update feed configured.
      </p>

      <div className="card" style={{ marginBottom: 12 }}>
        <div className="kv-list">
          <dt>Current version</dt>
          <dd className="mono">{props.version || "dev"}</dd>
          <dt>Channel</dt>
          <dd>Local build</dd>
          <dt>Database</dt>
          <dd>SQLite migrations run automatically on launch</dd>
        </div>
      </div>

      <div className="card">
        <div className="panel-title">Installing a newer build</div>
        <p className="text-muted text-small">
          Install the new release the same way you installed this one. Your database and
          settings stay in the data folder and are picked up by the new build. Take a backup
          first from the Backup tab.
        </p>
      </div>

      <p className="text-faint text-small" style={{ marginTop: 12 }}>
        {t("settings.dataNote")}
      </p>
    </>
  );
}

function formatBytes(size: number): string {
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / (1024 * 1024)).toFixed(1)} MB`;
}

function Backup(props: { i18n: I18n }) {
  const { t, bengaliNumerals } = props.i18n;
  const [backups, setBackups] = useState<BackupInfo[]>([]);
  const [folder, setFolder] = useState("");
  const [working, setWorking] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  useEffect(() => {
    Promise.all([api.listBackups(), api.dataFolder()])
      .then(([list, dir]) => {
        setBackups(list);
        setFolder(dir);
      })
      .catch((e) => setError(errorMessage(e)))
      .finally(() => setLoading(false));
  }, []);

  async function backupNow() {
    setWorking(true);
    setError("");
    setMessage("");
    try {
      const info = await api.backupNow();
      setBackups((prev) => [info, ...prev]);
      setMessage(`Backup created: ${info.name}`);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setWorking(false);
    }
  }

  async function reveal() {
    try {
      await api.revealDataFolder();
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  return (
    <>
      <h3 className="settings-section-title">Backup</h3>
      <p className="settings-section-hint">
        Backups are consistent SQLite snapshots stored next to your database.
      </p>

      <div className="card" style={{ marginBottom: 12 }}>
        <div className="card-head">
          <div>
            <div className="panel-title" style={{ margin: 0 }}>
              Local backups
            </div>
            {folder && <div className="mono text-faint text-small">{folder}/backups</div>}
          </div>
          <div style={{ display: "flex", gap: 8 }}>
            <button className="btn secondary" onClick={reveal}>
              <Icon name="folder" size={13} /> Open folder
            </button>
            <button className="btn primary" onClick={backupNow} disabled={working}>
              {working ? <Spinner size={13} /> : <Icon name="save" size={13} />} Backup now
            </button>
          </div>
        </div>

        {message && <p className="text-small amount-positive">{message}</p>}
        {error && <div className="form-error">{error}</div>}

        {loading ? (
          <p className="text-muted text-small">{t("common.loading")}</p>
        ) : backups.length === 0 ? (
          <p className="text-muted text-small">
            No backups yet. Create the first snapshot with “Backup now”.
          </p>
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>File</th>
                  <th className="num">Size</th>
                  <th>Created</th>
                </tr>
              </thead>
              <tbody>
                {backups.slice(0, 8).map((backup) => (
                  <tr key={backup.path}>
                    <td className="mono">{backup.name}</td>
                    <td className="num muted">{formatBytes(backup.size)}</td>
                    <td className="muted">
                      {formatDate(backup.modTime?.slice(0, 10) || "", bengaliNumerals)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <div className="card">
        <div className="panel-title">Restore</div>
        <p className="text-muted text-small">
          Restore is manual in this build: quit the app, replace{" "}
          <span className="mono">hisab.db</span> (the database filename kept for data
          compatibility) in the data folder with a backup file, then relaunch. The automatic
          restore picker is still pending.
        </p>
      </div>
    </>
  );
}
