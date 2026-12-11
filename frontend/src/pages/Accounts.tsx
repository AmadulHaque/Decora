import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import { formatMoney, parseAmount } from "../lib/money";
import { toast } from "../lib/toast";
import type { AccountType, AccountView } from "../lib/types";
import type { I18n } from "../i18n";
import { Card, EmptyState, Icon, Modal, Money, SkeletonRows, Spinner, useAnimatedClose } from "../components/ui";
import ConfirmDialog from "../components/ConfirmDialog";

const TYPES: AccountType[] = ["cash", "mobile", "bank", "card", "other"];

const TYPE_MARK: Record<AccountType, string> = {
  cash: "৳",
  mobile: "M",
  bank: "B",
  card: "C",
  other: "O",
};

export default function Accounts(props: {
  i18n: I18n;
  refreshKey: number;
  onChanged: () => void;
  onTransfer: () => void;
  onOpenAccount: (id: string) => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const [accounts, setAccounts] = useState<AccountView[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<AccountView | undefined>();
  const [pendingArchive, setPendingArchive] = useState<AccountView | null>(null);
  const [pendingDelete, setPendingDelete] = useState<AccountView | null>(null);

  useEffect(() => {
    let alive = true;
    api
      .getAccountViews(true)
      .then((list) => {
        if (!alive) return;
        setAccounts(list);
        setError("");
      })
      .catch((e) => {
        if (alive) setError(errorMessage(e));
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [props.refreshKey]);

  const active = accounts.filter((a) => !a.isArchived);
  const archived = accounts.filter((a) => a.isArchived);

  function openCreate() {
    setEditing(undefined);
    setFormOpen(true);
  }

  function openEdit(account: AccountView) {
    setEditing(account);
    setFormOpen(true);
  }

  function replaceAccount(updated: AccountView) {
    setAccounts((prev) => prev.map((a) => (a.id === updated.id ? updated : a)));
  }

  async function archive(account: AccountView) {
    await api.setAccountArchived(account.id, true);
    replaceAccount({ ...account, isArchived: true });
    props.onChanged();
    toast(t("accounts.archivedToast"));
  }

  async function unarchive(account: AccountView) {
    await api.setAccountArchived(account.id, false);
    replaceAccount({ ...account, isArchived: false });
    props.onChanged();
    toast(t("accounts.unarchivedToast"));
  }

  async function remove(account: AccountView) {
    await api.deleteAccount(account.id);
    setAccounts((prev) => prev.filter((a) => a.id !== account.id));
    props.onChanged();
    toast(t("accounts.deletedToast"));
  }

  const total = active.reduce((sum, a) => sum + a.balance, 0);

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("accounts.title")}</h1>
          <p className="page-subtitle">
            {t("dashboard.totalBalance")}:{" "}
            <Money amount={total} bengali={bengaliNumerals} />
          </p>
        </div>
        <div className="page-actions">
          <button className="btn secondary" onClick={props.onTransfer}>
            <Icon name="transfer" size={16} /> {t("accounts.transfer")}
          </button>
          <button className="btn primary" onClick={openCreate}>
            <Icon name="plus" size={16} /> {t("accounts.new")}
          </button>
        </div>
      </header>

      {error && (
        <div className="form-error" style={{ marginBottom: 16 }}>
          {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
        </div>
      )}

      {loading && accounts.length === 0 ? (
        <div className="card">
          <SkeletonRows rows={4} />
        </div>
      ) : active.length === 0 && archived.length === 0 && !error ? (
        <EmptyState
          title={t("accounts.empty")}
          action={
            <button className="btn primary" onClick={openCreate}>
              {t("accounts.new")}
            </button>
          }
        />
      ) : (
        <>
          <div className="account-grid">
            {active.map((a) => (
              <AccountCard
                key={a.id}
                account={a}
                i18n={props.i18n}
                onOpen={() => props.onOpenAccount(a.id)}
                onEdit={() => openEdit(a)}
                onArchive={() => setPendingArchive(a)}
                onDelete={() => setPendingDelete(a)}
              />
            ))}
          </div>

          {archived.length > 0 && (
            <>
              <div className="section-heading">
                <span>{t("accounts.archived")}</span>
                <span className="text-faint text-small">{archived.length}</span>
              </div>
              <div className="account-grid">
                {archived.map((a) => (
                  <AccountCard
                    key={a.id}
                    account={a}
                    i18n={props.i18n}
                    archived
                    onOpen={() => props.onOpenAccount(a.id)}
                    onEdit={() => openEdit(a)}
                    onUnarchive={() => void unarchive(a)}
                    onDelete={() => setPendingDelete(a)}
                  />
                ))}
              </div>
            </>
          )}
        </>
      )}

      {formOpen && (
        <AccountForm
          i18n={props.i18n}
          initial={editing}
          onClose={() => setFormOpen(false)}
          onSaved={() => {
            setFormOpen(false);
            props.onChanged();
          }}
        />
      )}

      {pendingArchive && (
        <ConfirmDialog
          title={t("accounts.archiveTitle")}
          message={t("accounts.archiveBody")}
          warning={
            pendingArchive.balance !== 0
              ? t("accounts.archiveBalanceWarning").replace(
                  "{amount}",
                  formatMoney(pendingArchive.balance, {
                    bengali: bengaliNumerals,
                  }),
                )
              : undefined
          }
          confirmLabel={t("accounts.archive")}
          onConfirm={() => archive(pendingArchive)}
          onClose={() => setPendingArchive(null)}
        />
      )}

      {pendingDelete && (
        <ConfirmDialog
          title={t("accounts.deleteTitle")}
          message={t("accounts.deleteBody")}
          confirmLabel={t("accounts.delete")}
          danger
          onConfirm={() => remove(pendingDelete)}
          onClose={() => setPendingDelete(null)}
        />
      )}
    </>
  );
}

function AccountCard(props: {
  account: AccountView;
  i18n: I18n;
  archived?: boolean;
  onOpen: () => void;
  onEdit: () => void;
  onArchive?: () => void;
  onUnarchive?: () => void;
  onDelete: () => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const { account } = props;
  return (
    <Card className={`account-card ${props.archived ? "archived" : ""}`}>
      <div className="account-card-top">
        <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
          <div className="tx-icon" aria-hidden="true">
            {TYPE_MARK[account.type]}
          </div>
          <div>
            <div className="account-name">
              {account.name}
              {props.archived && <span className="badge" style={{ marginLeft: 6 }}>{t("accounts.archived")}</span>}
            </div>
            <div className="account-type">
              {t(`accounts.type.${account.type}`)}
              {account.identifier ? ` • ${account.identifier}` : ""}
            </div>
          </div>
        </div>
        <div className="row-actions">
          <button
            className="icon-button small"
            aria-label={t("common.edit")}
            title={t("common.edit")}
            onClick={props.onEdit}
          >
            <Icon name="edit" size={14} />
          </button>
          {props.archived ? (
            <button
              className="icon-button small"
              aria-label={t("accounts.unarchive")}
              title={t("accounts.unarchive")}
              onClick={props.onUnarchive}
            >
              <Icon name="refresh" size={14} />
            </button>
          ) : (
            <button
              className="icon-button small"
              aria-label={t("accounts.archive")}
              title={t("accounts.archive")}
              onClick={props.onArchive}
            >
              <Icon name="box" size={14} />
            </button>
          )}
          <button
            className="icon-button small danger"
            aria-label={t("accounts.delete")}
            title={t("accounts.delete")}
            onClick={props.onDelete}
          >
            <Icon name="trash" size={14} />
          </button>
        </div>
      </div>

      <div className={`account-balance ${account.balance < 0 ? "negative" : ""}`}>
        <Money amount={account.balance} bengali={bengaliNumerals} />
      </div>

      <button className="btn secondary small" style={{ marginTop: 12 }} onClick={props.onOpen}>
        {t("nav.transactions")}
      </button>
    </Card>
  );
}

function AccountForm(props: {
  i18n: I18n;
  initial?: AccountView;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = props.i18n;
  const editing = Boolean(props.initial);
  const { closing, close } = useAnimatedClose(props.onClose);
  const [name, setName] = useState(props.initial?.name ?? "");
  const [type, setType] = useState<AccountType>(props.initial?.type ?? "cash");
  const [provider, setProvider] = useState(props.initial?.provider ?? "");
  const [identifier, setIdentifier] = useState(props.initial?.identifier ?? "");
  const [opening, setOpening] = useState(
    props.initial
      ? String(props.initial.openingBalance / 100).replace(/\.0+$/, "")
      : "",
  );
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
      const input = {
        name: name.trim(),
        type,
        provider: provider.trim() || undefined,
        identifier: identifier.trim() || undefined,
        openingBalance,
        sortOrder: props.initial?.sortOrder ?? 0,
      };
      if (props.initial) await api.updateAccount(props.initial.id, input);
      else await api.createAccount(input);
      toast(editing ? t("accounts.updatedToast") : t("accounts.savedToast"));
      close(props.onSaved);
    } catch (err) {
      setError(errorMessage(err));
      setSaving(false);
    }
  }

  return (
    <Modal
      title={editing ? t("accounts.editTitle") : t("accounts.new")}
      onClose={close}
      closing={closing}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={() => close()}>
            {t("common.cancel")}
          </button>
          <button className="btn primary" type="submit" form="account-form" disabled={saving}>
            {saving && <Spinner size={13} />}
            {saving ? t("common.saving") : t("common.save")}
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
