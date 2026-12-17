import { useEffect, useMemo, useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import { validateDomainName } from "../lib/domains";
import type {
  DomainAutoRenew,
  DomainInput,
  DomainNameCheck,
  DomainRecord,
  ServerRecord,
} from "../lib/types";
import { Icon, Modal } from "./ui";

const REGISTRARS = [
  "Cloudflare",
  "Namecheap",
  "GoDaddy",
  "Porkbun",
  "Hover",
  "Dynadot",
  "Squarespace Domains",
  "BTCL",
  "ExonHost",
  "Dhakacom",
];

const AUTO_RENEW_OPTIONS: { value: DomainAutoRenew; label: string }[] = [
  { value: "on", label: "On" },
  { value: "off", label: "Off" },
  { value: "unknown", label: "Don't know" },
];

export default function DomainForm(props: {
  editing?: DomainRecord;
  servers: ServerRecord[];
  onClose: () => void;
  onSaved: (domain: DomainRecord) => void;
  onOpenExisting: (id: string) => void;
}) {
  const editing = props.editing;
  const [name, setName] = useState(editing?.name ?? "");
  const [registrar, setRegistrar] = useState(editing?.registrar ?? "");
  const [expiryDate, setExpiryDate] = useState(editing?.expiryDate ?? "");
  const [autoRenew, setAutoRenew] = useState<DomainAutoRenew>(editing?.autoRenew ?? "unknown");
  const [serverId, setServerId] = useState(editing?.serverId ?? "");
  const [siteName, setSiteName] = useState(editing?.siteName ?? "");
  const [notes, setNotes] = useState(editing?.notes ?? "");
  const [nameCheck, setNameCheck] = useState<DomainNameCheck | null>(null);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  const local = useMemo(() => validateDomainName(name), [name]);
  const showLocalError = name.trim().length > 0 && !local.valid;
  const duplicate =
    local.valid &&
    nameCheck !== null &&
    nameCheck.valid &&
    nameCheck.normalized === local.normalized &&
    nameCheck.exists &&
    nameCheck.existingId !== editing?.id;

  useEffect(() => {
    setNameCheck(null);
    if (!local.valid) return;
    let active = true;
    const timer = window.setTimeout(() => {
      api
        .checkDomainName(local.normalized)
        .then((check) => {
          if (active) setNameCheck(check);
        })
        .catch(() => {
          if (active) setNameCheck(null);
        });
    }, 260);
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, [local.valid, local.normalized]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!local.valid) {
      setError(local.error || "Enter a domain like example.com.");
      return;
    }
    if (duplicate) {
      setError("A domain with this name is already tracked.");
      return;
    }
    const input: DomainInput = {
      name: local.normalized,
      registrar: registrar.trim() || undefined,
      expiryDate: expiryDate || undefined,
      autoRenew,
      serverId: serverId || undefined,
      siteName: siteName.trim() || undefined,
      notes: notes.trim() || undefined,
    };
    setSaving(true);
    try {
      const saved = editing
        ? await api.updateDomain(editing.id, input)
        : await api.createDomain(input);
      props.onSaved(saved);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal
      title={editing ? "Edit domain" : "Add domain"}
      onClose={props.onClose}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={props.onClose}>
            Cancel
          </button>
          <button
            className="btn primary"
            type="submit"
            form="domain-form"
            disabled={saving || (name.trim().length > 0 && !local.valid)}
          >
            {saving ? "Saving…" : editing ? "Save changes" : "Add domain"}
          </button>
        </>
      }
    >
      <form id="domain-form" className="form-grid" onSubmit={submit}>
        <label className="field">
          <span>Domain name</span>
          <input
            autoFocus
            placeholder="example.com"
            value={name}
            autoComplete="off"
            aria-invalid={showLocalError}
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        {showLocalError && <div className="form-error dom-field-error">{local.error}</div>}
        {duplicate && (
          <div className="dom-dup-warning" role="status">
            <span>
              <Icon name="info" size={14} /> Already tracked as <strong>{nameCheck?.normalized}</strong>.
            </span>
            <button
              type="button"
              className="link-button"
              onClick={() => props.onOpenExisting(nameCheck?.existingId ?? "")}
            >
              Open existing
            </button>
          </div>
        )}
        <div className="form-row">
          <label className="field">
            <span>Registrar</span>
            <input
              list="domain-registrar-options"
              placeholder="Cloudflare"
              value={registrar}
              onChange={(e) => setRegistrar(e.target.value)}
            />
            <datalist id="domain-registrar-options">
              {REGISTRARS.map((item) => (
                <option key={item} value={item} />
              ))}
            </datalist>
          </label>
          <label className="field">
            <span>Expiry date</span>
            <input
              type="date"
              value={expiryDate}
              onChange={(e) => setExpiryDate(e.target.value)}
            />
          </label>
        </div>
        <div className="field">
          <span>Auto-renew</span>
          <div className="segmented dom-autorenew" role="group" aria-label="Auto-renew">
            {AUTO_RENEW_OPTIONS.map((option) => (
              <button
                key={option.value}
                type="button"
                className={autoRenew === option.value ? "active" : ""}
                aria-pressed={autoRenew === option.value}
                onClick={() => setAutoRenew(option.value)}
              >
                {option.label}
              </button>
            ))}
          </div>
        </div>
        <div className="form-row">
          <label className="field">
            <span>Linked server</span>
            <select value={serverId} onChange={(e) => setServerId(e.target.value)}>
              <option value="">No linked server</option>
              {props.servers.map((server) => (
                <option key={server.id} value={server.id}>
                  {server.name}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>Site or project</span>
            <input
              placeholder="Shop checkout"
              value={siteName}
              onChange={(e) => setSiteName(e.target.value)}
            />
          </label>
        </div>
        <label className="field">
          <span>Notes</span>
          <textarea
            rows={3}
            placeholder="Renewal notes, account owner, DNS provider…"
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
          />
        </label>
        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}
