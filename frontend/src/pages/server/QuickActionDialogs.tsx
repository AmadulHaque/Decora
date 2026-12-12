import { useMemo, useState } from "react";
import type { ReactNode } from "react";
import { errorMessage } from "../../lib/api";
import type {
  QuickActionDetails,
  QuickActionResult,
  QuickActionsStatus,
} from "../../lib/types";
import { Modal, Spinner } from "../../components/ui";

export type QuickRun = (
  action: string,
  params?: Record<string, string>,
) => Promise<QuickActionResult>;

export type QuickDialogKind =
  | "updates"
  | "services"
  | "power"
  | "ssh_login"
  | "ssh_port"
  | "fail2ban"
  | "malware"
  | "swap"
  | "open_files"
  | "file_watch"
  | "cleanup"
  | "log_size"
  | "hostname"
  | "timezone";

function useAction(run: QuickRun) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [output, setOutput] = useState("");

  async function perform(action: string, params: Record<string, string> = {}) {
    setBusy(true);
    setError("");
    try {
      const result = await run(action, params);
      setOutput(result.output);
      return true;
    } catch (e) {
      setError(errorMessage(e));
      return false;
    } finally {
      setBusy(false);
    }
  }

  return { busy, error, output, perform };
}

function Dialog(props: {
  title: string;
  onClose: () => void;
  children: ReactNode;
  footer?: ReactNode;
  wide?: boolean;
}) {
  return (
    <Modal
      title={props.title}
      onClose={props.onClose}
      footer={props.footer}
      wide={props.wide}
    >
      {props.children}
    </Modal>
  );
}

function Footer(props: {
  onClose: () => void;
  busy: boolean;
  action: string;
  onAction: () => void;
  danger?: boolean;
  disabled?: boolean;
  primary?: boolean;
}) {
  return (
    <>
      <button type="button" className="btn secondary" onClick={props.onClose} disabled={props.busy}>
        Close
      </button>
      <button
        type="button"
        className={`btn ${props.danger ? "danger-solid" : "primary"}`}
        onClick={props.onAction}
        disabled={props.busy || props.disabled}
      >
        {props.busy && <Spinner size={13} />}
        {props.action}
      </button>
    </>
  );
}

function ResultBlock(props: { output: string; error: string }) {
  return (
    <>
      {props.error && <div className="form-error">{props.error}</div>}
      {props.output && <pre className="code-block qa-output">{props.output}</pre>}
    </>
  );
}

function UpdatesDialog(props: {
  details: QuickActionDetails;
  run: QuickRun;
  onClose: () => void;
}) {
  const { busy, error, output, perform } = useAction(props.run);
  const updates = props.details.updates ?? [];
  return (
    <Dialog
      title="Package updates"
      onClose={props.onClose}
      wide
      footer={
        <Footer
          onClose={props.onClose}
          busy={busy}
          action={`Install ${updates.length} update${updates.length === 1 ? "" : "s"}`}
          disabled={updates.length === 0}
          onAction={() => void perform("install_updates")}
        />
      }
    >
      {updates.length === 0 ? (
        <p className="text-faint text-small">Everything is up to date.</p>
      ) : (
        <div className="qa-list">
          {updates.map((update) => (
            <div className="qa-list-row" key={update.name}>
              <span className="mono">{update.name}</span>
              <span className="text-faint text-small">
                {update.current || "installed"} → {update.candidate}
              </span>
              {update.security && <span className="badge">security</span>}
            </div>
          ))}
        </div>
      )}
      <ResultBlock output={output} error={error} />
    </Dialog>
  );
}

function ServicesDialog(props: {
  details: QuickActionDetails;
  run: QuickRun;
  onClose: () => void;
}) {
  const { busy, error, output, perform } = useAction(props.run);
  const services = props.details.failedServices ?? [];
  const [selected, setSelected] = useState<string[]>(services);

  function toggle(name: string) {
    setSelected((current) =>
      current.includes(name) ? current.filter((item) => item !== name) : [...current, name],
    );
  }

  return (
    <Dialog
      title="Service restarts"
      onClose={props.onClose}
      footer={
        <Footer
          onClose={props.onClose}
          busy={busy}
          action={`Restart ${selected.length}`}
          disabled={selected.length === 0}
          onAction={() => void perform("restart_services", { services: selected.join(",") })}
        />
      }
    >
      {services.length === 0 ? (
        <p className="text-faint text-small">No services need a restart.</p>
      ) : (
        <div className="qa-check-list">
          {services.map((name) => (
            <label className="qa-check-row" key={name}>
              <input
                type="checkbox"
                checked={selected.includes(name)}
                onChange={() => toggle(name)}
              />
              <span className="mono">{name}</span>
            </label>
          ))}
        </div>
      )}
      <ResultBlock output={output} error={error} />
    </Dialog>
  );
}

function PowerDialog(props: { run: QuickRun; onClose: () => void }) {
  const { busy, error, output, perform } = useAction(props.run);
  const [mode, setMode] = useState<"reboot" | "shutdown">("reboot");

  async function apply() {
    if (await perform("power", { mode })) {
      props.onClose();
    }
  }

  return (
    <Dialog
      title="Power"
      onClose={props.onClose}
      footer={
        <Footer
          onClose={props.onClose}
          busy={busy}
          danger
          action={mode === "reboot" ? "Reboot now" : "Shut down now"}
          onAction={() => void apply()}
        />
      }
    >
      <div className="qa-check-list">
        <label className="qa-check-row">
          <input
            type="radio"
            name="qa-power"
            checked={mode === "reboot"}
            onChange={() => setMode("reboot")}
          />
          <span>Reboot</span>
        </label>
        <label className="qa-check-row">
          <input
            type="radio"
            name="qa-power"
            checked={mode === "shutdown"}
            onChange={() => setMode("shutdown")}
          />
          <span>Shut down</span>
        </label>
      </div>
      <div className="qa-note">
        The server restarts immediately and this SSH session will disconnect. Services may take
        a moment to come back.
      </div>
      <ResultBlock output={output} error={error} />
    </Dialog>
  );
}

function SSHLoginDialog(props: {
  details: QuickActionDetails;
  run: QuickRun;
  onClose: () => void;
}) {
  const { busy, error, output, perform } = useAction(props.run);
  const [permitRoot, setPermitRoot] = useState(props.details.permitRootLogin);
  const [passwordAuth, setPasswordAuth] = useState(props.details.passwordAuth);

  return (
    <Dialog
      title="SSH login"
      onClose={props.onClose}
      footer={
        <Footer
          onClose={props.onClose}
          busy={busy}
          action="Save"
          onAction={() =>
            void perform("ssh_config", {
              permit_root_login: permitRoot ? "1" : "0",
              password_auth: passwordAuth ? "1" : "0",
            })
          }
        />
      }
    >
      <div className="qa-toggle-row">
        <div>
          <div className="qa-value">Allow root login</div>
          <div className="qa-detail">PermitRootLogin in sshd</div>
        </div>
        <label className="switch">
          <input
            type="checkbox"
            checked={permitRoot}
            onChange={(event) => setPermitRoot(event.target.checked)}
          />
          <span />
        </label>
      </div>
      <div className="qa-toggle-row">
        <div>
          <div className="qa-value">Password authentication</div>
          <div className="qa-detail">Turn off to require SSH keys only</div>
        </div>
        <label className="switch">
          <input
            type="checkbox"
            checked={passwordAuth}
            onChange={(event) => setPasswordAuth(event.target.checked)}
          />
          <span />
        </label>
      </div>
      <div className="qa-note">
        The configuration is validated with <span className="mono">sshd -t</span> before reload.
        Keep this session open until you confirm a new login works.
      </div>
      <ResultBlock output={output} error={error} />
    </Dialog>
  );
}

function SSHPortDialog(props: {
  details: QuickActionDetails;
  run: QuickRun;
  onClose: () => void;
}) {
  const { busy, error, output, perform } = useAction(props.run);
  const [port, setPort] = useState(String(props.details.sshPort || 22));
  const numeric = Number(port);
  const valid = Number.isInteger(numeric) && numeric >= 1 && numeric <= 65535;

  return (
    <Dialog
      title="SSH port"
      onClose={props.onClose}
      footer={
        <Footer
          onClose={props.onClose}
          busy={busy}
          action="Apply"
          disabled={!valid}
          onAction={() => void perform("ssh_port", { port: String(numeric) })}
        />
      }
    >
      <label className="field">
        <span>Port</span>
        <input
          type="number"
          min={1}
          max={65535}
          value={port}
          onChange={(event) => setPort(event.target.value)}
        />
      </label>
      <div className="qa-note">
        ufw and firewalld get an allow rule for the new port automatically. Keep this session
        open until you confirm the new port works.
      </div>
      <ResultBlock output={output} error={error} />
    </Dialog>
  );
}

function Fail2banDialog(props: {
  status: QuickActionsStatus;
  run: QuickRun;
  onClose: () => void;
}) {
  const { busy, error, output, perform } = useAction(props.run);
  const state = props.status.actions.fail2ban;
  const installed = state?.value !== "Not installed";
  const jails = props.status.details.fail2banJails ?? [];

  return (
    <Dialog
      title="Fail2ban"
      onClose={props.onClose}
      footer={
        installed ? (
          <Footer
            onClose={props.onClose}
            busy={busy}
            action="Unban all"
            onAction={() => void perform("fail2ban_unban", { jail: "all" })}
          />
        ) : (
          <Footer
            onClose={props.onClose}
            busy={busy}
            action="Install fail2ban"
            onAction={() => void perform("fail2ban_install")}
          />
        )
      }
    >
      {!installed ? (
        <p className="text-faint text-small">
          fail2ban is not installed. Installing enables the package default jail and starts the
          service.
        </p>
      ) : jails.length === 0 ? (
        <p className="text-faint text-small">
          fail2ban is running with no active jails. Add a jail in /etc/fail2ban/jail.local to
          start banning repeat offenders.
        </p>
      ) : (
        <div className="qa-list">
          {jails.map((jail) => (
            <div className="qa-list-row" key={jail.name}>
              <span className="mono">{jail.name}</span>
              <span className="text-faint text-small">
                {jail.banned} currently banned · {jail.total} total
              </span>
              <button
                type="button"
                className="btn secondary small"
                disabled={busy || jail.banned === 0}
                onClick={() => void perform("fail2ban_unban", { jail: jail.name })}
              >
                Unban
              </button>
            </div>
          ))}
        </div>
      )}
      <ResultBlock output={output} error={error} />
    </Dialog>
  );
}

function MalwareDialog(props: {
  status: QuickActionsStatus;
  run: QuickRun;
  onClose: () => void;
}) {
  const { busy, error, output, perform } = useAction(props.run);
  const state = props.status.actions.malware;
  return (
    <Dialog
      title="Malware scan"
      onClose={props.onClose}
      wide
      footer={
        <Footer
          onClose={props.onClose}
          busy={busy}
          action={busy ? "Scanning…" : "Scan now"}
          onAction={() => void perform("malware_scan")}
        />
      }
    >
      <div className="qa-list">
        <div className="qa-list-row">
          <span>Scanner</span>
          <span className="text-faint text-small">
            {state?.value ?? "Checking…"}
          </span>
        </div>
        <div className="qa-list-row">
          <span>Engine</span>
          <span className="text-faint text-small">rkhunter</span>
        </div>
      </div>
      <div className="qa-note">
        The first scan installs rkhunter on the server. A scan can take a few minutes; the
        dialog stays open while it runs.
      </div>
      <ResultBlock output={output} error={error} />
    </Dialog>
  );
}

function formatSwapSize(mb: number) {
  if (mb <= 0) return "none";
  if (mb >= 1024) return `${(mb / 1024).toFixed(1)} GB`;
  return `${mb} MB`;
}

function SwapDialog(props: {
  details: QuickActionDetails;
  run: QuickRun;
  onClose: () => void;
}) {
  const { busy, error, output, perform } = useAction(props.run);
  const [size, setSize] = useState("0");
  const [swappiness, setSwappiness] = useState(String(props.details.swappiness || 60));

  return (
    <Dialog
      title="Swap file"
      onClose={props.onClose}
      footer={
        <Footer
          onClose={props.onClose}
          busy={busy}
          action="Apply"
          onAction={() =>
            void perform("swap_configure", { size_mb: size, swappiness })
          }
        />
      }
    >
      <div className="form-grid">
        <label className="field">
          <span>Size of /swapfile</span>
          <select value={size} onChange={(event) => setSize(event.target.value)}>
            <option value="0">Keep current ({formatSwapSize(props.details.swapSizeMb)})</option>
            <option value="1024">1 GB</option>
            <option value="2048">2 GB</option>
            <option value="4096">4 GB</option>
            <option value="8192">8 GB</option>
            <option value="16384">16 GB</option>
            <option value="32768">32 GB</option>
          </select>
        </label>
        <label className="field">
          <span>Swappiness (0–100)</span>
          <select value={swappiness} onChange={(event) => setSwappiness(event.target.value)}>
            {Array.from({ length: 10 }, (_, index) => (index + 1) * 10).map((value) => (
              <option value={String(value)} key={value}>
                {value}
              </option>
            ))}
          </select>
        </label>
      </div>
      <div className="qa-note">
        Lower = keep more in RAM. 10–30 suits most servers; the kernel default is 60.
      </div>
      <ResultBlock output={output} error={error} />
    </Dialog>
  );
}

function ChoiceDialog(props: {
  title: string;
  label: string;
  value: string;
  options: { value: string; label: string }[];
  note: ReactNode;
  busy: boolean;
  error: string;
  output: string;
  actionLabel: string;
  onChange: (value: string) => void;
  onApply: () => void;
  onClose: () => void;
}) {
  return (
    <Dialog
      title={props.title}
      onClose={props.onClose}
      footer={
        <Footer
          onClose={props.onClose}
          busy={props.busy}
          action={props.actionLabel}
          onAction={props.onApply}
        />
      }
    >
      <label className="field">
        <span>{props.label}</span>
        <select value={props.value} onChange={(event) => props.onChange(event.target.value)}>
          {props.options.map((option) => (
            <option value={option.value} key={option.value}>
              {option.label}
            </option>
          ))}
        </select>
      </label>
      <div className="qa-note">{props.note}</div>
      <ResultBlock output={props.output} error={props.error} />
    </Dialog>
  );
}

function OpenFilesDialog(props: {
  details: QuickActionDetails;
  run: QuickRun;
  onClose: () => void;
}) {
  const { busy, error, output, perform } = useAction(props.run);
  const presets = [1024, 4096, 8192, 65535, 262144, 1048576];
  const values = presets.includes(props.details.openFiles)
    ? presets
    : [props.details.openFiles, ...presets].filter((value) => value > 0).sort((a, b) => a - b);
  const [value, setValue] = useState(String(props.details.openFiles || 65535));
  return (
    <ChoiceDialog
      title="Open files limit"
      label="Per process (nofile)"
      value={value}
      options={values.map((preset) => ({
        value: String(preset),
        label: `${preset.toLocaleString("en-US")} per process${preset === props.details.openFiles ? " (current)" : ""}`,
      }))}
      note="Writes /etc/security/limits.d/99-daystack.conf and raises fs.file-max. New SSH sessions pick up the limit."
      busy={busy}
      error={error}
      output={output}
      actionLabel="Apply"
      onChange={setValue}
      onApply={() => void perform("open_files", { limit: value })}
      onClose={props.onClose}
    />
  );
}

function FileWatchDialog(props: {
  details: QuickActionDetails;
  run: QuickRun;
  onClose: () => void;
}) {
  const { busy, error, output, perform } = useAction(props.run);
  const presets = [8192, 65536, 524288, 1048576, 2097152, 4194304];
  const values = presets.includes(props.details.fileWatches)
    ? presets
    : [props.details.fileWatches, ...presets].filter((value) => value > 0).sort((a, b) => a - b);
  const [value, setValue] = useState(String(props.details.fileWatches || 524288));
  return (
    <ChoiceDialog
      title="File watch limit"
      label="inotify max_user_watches"
      value={value}
      options={values.map((preset) => ({
        value: String(preset),
        label: `${preset.toLocaleString("en-US")}${preset === props.details.fileWatches ? " (current)" : ""}`,
      }))}
      note="Needed by dev servers, sync tools and backup agents. Applied immediately and persisted in /etc/sysctl.d."
      busy={busy}
      error={error}
      output={output}
      actionLabel="Apply"
      onChange={setValue}
      onApply={() => void perform("file_watch", { watches: value })}
      onClose={props.onClose}
    />
  );
}

function LogSizeDialog(props: {
  details: QuickActionDetails;
  run: QuickRun;
  onClose: () => void;
}) {
  const { busy, error, output, perform } = useAction(props.run);
  const [value, setValue] = useState(props.details.journalMaxUse || "default");
  return (
    <ChoiceDialog
      title="Log size limit"
      label="SystemMaxUse for journald"
      value={value}
      options={[
        { value: "default", label: "Default (10% of the disk)" },
        { value: "50M", label: "50 MB" },
        { value: "100M", label: "100 MB" },
        { value: "200M", label: "200 MB" },
        { value: "500M", label: "500 MB" },
        { value: "1G", label: "1 GB" },
        { value: "2G", label: "2 GB" },
      ]}
      note="Writes /etc/systemd/journald.conf.d/99-daystack.conf and restarts systemd-journald."
      busy={busy}
      error={error}
      output={output}
      actionLabel="Apply"
      onChange={setValue}
      onApply={() => void perform("log_size", { size: value })}
      onClose={props.onClose}
    />
  );
}

function formatBytes(n: number) {
  if (n <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let value = n;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return unit === 0 ? `${Math.round(value)} B` : `${value.toFixed(1)} ${units[unit]}`;
}

function CleanupDialog(props: {
  details: QuickActionDetails;
  run: QuickRun;
  onClose: () => void;
}) {
  const { busy, error, output, perform } = useAction(props.run);
  const items = props.details.cleanup ?? [];
  const [selected, setSelected] = useState<string[]>(
    items.filter((item) => item.bytes > 0 || item.count > 0).map((item) => item.key),
  );
  const total = useMemo(
    () =>
      items
        .filter((item) => selected.includes(item.key))
        .reduce((sum, item) => sum + item.bytes, 0),
    [items, selected],
  );

  function toggle(key: string) {
    setSelected((current) =>
      current.includes(key) ? current.filter((item) => item !== key) : [...current, key],
    );
  }

  return (
    <Dialog
      title="Disk cleanup"
      onClose={props.onClose}
      footer={
        <Footer
          onClose={props.onClose}
          busy={busy}
          action={`Clean up ~${formatBytes(total)}`}
          disabled={selected.length === 0}
          onAction={() => void perform("cleanup", { items: selected.join(",") })}
        />
      }
    >
      <div className="qa-free">Free on /: {props.details.rootFree || "—"}</div>
      <div className="qa-check-list">
        {items.map((item) => (
          <label className="qa-clean-row" key={item.key}>
            <input
              type="checkbox"
              checked={selected.includes(item.key)}
              onChange={() => toggle(item.key)}
            />
            <span className="qa-clean-text">
              <span className="qa-value">{item.label}</span>
              <span className="qa-detail">{item.detail}</span>
            </span>
            <span className="qa-clean-size">{item.human}</span>
          </label>
        ))}
      </div>
      <ResultBlock output={output} error={error} />
    </Dialog>
  );
}

function TextDialog(props: {
  title: string;
  label: string;
  initial: string;
  placeholder: string;
  note: ReactNode;
  action: string;
  param: string;
  run: QuickRun;
  onClose: () => void;
}) {
  const { busy, error, output, perform } = useAction(props.run);
  const [value, setValue] = useState(props.initial);
  const valid = value.trim().length > 0 && value !== props.initial;
  return (
    <Dialog
      title={props.title}
      onClose={props.onClose}
      footer={
        <Footer
          onClose={props.onClose}
          busy={busy}
          action="Apply"
          disabled={!valid}
          onAction={() => void perform(props.action, { [props.param]: value.trim() })}
        />
      }
    >
      <label className="field">
        <span>{props.label}</span>
        <input
          value={value}
          placeholder={props.placeholder}
          onChange={(event) => setValue(event.target.value)}
        />
      </label>
      <div className="qa-note">{props.note}</div>
      <ResultBlock output={output} error={error} />
    </Dialog>
  );
}

export function QuickActionDialog(props: {
  kind: QuickDialogKind;
  status: QuickActionsStatus;
  run: QuickRun;
  onClose: () => void;
}) {
  const { kind, status, run, onClose } = props;
  switch (kind) {
    case "updates":
      return <UpdatesDialog details={status.details} run={run} onClose={onClose} />;
    case "services":
      return <ServicesDialog details={status.details} run={run} onClose={onClose} />;
    case "power":
      return <PowerDialog run={run} onClose={onClose} />;
    case "ssh_login":
      return <SSHLoginDialog details={status.details} run={run} onClose={onClose} />;
    case "ssh_port":
      return <SSHPortDialog details={status.details} run={run} onClose={onClose} />;
    case "fail2ban":
      return <Fail2banDialog status={status} run={run} onClose={onClose} />;
    case "malware":
      return <MalwareDialog status={status} run={run} onClose={onClose} />;
    case "swap":
      return <SwapDialog details={status.details} run={run} onClose={onClose} />;
    case "open_files":
      return <OpenFilesDialog details={status.details} run={run} onClose={onClose} />;
    case "file_watch":
      return <FileWatchDialog details={status.details} run={run} onClose={onClose} />;
    case "cleanup":
      return <CleanupDialog details={status.details} run={run} onClose={onClose} />;
    case "log_size":
      return <LogSizeDialog details={status.details} run={run} onClose={onClose} />;
    case "hostname":
      return (
        <TextDialog
          title="Hostname"
          label="System hostname"
          initial={status.details.hostname}
          placeholder="server.example.com"
          note="Applies with hostnamectl. The SSH prompt updates on the next login."
          action="hostname"
          param="hostname"
          run={run}
          onClose={onClose}
        />
      );
    case "timezone":
      return (
        <TextDialog
          title="Time zone"
          label="Time zone"
          initial={status.details.timezone}
          placeholder="Asia/Dhaka"
          note="Use an IANA name such as Asia/Dhaka, UTC or Europe/London."
          action="timezone"
          param="timezone"
          run={run}
          onClose={onClose}
        />
      );
  }
  return null;
}
