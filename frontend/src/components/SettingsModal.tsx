import { useCallback, useEffect, useRef, useState } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import { formatDate } from "../lib/money";
import type { BackupInfo, FinanceSyncStatus, NotesSyncStatus, SettingsMap } from "../lib/types";
import type { ThemeMode } from "../lib/theme";
import { ALL_SERVICES, SERVICE_META, type ServiceId } from "../lib/services";
import { HAS_FINANCE } from "../lib/edition";
import { formatSavedTime, getSavedAt, subscribeSaved } from "../lib/saved";
import { DEFAULT_BRAND_ICON } from "../lib/brand";
import { Icon, Modal, Spinner } from "./ui";
import ConfirmDialog from "./ConfirmDialog";

export type SettingsSection =
  | "general"
  | "connection"
  | "services"
  | "backups"
  | "security"
  | "updates"
  | "backup";

const SECTIONS: { id: SettingsSection; label: string; icon: string }[] = [
  { id: "general", label: "General", icon: "gear" },
  { id: "connection", label: "Connection", icon: "link" },
  { id: "services", label: "Services", icon: "layers" },
  { id: "backups", label: "Backups", icon: "shield" },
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
            aria-label={item.label}
            title={item.label}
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
        {section === "connection" && <Connection />}
        {section === "services" && (
          <Services
            enabled={props.enabledServices}
            onChange={props.onServicesChange}
          />
        )}
        {section === "backups" && (
          <BackupsSettings settings={props.settings} onChange={props.onChange} />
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
  const settings = props.settings;
  const brandName = settings.brand_name || "Decora";
  const brandIcon = settings.brand_icon || "";

  const [name, setName] = useState(brandName);
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");
  const [folder, setFolder] = useState("");
  const [savedAt, setSavedAt] = useState<number | null>(() => getSavedAt());

  useEffect(() => setName(settings.brand_name || "Decora"), [settings.brand_name]);

  useEffect(() => {
    api
      .dataFolder()
      .then(setFolder)
      .catch(() => setFolder(""));
    return subscribeSaved(() => setSavedAt(getSavedAt()));
  }, []);

  async function saveName() {
    const next = name.trim() || "Decora";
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
        </div>
      </div>
      <div className="kv-list">
        <dt>App</dt>
        <dd>Decora</dd>
        <dt>Version</dt>
        <dd className="mono">{props.version || "dev"}</dd>
      </div>

      <div className="divider" />

      <h3 className="settings-section-title">Data & saving</h3>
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

      <div className="card" style={{ marginBottom: 12 }}>
        <div className="panel-title">Local-first storage</div>
        <p className="text-muted text-small">
          Everything is stored in a SQLite database. Server and database credentials are
          stored in the operating system keychain. The Google OAuth client secret and refresh
          token are also keychain-only, never stored in SQLite.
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

function connectionLabel(status: FinanceSyncStatus): string {
  switch (status.state) {
    case "local":
      return "Local only";
    case "disconnected":
      return "Not connected";
    case "synced":
      return "Synced";
    case "syncing":
      return "Syncing…";
    case "pending":
      return `${status.pending} change${status.pending === 1 ? "" : "s"} waiting`;
    case "offline":
      return "Offline — changes are queued";
    case "reconnect":
      return "Reconnect needed";
    case "error":
      return "Sync stopped — check the error";
    default:
      return status.connected ? status.state : "Not connected";
  }
}

function connectionTone(status: FinanceSyncStatus): "ok" | "warn" | "error" | "off" {
  switch (status.state) {
    case "synced":
      return "ok";
    case "syncing":
    case "pending":
    case "offline":
      return "warn";
    case "reconnect":
    case "error":
      return "error";
    default:
      return "off";
  }
}

function formatSyncTime(value: string): string {
  if (!value) return "Never";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

function openExternal(url: string) {
  const runtime = (window as unknown as { runtime?: { BrowserOpenURL?: (url: string) => void } }).runtime;
  if (runtime?.BrowserOpenURL) {
    runtime.BrowserOpenURL(url);
    return;
  }
  window.open(url, "_blank", "noopener,noreferrer");
}

function Connection() {
  return (
    <>
      <h3 className="settings-section-title">Connection</h3>
      {HAS_FINANCE && <FinanceConnection />}
      <NotesConnection />
    </>
  );
}

function FinanceConnection() {
  const [status, setStatus] = useState<FinanceSyncStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [clientId, setClientId] = useState("");
  const [clientSecret, setClientSecret] = useState("");
  const [sheetName, setSheetName] = useState("Decora Finance");
  const [busy, setBusy] = useState("");
  const [confirmDisconnect, setConfirmDisconnect] = useState(false);
  const initialized = useRef(false);

  const load = useCallback(async () => {
    try {
      const next = await api.financeStatus();
      setStatus(next);
      if (!initialized.current) {
        initialized.current = true;
        setClientId(next.clientId);
        setSheetName(next.sheetName || "Decora Finance");
      }
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    const timer = window.setInterval(() => {
      void load();
    }, 8000);
    return () => window.clearInterval(timer);
  }, [load]);

  async function saveConfig(): Promise<boolean> {
    setError("");
    setMessage("");
    if (!clientId.trim()) {
      setError("Enter the Google OAuth Client ID.");
      return false;
    }
    if (!clientSecret && !status?.secretStored) {
      setError("Enter the Google OAuth Client secret.");
      return false;
    }
    if (!sheetName.trim()) {
      setError("Enter the spreadsheet name.");
      return false;
    }
    setBusy("save");
    try {
      const next = await api.financeConfigure(clientId.trim(), clientSecret, sheetName.trim());
      setStatus(next);
      setClientSecret("");
      setMessage("Configuration saved.");
      return true;
    } catch (e) {
      setError(errorMessage(e));
      return false;
    } finally {
      setBusy("");
    }
  }

  async function connect() {
    setError("");
    setMessage("");
    if (!clientId.trim()) {
      setError("Enter the Google OAuth Client ID and secret, then save.");
      return;
    }
    if (!clientSecret && !status?.secretStored) {
      setError("Enter the Google OAuth Client secret, then save.");
      return;
    }
    if (!sheetName.trim()) {
      setError("Enter the spreadsheet name.");
      return;
    }
    setBusy("connect");
    setMessage("Waiting for Google sign-in in your browser…");
    try {
      if (clientId.trim() !== status?.clientId || clientSecret || sheetName.trim() !== (status?.sheetName || "Decora Finance")) {
        await api.financeConfigure(clientId.trim(), clientSecret, sheetName.trim());
      }
      const next = await api.financeConnect();
      setStatus(next);
      setClientSecret("");
      setMessage("Connected to Google Sheets.");
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy("");
    }
  }

  async function testConnection() {
    setBusy("test");
    setError("");
    setMessage("");
    try {
      setMessage(await api.financeTestConnection());
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy("");
    }
  }

  async function syncNow() {
    setBusy("sync");
    setError("");
    setMessage("");
    try {
      const next = await api.financeSyncNow();
      setStatus(next);
      setMessage("Sync complete.");
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy("");
    }
  }

  async function disconnect() {
    setBusy("disconnect");
    setError("");
    setMessage("");
    try {
      const next = await api.financeDisconnect();
      setStatus(next);
      setConfirmDisconnect(false);
      setMessage("Disconnected. The spreadsheet was left in Google Drive.");
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy("");
    }
  }

  async function chooseStorage(mode: "local" | "google") {
    if (!status || status.mode === mode) return;
    if (mode === "google" && !status.connected) {
      setError("Connect Google Sheets first.");
      return;
    }
    setBusy("storage");
    setError("");
    setMessage("");
    try {
      setStatus(await api.financeSetStorage(mode));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy("");
    }
  }

  const tone = status ? connectionTone(status) : "off";

  return (
    <>
      {error && <div className="form-error" style={{ marginBottom: 12 }}>{error}</div>}
      {message && <p className="text-small amount-positive" style={{ marginBottom: 12 }}>{message}</p>}

      <div className="conn-choices">
        <button
          type="button"
          className={`conn-choice ${status?.mode === "local" ? "active" : ""}`}
          onClick={() => void chooseStorage("local")}
          disabled={busy !== ""}
        >
          <span className="conn-choice-icon">
            <Icon name="save" size={16} />
          </span>
          <span className="conn-choice-main">
            <span className="conn-choice-title">This device</span>
          </span>
        </button>
        <button
          type="button"
          className={`conn-choice ${status?.mode === "google" ? "active" : ""}`}
          onClick={() => void chooseStorage("google")}
          disabled={busy !== "" || !status?.connected}
          title={status?.connected ? undefined : "Save the OAuth config and connect first"}
        >
          <span className="conn-choice-icon">
            <Icon name="globe" size={16} />
          </span>
          <span className="conn-choice-main">
            <span className="conn-choice-title">Google Sheets</span>
          </span>
        </button>
      </div>

      <div className="card conn-card">
        <div className="conn-status-row">
          <span className={`conn-state ${tone}`}>
            <span className={`status-dot ${tone === "ok" ? "" : tone === "off" ? "off" : tone}`} />
            {status ? connectionLabel(status) : "Loading…"}
          </span>
          <div className="ws-grow" />
          {loading && <Spinner size={14} />}
        </div>
        {status?.connected && (
          <dl className="kv-list conn-details">
            <dt>Account</dt>
            <dd>{status.email || "Google account"}</dd>
            <dt>Spreadsheet</dt>
            <dd>
              {status.sheetName}
              {status.sheetUrl && (
                <button type="button" className="link-button" onClick={() => openExternal(status.sheetUrl)}>
                  {" "}
                  · Open in Google Sheets
                </button>
              )}
            </dd>
            <dt>Last sync</dt>
            <dd>{formatSyncTime(status.lastSyncedAt)}</dd>
            <dt>Changes waiting</dt>
            <dd>{status.pending}</dd>
          </dl>
        )}
        {status?.error && <div className="form-error">{status.error}</div>}
        {status?.initError && <div className="form-error">{status.initError}</div>}
      </div>

      <div className="card conn-card">
        <div className="panel-title">Google OAuth client</div>
        <p className="text-muted text-small conn-help">
          In <strong>Google Cloud Console</strong>: create a project, enable the{" "}
          <strong>Google Sheets API</strong> and <strong>Google Drive API</strong>, open the{" "}
          <strong>OAuth consent screen</strong>, add the scope{" "}
          <span className="mono">https://www.googleapis.com/auth/drive.file</span>, and set its
          publishing status to <strong>In production</strong> (Testing expires refresh tokens
          after 7 days). Then create an <strong>OAuth client</strong> of type{" "}
          <strong>Desktop app</strong> and paste its Client ID and Client secret here.
        </p>

        <label className="field">
          <span>Google OAuth Client ID</span>
          <input
            className="text-input"
            value={clientId}
            placeholder="1234-abc.apps.googleusercontent.com"
            autoComplete="off"
            onChange={(event) => setClientId(event.target.value)}
          />
        </label>
        <label className="field">
          <span>Google OAuth Client secret</span>
          <input
            className="text-input"
            type="password"
            value={clientSecret}
            placeholder={status?.secretStored ? "Saved in the macOS Keychain" : "Paste the Client secret"}
            autoComplete="new-password"
            onChange={(event) => setClientSecret(event.target.value)}
          />
        </label>
        <label className="field">
          <span>Spreadsheet name</span>
          <input
            className="text-input"
            value={sheetName}
            placeholder="Decora Finance"
            onChange={(event) => setSheetName(event.target.value)}
          />
        </label>

        <div className="conn-actions">
          <button type="button" className="btn secondary" onClick={() => void saveConfig()} disabled={busy !== ""}>
            {busy === "save" && <Spinner size={13} />} Save config
          </button>
          <button type="button" className="btn primary" onClick={() => void connect()} disabled={busy !== ""}>
            {busy === "connect" && <Spinner size={13} />} {status?.connected ? "Reconnect" : "Connect"}
          </button>
          <button type="button" className="btn secondary" onClick={() => void testConnection()} disabled={busy !== ""}>
            {busy === "test" && <Spinner size={13} />} Test connection
          </button>
          <button
            type="button"
            className="btn secondary"
            onClick={() => void syncNow()}
            disabled={!status?.connected || busy !== ""}
          >
            {busy === "sync" ? <Spinner size={13} /> : <Icon name="refresh" size={13} />} Sync now
          </button>
          <div className="ws-grow" />
          <button
            type="button"
            className="btn danger"
            onClick={() => setConfirmDisconnect(true)}
            disabled={!status?.connected || busy !== ""}
          >
            <Icon name="close" size={13} /> Disconnect
          </button>
        </div>

        {busy === "connect" && (
          <div className="conn-waiting">
            <Spinner size={14} /> Waiting for Google sign-in in your browser…
          </div>
        )}
      </div>

      <div className="conn-privacy">
        <Icon name="info" size={14} />
        <span>
          Financial data will live in a Google Drive spreadsheet created by Decora. Local
          storage remains the default. The spreadsheet is never deleted when you disconnect.
        </span>
      </div>

      {confirmDisconnect && (
        <ConfirmDialog
          title="Disconnect Google Sheets"
          message={
            <p>
              Decora will stop syncing. The spreadsheet in Google Drive is left untouched,
              and all finance data stays on this device.
            </p>
          }
          confirmLabel="Disconnect"
          danger
          onConfirm={disconnect}
          onClose={() => setConfirmDisconnect(false)}
        />
      )}
    </>
  );
}

function notesSyncLabel(status: NotesSyncStatus): string {
  switch (status.state) {
    case "connected":
      return "Connected";
    case "synced":
      return "Synced";
    case "error":
      return "Sync stopped — check the error";
    case "disconnected":
      return "Not connected";
    default:
      return "Needs config";
  }
}

function notesSyncTone(status: NotesSyncStatus): "ok" | "warn" | "error" | "off" {
  if (status.state === "synced" || status.state === "connected") return "ok";
  if (status.state === "error") return "error";
  return "off";
}

function NotesConnection() {
  const [status, setStatus] = useState<NotesSyncStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [clientId, setClientId] = useState("");
  const [clientSecret, setClientSecret] = useState("");
  const [folderName, setFolderName] = useState("Decora Notes");
  const [busy, setBusy] = useState("");
  const [confirmDisconnect, setConfirmDisconnect] = useState(false);
  const initialized = useRef(false);

  const load = useCallback(async () => {
    try {
      const next = await api.notesSyncStatus();
      setStatus(next);
      if (!initialized.current) {
        initialized.current = true;
        setClientId(next.clientId || "");
        setFolderName(next.folderName || "Decora Notes");
      }
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function saveConfig(): Promise<boolean> {
    setError("");
    setMessage("");
    if (!clientId.trim()) {
      setError("Enter the Notes Google Client ID.");
      return false;
    }
    if (!clientSecret && !status?.secretStored) {
      setError("Enter the Notes Google Client secret.");
      return false;
    }
    if (!folderName.trim()) {
      setError("Enter the Drive folder name.");
      return false;
    }
    setBusy("save");
    try {
      const next = await api.notesSyncConfigure(clientId.trim(), clientSecret, folderName.trim());
      setStatus(next);
      setClientSecret("");
      setMessage("Notes Google config saved.");
      return true;
    } catch (e) {
      setError(errorMessage(e));
      return false;
    } finally {
      setBusy("");
    }
  }

  async function connect() {
    setError("");
    setMessage("");
    if (!clientId.trim()) {
      setError("Enter the Notes Google Client ID and secret, then save.");
      return;
    }
    if (!clientSecret && !status?.secretStored) {
      setError("Enter the Notes Google Client secret, then save.");
      return;
    }
    setBusy("connect");
    setMessage("Waiting for Google sign-in in your browser…");
    try {
      if (
        clientId.trim() !== status?.clientId ||
        clientSecret ||
        folderName.trim() !== (status?.folderName || "Decora Notes")
      ) {
        await api.notesSyncConfigure(clientId.trim(), clientSecret, folderName.trim());
      }
      const next = await api.notesSyncConnect();
      setStatus(next);
      setClientSecret("");
      setMessage("Connected Google Drive for Notes.");
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy("");
    }
  }

  async function testConnection() {
    setBusy("test");
    setError("");
    setMessage("");
    try {
      setMessage(await api.notesSyncTestConnection());
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy("");
    }
  }

  async function syncNow() {
    setBusy("sync");
    setError("");
    setMessage("");
    try {
      const next = await api.notesSyncNow();
      setStatus(next);
      setMessage("Notes synced with Google Drive.");
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy("");
    }
  }

  async function disconnect() {
    setBusy("disconnect");
    setError("");
    setMessage("");
    try {
      const next = await api.notesSyncDisconnect();
      setStatus(next);
      setMessage("Disconnected. Notes stay local on this device.");
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy("");
      setConfirmDisconnect(false);
    }
  }

  const tone = status ? notesSyncTone(status) : "off";

  return (
    <div style={{ marginTop: HAS_FINANCE ? 24 : 0 }}>
      <div className="panel-title">Notes Google Drive sync</div>
      <p className="text-muted text-small conn-help">
        Optional. Notes stay in local SQLite first. Decora never contacts Google until you save
        this config and click Connect notes.
      </p>
      {error && <div className="form-error" style={{ marginBottom: 12 }}>{error}</div>}
      {message && <p className="text-small amount-positive" style={{ marginBottom: 12 }}>{message}</p>}

      <div className="card conn-card">
        <div className="conn-status-row">
          <span className={`conn-state ${tone}`}>
            <span className={`status-dot ${tone === "ok" ? "" : tone === "off" ? "off" : tone}`} />
            {status ? notesSyncLabel(status) : "Loading…"}
          </span>
          <div className="ws-grow" />
          {loading && <Spinner size={14} />}
        </div>
        {status?.connected && (
          <dl className="kv-list conn-details">
            <dt>Account</dt>
            <dd>{status.email || "Google account"}</dd>
            <dt>Drive folder</dt>
            <dd>{status.folderName}</dd>
            <dt>Last sync</dt>
            <dd>{formatSyncTime(status.lastSyncedAt)}</dd>
          </dl>
        )}
        {status?.error && <div className="form-error">{status.error}</div>}
      </div>

      <div className="card conn-card">
        <div className="panel-title">Notes Google OAuth client</div>
        <p className="text-muted text-small conn-help">
          Use a Google Cloud <strong>Desktop app</strong> OAuth client with the{" "}
          <span className="mono">https://www.googleapis.com/auth/drive.file</span> scope. The
          client secret and refresh token are stored only in the OS keychain, never in SQLite.
        </p>
        <label className="field">
          <span>Notes Google Client ID</span>
          <input
            className="text-input"
            value={clientId}
            placeholder="1234-abc.apps.googleusercontent.com"
            autoComplete="off"
            onChange={(event) => setClientId(event.target.value)}
          />
        </label>
        <label className="field">
          <span>Notes Google Client secret</span>
          <input
            className="text-input"
            type="password"
            value={clientSecret}
            placeholder={status?.secretStored ? "Saved in the OS keychain" : "Paste the Client secret"}
            autoComplete="new-password"
            onChange={(event) => setClientSecret(event.target.value)}
          />
        </label>
        <label className="field">
          <span>Drive folder name</span>
          <input
            className="text-input"
            value={folderName}
            placeholder="Decora Notes"
            onChange={(event) => setFolderName(event.target.value)}
          />
        </label>
        <div className="conn-actions">
          <button type="button" className="btn secondary" onClick={() => void saveConfig()} disabled={busy !== ""}>
            {busy === "save" && <Spinner size={13} />} Save notes config
          </button>
          <button type="button" className="btn primary" onClick={() => void connect()} disabled={busy !== ""}>
            {busy === "connect" && <Spinner size={13} />} {status?.connected ? "Reconnect notes" : "Connect notes"}
          </button>
          <button type="button" className="btn secondary" onClick={() => void testConnection()} disabled={busy !== ""}>
            {busy === "test" && <Spinner size={13} />} Test notes connection
          </button>
          <button
            type="button"
            className="btn secondary"
            onClick={() => void syncNow()}
            disabled={!status?.connected || busy !== ""}
          >
            {busy === "sync" ? <Spinner size={13} /> : <Icon name="refresh" size={13} />} Sync notes now
          </button>
          <div className="ws-grow" />
          <button
            type="button"
            className="btn danger"
            onClick={() => setConfirmDisconnect(true)}
            disabled={!status?.connected || busy !== ""}
          >
            <Icon name="close" size={13} /> Disconnect notes
          </button>
        </div>
        {busy === "connect" && (
          <div className="conn-waiting">
            <Spinner size={14} /> Waiting for Google sign-in in your browser…
          </div>
        )}
      </div>

      <div className="conn-privacy">
        <Icon name="info" size={14} />
        <span>
          Notes sync is manual and owner-configured. Disconnecting stops sync and leaves your
          files in Google Drive untouched.
        </span>
      </div>

      {confirmDisconnect && (
        <ConfirmDialog
          title="Disconnect Notes Google sync"
          message={
            <p>
              Decora will stop syncing Notes. The files in Google Drive are left untouched, and
              all notes stay on this device.
            </p>
          }
          confirmLabel="Disconnect notes"
          danger
          onConfirm={disconnect}
          onClose={() => setConfirmDisconnect(false)}
        />
      )}
    </div>
  );
}

function Updates(props: { i18n: I18n; version: string }) {
  const { t } = props.i18n;
  return (
    <>
      <h3 className="settings-section-title">Updates</h3>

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

function BackupsSettings(props: {
  settings: SettingsMap;
  onChange: (key: string, value: string) => Promise<void>;
}) {
  const [picking, setPicking] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const folder = props.settings.backups_local_dir || "";
  const notifyOn = props.settings.backups_notify !== "false";

  async function pickFolder() {
    setPicking(true);
    setError("");
    setMessage("");
    try {
      const chosen = await api.pickBackupFolder();
      if (chosen) {
        await props.onChange("backups_local_dir", chosen);
        setMessage("Saved");
      }
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setPicking(false);
    }
  }

  return (
    <>
      <h3 className="settings-section-title">Backups</h3>
      <label className="field">
        <span>Default local backup folder</span>
        <input readOnly value={folder} placeholder="Choose a folder" />
      </label>
      <div className="bkp-settings-actions">
        <button
          type="button"
          className="btn secondary"
          onClick={() => void pickFolder()}
          disabled={picking}
        >
          {picking ? <Spinner size={13} /> : <Icon name="folder" size={13} />}
          Choose folder
        </button>
        {message && <span className="text-faint text-small">{message}</span>}
      </div>
      {error && <div className="form-error">{error}</div>}

      <div className="divider" />

      <div className="setting-row">
        <div>
          <div className="setting-label">Notify on backup failures and overdue backups</div>
        </div>
        <label className="switch">
          <input
            type="checkbox"
            checked={notifyOn}
            aria-label="Notify on backup failures and overdue backups"
            onChange={(e) =>
              props.onChange("backups_notify", e.target.checked ? "true" : "false")
            }
          />
          <span />
        </label>
      </div>

      <div className="setting-row">
        <div>
          <div className="setting-label">Missed schedules</div>
        </div>
        <span className="bkp-badge">
          <Icon name="clock" size={12} /> Ask first
        </span>
      </div>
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
