import { useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import type { ServerInput, ServerRecord } from "../lib/types";
import { BusyDots, Modal } from "./ui";

export default function ServerForm(props: {
  editing?: ServerRecord;
  groups: string[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const editing = props.editing;
  const [name, setName] = useState(editing?.name ?? "");
  const [host, setHost] = useState(editing?.host ?? "");
  const [port, setPort] = useState(String(editing?.port ?? 22));
  const [username, setUsername] = useState(editing?.username ?? "root");
  const [authChoice, setAuthChoice] = useState<"password" | "key" | "agent">(
    editing?.useAgent ? "agent" : editing?.authType ?? "key",
  );
  const [password, setPassword] = useState("");
  const [keyPath, setKeyPath] = useState(editing?.keyPath ?? "~/.ssh/id_ed25519");
  const [keyPassphrase, setKeyPassphrase] = useState("");
  const [groupName, setGroupName] = useState(editing?.groupName ?? "");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testOutcome, setTestOutcome] = useState<{ ok: boolean; message: string } | null>(null);

  function buildInput(forTest: boolean): ServerInput | null {
    setError("");
    setTestOutcome(null);
    const portNumber = Number(port);
    if (!host.trim() || !username.trim() || (!forTest && !name.trim())) {
      setError(
        forTest ? "Host and username are required." : "Name, host and username are required.",
      );
      return null;
    }
    if (!Number.isInteger(portNumber) || portNumber < 1 || portNumber > 65535) {
      setError("Port must be between 1 and 65535.");
      return null;
    }
    if (authChoice === "key" && !keyPath.trim()) {
      setError("Private key path is required for key authentication.");
      return null;
    }
    const keepPassword =
      editing?.authType === "password" && !editing.useAgent && editing.hasSecret;
    if (authChoice === "password" && !password && !keepPassword) {
      setError("Password is required for password authentication.");
      return null;
    }
    return {
      name: name.trim(),
      host: host.trim(),
      port: portNumber,
      username: username.trim(),
      authType: authChoice === "password" ? "password" : "key",
      useAgent: authChoice === "agent" || undefined,
      groupName: groupName.trim() || undefined,
      keyPath: authChoice === "key" ? keyPath.trim() : undefined,
      password: authChoice === "password" ? password || undefined : undefined,
      keyPassphrase: authChoice === "key" ? keyPassphrase || undefined : undefined,
    };
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    const input = buildInput(false);
    if (!input) return;
    setSaving(true);
    try {
      if (editing) {
        await api.updateServer(editing.id, input);
      } else {
        await api.createServer(input);
      }
      props.onSaved();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  async function testConnection() {
    const input = buildInput(true);
    if (!input) return;
    setTesting(true);
    try {
      const result = await api.testServerConnection(input, editing?.id ?? "");
      const details = [result.hostname, result.os, result.kernel].filter(Boolean).join(" · ");
      setTestOutcome({
        ok: true,
        message: `Connected in ${result.latencyMs} ms${details ? ` — ${details}` : ""}.`,
      });
    } catch (err) {
      setTestOutcome({ ok: false, message: errorMessage(err) });
    } finally {
      setTesting(false);
    }
  }

  return (
    <Modal
      title={editing ? "Edit server" : "Add server"}
      onClose={props.onClose}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={props.onClose}>
            Cancel
          </button>
          <button
            className="btn secondary"
            type="button"
            onClick={() => void testConnection()}
            disabled={testing || saving}
          >
            {testing ? (
              <>
                Testing
                <BusyDots />
              </>
            ) : (
              "Test connection"
            )}
          </button>
          <button
            className="btn primary"
            type="submit"
            form="server-form"
            disabled={saving || testing}
          >
            {saving ? (
              <>
                Saving
                <BusyDots />
              </>
            ) : editing ? (
              "Save changes"
            ) : (
              "Add server"
            )}
          </button>
        </>
      }
    >
      <form id="server-form" className="form-grid" onSubmit={submit}>
        <div className="form-row">
          <label className="field">
            <span>Name</span>
            <input
              autoFocus
              placeholder="Production VPS"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <label className="field">
            <span>Group</span>
            <input
              list="server-groups"
              placeholder="Production"
              value={groupName}
              onChange={(e) => setGroupName(e.target.value)}
            />
            <datalist id="server-groups">
              {props.groups.map((g) => (
                <option key={g} value={g} />
              ))}
            </datalist>
          </label>
        </div>

        <div className="form-row">
          <label className="field">
            <span>Host</span>
            <input
              placeholder="192.168.1.10 or example.com"
              value={host}
              onChange={(e) => setHost(e.target.value)}
            />
          </label>
          <label className="field">
            <span>Port</span>
            <input
              inputMode="numeric"
              value={port}
              onChange={(e) => setPort(e.target.value)}
            />
          </label>
        </div>

        <div className="form-row">
          <label className="field">
            <span>Username</span>
            <input value={username} onChange={(e) => setUsername(e.target.value)} />
          </label>
          <label className="field">
            <span>Authentication</span>
            <select
              value={authChoice}
              onChange={(e) => setAuthChoice(e.target.value as "password" | "key" | "agent")}
            >
              <option value="key">Private key</option>
              <option value="password">Password</option>
              <option value="agent">SSH agent</option>
            </select>
          </label>
        </div>

        {authChoice === "key" ? (
          <div className="form-row">
            <label className="field">
              <span>Private key path</span>
              <input value={keyPath} onChange={(e) => setKeyPath(e.target.value)} />
            </label>
            <label className="field">
              <span>Key passphrase {editing?.hasSecret ? "(leave blank to keep)" : "(optional)"}</span>
              <input
                type="password"
                value={keyPassphrase}
                onChange={(e) => setKeyPassphrase(e.target.value)}
              />
            </label>
          </div>
        ) : authChoice === "password" ? (
          <label className="field">
            <span>Password {editing?.hasSecret ? "(leave blank to keep)" : ""}</span>
            <input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </label>
        ) : (
          <div className="form-note">
            Uses your running SSH agent (SSH_AUTH_SOCK). No secret is stored in Daystack.
          </div>
        )}

        <p className="form-note">
          Passwords and key passphrases are stored in your operating system keychain, never in
          SQLite. They are only read by the SSH layer and are never returned to the frontend.
        </p>

        {testOutcome && (
          <div className={testOutcome.ok ? "form-note" : "form-error"}>
            {testOutcome.ok ? <span className="amount-positive">{testOutcome.message}</span> : testOutcome.message}
          </div>
        )}

        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}
