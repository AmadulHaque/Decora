import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import { parseAmount } from "../lib/money";
import type { AccountType, AccountView } from "../lib/types";
import type { I18n } from "../i18n";
import { Card, EmptyState, Icon, Modal, Money } from "../components/ui";

const TYPES: AccountType[] = ["cash", "mobile", "bank", "card", "other"];

const TYPE_MARK: Record<AccountType, string> = {
  cash: "৳",
  mobile: "ম",
  bank: "ব",
  card: "ক",
  other: "অ",
};

export default function Accounts(props: {
  i18n: I18n;
  onChanged: () => void;
  onTransfer: () => void;
  onOpenAccount: (id: string) => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const [accounts, setAccounts] = useState<AccountView[]>([]);
  const [error, setError] = useState("");
  const [showForm, setShowForm] = useState(false);

  useEffect(() => {
    api
      .getAccountViews(false)
      .then(setAccounts)
      .catch((e) => setError(errorMessage(e)));
  }, []);

  async function archive(id: string) {
    if (!window.confirm(t("common.confirmDelete"))) return;
    try {
      await api.setAccountArchived(id, true);
      setAccounts((prev) => prev.filter((a) => a.id !== id));
      props.onChanged();
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("accounts.title")}</h1>
          <p className="page-subtitle">{t("dashboard.totalBalance")}:{" "}
            <Money
              amount={accounts.reduce((sum, a) => sum + a.balance, 0)}
              bengali={bengaliNumerals}
            />
          </p>
        </div>
        <div className="page-actions">
          <button className="btn secondary" onClick={props.onTransfer}>
            <Icon name="transfer" size={16} /> {t("accounts.transfer")}
          </button>
          <button className="btn primary" onClick={() => setShowForm(true)}>
            <Icon name="plus" size={16} /> {t("accounts.new")}
          </button>
        </div>
      </header>

      {error && (
        <div className="form-error" style={{ marginBottom: 16 }}>
          {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
        </div>
      )}

      {accounts.length === 0 && !error ? (
        <EmptyState
          title={t("accounts.empty")}
          action={
            <button className="btn primary" onClick={() => setShowForm(true)}>
              {t("accounts.new")}
            </button>
          }
        />
      ) : (
        <div className="account-grid">
          {accounts.map((a) => (
            <Card key={a.id} className="account-card">
              <div className="account-card-top">
                <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
                  <div className="tx-icon" aria-hidden="true">
                    {TYPE_MARK[a.type]}
                  </div>
                  <div>
                    <div className="account-name">{a.name}</div>
                    <div className="account-type">
                      {t(`accounts.type.${a.type}`)}
                      {a.identifier ? ` • ${a.identifier}` : ""}
                    </div>
                  </div>
                </div>
                <button
                  className="icon-button"
                  aria-label={t("accounts.archive")}
                  title={t("accounts.archive")}
                  onClick={() => archive(a.id)}
                >
                  <Icon name="close" size={16} />
                </button>
              </div>

              <div className={`account-balance ${a.balance < 0 ? "negative" : ""}`}>
                <Money amount={a.balance} bengali={bengaliNumerals} />
              </div>

              <button
                className="btn secondary small"
                style={{ marginTop: 12 }}
                onClick={() => props.onOpenAccount(a.id)}
              >
                {t("nav.transactions")}
              </button>
            </Card>
          ))}
        </div>
      )}

      {showForm && (
        <AccountForm
          i18n={props.i18n}
          onClose={() => setShowForm(false)}
          onSaved={() => {
            setShowForm(false);
            props.onChanged();
          }}
        />
      )}
    </>
  );
}

function AccountForm(props: {
  i18n: I18n;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = props.i18n;
  const [name, setName] = useState("");
  const [type, setType] = useState<AccountType>("cash");
  const [provider, setProvider] = useState("");
  const [identifier, setIdentifier] = useState("");
  const [opening, setOpening] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!name.trim()) {
      setError(t("accounts.name"));
      return;
    }
    const openingBalance = opening.trim() ? parseAmount(opening) : 0;
    if (!Number.isFinite(openingBalance)) {
      setError(t("common.amount"));
      return;
    }
    setSaving(true);
    try {
      await api.createAccount({
        name: name.trim(),
        type,
        provider: provider.trim() || undefined,
        identifier: identifier.trim() || undefined,
        openingBalance,
      });
      props.onSaved();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal
      title={t("accounts.new")}
      onClose={props.onClose}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={props.onClose}>
            {t("common.cancel")}
          </button>
          <button className="btn primary" type="submit" form="account-form" disabled={saving}>
            {t("common.save")}
          </button>
        </>
      }
    >
      <form id="account-form" className="form-grid" onSubmit={submit}>
        <label className="field">
          <span>{t("accounts.name")}</span>
          <input autoFocus value={name} onChange={(e) => setName(e.target.value)} />
        </label>

        <div className="form-row">
          <label className="field">
            <span>{t("accounts.type")}</span>
            <select value={type} onChange={(e) => setType(e.target.value as AccountType)}>
              {TYPES.map((typ) => (
                <option key={typ} value={typ}>
                  {t(`accounts.type.${typ}`)}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>{t("accounts.opening")}</span>
            <input
              inputMode="decimal"
              placeholder="0"
              value={opening}
              onChange={(e) => setOpening(e.target.value)}
            />
          </label>
        </div>

        <div className="form-row">
          <label className="field">
            <span>{t("accounts.provider")}</span>
            <input value={provider} onChange={(e) => setProvider(e.target.value)} />
          </label>
          <label className="field">
            <span>{t("accounts.identifier")}</span>
            <input value={identifier} onChange={(e) => setIdentifier(e.target.value)} />
          </label>
        </div>

        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}
