import { useMemo, useState } from "react";
import { api, errorMessage } from "../lib/api";
import type { FileEntry } from "../lib/types";
import { fileKind } from "../lib/fileIcons";
import { toast } from "../lib/toast";
import { Icon, Modal, Spinner } from "./ui";

interface PermissionsDialogProps {
  serverId: string;
  entry: FileEntry;
  onClose: () => void;
  onApplied?: () => void;
}

const ROLES = [
  { key: "owner", label: "Owner", shift: 6 },
  { key: "group", label: "Group", shift: 3 },
  { key: "others", label: "Others", shift: 0 },
] as const;

const BITS = [
  { key: "read", label: "Read", letter: "r", value: 4 },
  { key: "write", label: "Write", letter: "w", value: 2 },
  { key: "execute", label: "Execute", letter: "x", value: 1 },
] as const;

function parseOctal(raw: string) {
  const digits = (raw || "0644").replace(/[^0-7]/g, "");
  const padded = digits.padStart(3, "0");
  const last3 = padded.slice(-3);
  const special = padded.length > 3 ? padded.slice(-4, -3) : "0";
  const bits = Number.parseInt(last3, 8);
  return { bits: Number.isFinite(bits) ? bits & 0o777 : 0o644, special };
}

function permissionString(bits: number): string {
  let out = "";
  for (const role of ROLES) {
    for (const bit of BITS) {
      const value = 1 << (role.shift + (bit.value === 4 ? 2 : bit.value === 2 ? 1 : 0));
      out += bits & value ? bit.letter : "-";
    }
  }
  return out;
}

function octalDigits(bits: number): string {
  return bits.toString(8).padStart(3, "0");
}

export default function PermissionsDialog(props: PermissionsDialogProps) {
  const { entry } = props;
  const initial = useMemo(() => parseOctal(entry.modeOctal), [entry.modeOctal]);
  const [bits, setBits] = useState(initial.bits);
  const [special] = useState(initial.special);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const kind = fileKind(entry.name, entry.isDir);
  const oldOctal = octalDigits(initial.bits);
  const newOctal = octalDigits(bits);
  const oldSymbolic = permissionString(initial.bits);
  const newSymbolic = permissionString(bits);
  const displayOld = `${special !== "0" ? special : "0"}${oldOctal}`;
  const displayNew = `${special !== "0" ? special : "0"}${newOctal}`;
  const changed = initial.bits !== bits;
  const modeToSend = special !== "0" ? `${special}${newOctal}` : newOctal;

  const worldWritable = (bits & 0o002) !== 0;
  const noOwnerExecuteOnDir = entry.isDir && (bits & 0o100) === 0;

  function toggle(shift: number, bitPosition: number) {
    setError("");
    setBits((current) => current ^ (1 << (shift + bitPosition)));
  }

  async function apply() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await api.chmodServerFile(props.serverId, entry.path, modeToSend);
      toast(`Permissions updated for “${entry.name}”`);
      props.onApplied?.();
      props.onClose();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <Modal
      title={`Permissions — ${entry.name}`}
      onClose={props.onClose}
      className="perm-modal"
      footer={
        confirming ? (
          <>
            <button
              type="button"
              className="btn secondary"
              onClick={() => setConfirming(false)}
              disabled={busy}
            >
              Back
            </button>
            <button
              type="button"
              className="btn primary"
              onClick={() => void apply()}
              disabled={busy}
            >
              {busy ? <Spinner size={13} /> : <Icon name="lock" size={13} />} Apply permissions
            </button>
          </>
        ) : (
          <>
            <button type="button" className="btn secondary" onClick={props.onClose}>
              Cancel
            </button>
            <button
              type="button"
              className="btn primary"
              onClick={() => setConfirming(true)}
              disabled={!changed || busy}
            >
              Review permissions
            </button>
          </>
        )
      }
    >
      <div className="perm-body">
        <div className="perm-entry">
          <span className={`perm-entry-icon ft-${kind.tone}`}>
            <Icon name={kind.icon} size={17} />
          </span>
          <div className="perm-entry-text">
            <strong>{entry.name}</strong>
            <span className="mono">{entry.path}</span>
          </div>
          <span className="perm-entry-kind">{kind.label}</span>
        </div>

        {confirming ? (
          <div className="perm-confirm">
            <p className="perm-confirm-question">
              Apply these permissions to <strong>{entry.name}</strong>?
            </p>
            <div className="perm-compare">
              <div className="perm-compare-col">
                <span>Current</span>
                <code>{displayOld}</code>
                <small>{oldSymbolic}</small>
              </div>
              <span className="perm-compare-arrow">
                <Icon name="arrowDown" size={15} />
              </span>
              <div className="perm-compare-col next">
                <span>New</span>
                <code>{displayNew}</code>
                <small>{newSymbolic}</small>
              </div>
            </div>
            {worldWritable && (
              <div className="confirm-warning">
                This allows anyone on the server to write to this {entry.isDir ? "folder" : "file"}.
              </div>
            )}
            {noOwnerExecuteOnDir && (
              <div className="confirm-warning">
                Folders need owner execute permission to be opened.
              </div>
            )}
            {error && <div className="form-error">{error}</div>}
          </div>
        ) : (
          <>
            <div className="perm-summary">
              <div className="perm-mode-value">
                <span>Mode</span>
                <code aria-label="Numeric permission mode">{displayNew}</code>
              </div>
              <div className="perm-symbolic">
                <span>Symbolic</span>
                <code>{newSymbolic}</code>
              </div>
              <span className="perm-original">was {displayOld}</span>
            </div>

            <div className="perm-grid" role="group" aria-label="Permission bits">
              <div className="perm-grid-head">
                <span>Role</span>
                {BITS.map((bit) => (
                  <span key={bit.key}>{bit.label}</span>
                ))}
              </div>
              {ROLES.map((role) => (
                <div className="perm-grid-row" key={role.key}>
                  <span className="perm-role">{role.label}</span>
                  {BITS.map((bit) => {
                    const bitPosition = bit.value === 4 ? 2 : bit.value === 2 ? 1 : 0;
                    const checked = (bits & (1 << (role.shift + bitPosition))) !== 0;
                    return (
                      <label
                        key={bit.key}
                        className={`perm-check ${checked ? "checked" : ""}`}
                      >
                        <input
                          type="checkbox"
                          checked={checked}
                          aria-label={`${role.label} ${bit.label}`}
                          onChange={() => toggle(role.shift, bitPosition)}
                        />
                        <span className="perm-check-letter">{bit.letter}</span>
                        <span className="perm-check-mark" aria-hidden="true">
                          {checked ? "on" : "off"}
                        </span>
                      </label>
                    );
                  })}
                </div>
              ))}
            </div>
            {error && <div className="form-error">{error}</div>}
          </>
        )}
      </div>
    </Modal>
  );
}
