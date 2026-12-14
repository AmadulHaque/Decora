import { useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { formatDate } from "../lib/money";
import { toast } from "../lib/toast";
import type { AccountView, Category, Transaction } from "../lib/types";
import type { I18n } from "../i18n";
import { EmptyState, Icon, Money, SkeletonRows } from "../components/ui";
import ConfirmDialog from "../components/ConfirmDialog";
import { txSign } from "../components/TransactionRow";
import { useCachedQuery } from "../lib/cache";

const EMPTY_TRANSACTIONS: Transaction[] = [];
const EMPTY_ACCOUNTS: AccountView[] = [];
const EMPTY_CATEGORIES: Category[] = [];

function fill(template: string, count: number): string {
  return template.replace("{count}", String(count));
}

export default function Trash(props: {
  i18n: I18n;
  refreshKey: number;
  onChanged: () => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const query = useCachedQuery(
    "finance:trash",
    async () => {
      const [txs, accs, cats] = await Promise.all([
        api.getTransactions({ trash: true, limit: 1000 }),
        api.getAccountViews(true),
        api.getCategories(""),
      ]);
      return { transactions: txs, accounts: accs, categories: cats };
    },
    props.refreshKey,
  );
  const transactions = query.data?.transactions ?? EMPTY_TRANSACTIONS;
  const accounts = query.data?.accounts ?? EMPTY_ACCOUNTS;
  const categories = query.data?.categories ?? EMPTY_CATEGORIES;
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const loading = query.loading;
  const [actionError, setActionError] = useState("");
  const error = actionError || query.error;
  const [purgeOpen, setPurgeOpen] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    setSelected((prev) => {
      if (prev.size === 0) return prev;
      const ids = new Set(transactions.map((tx) => tx.id));
      const next = new Set([...prev].filter((id) => ids.has(id)));
      return next.size === prev.size ? prev : next;
    });
  }, [transactions]);

  const categoriesById = useMemo(() => {
    const map: Record<string, Category> = {};
    for (const c of categories) map[c.id] = c;
    return map;
  }, [categories]);

  const accountsById = useMemo(() => {
    const map: Record<string, string> = {};
    for (const a of accounts) map[a.id] = a.name;
    return map;
  }, [accounts]);

  const selectedList = useMemo(
    () => transactions.filter((tx) => selected.has(tx.id)),
    [transactions, selected],
  );
  const allSelected = transactions.length > 0 && selected.size === transactions.length;
  const loanSelected = selectedList.some((tx) => Boolean(tx.loanId));

  function toggle(id: string) {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  function toggleAll() {
    setSelected(allSelected ? new Set() : new Set(transactions.map((tx) => tx.id)));
  }

  async function restore(ids: string[]) {
    if (ids.length === 0) return;
    setBusy(true);
    setActionError("");
    try {
      await api.restoreTransactions(ids);
      query.setData((prev) =>
        prev
          ? { ...prev, transactions: prev.transactions.filter((tx) => !ids.includes(tx.id)) }
          : prev,
      );
      setSelected(new Set());
      toast(fill(t("trash.restored"), ids.length));
      props.onChanged();
    } catch (e) {
      setActionError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  async function purge(ids: string[]) {
    await api.purgeTransactions(ids);
    query.setData((prev) =>
      prev
        ? { ...prev, transactions: prev.transactions.filter((tx) => !ids.includes(tx.id)) }
        : prev,
    );
    setSelected(new Set());
    toast(fill(t("trash.purged"), ids.length));
    props.onChanged();
  }

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("trash.title")}</h1>
          <p className="page-subtitle">{t("trash.subtitle")}</p>
        </div>
      </header>

      {error && (
        <div className="form-error" style={{ marginBottom: 16 }}>
          {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
        </div>
      )}

      {loading && transactions.length === 0 ? (
        <div className="card">
          <SkeletonRows rows={5} />
        </div>
      ) : transactions.length === 0 ? (
        <EmptyState
          title={t("trash.empty")}
          hint={t("trash.emptyHint")}
          mark={<Icon name="trash" size={20} />}
        />
      ) : (
        <>
          <div className="trash-toolbar">
            <label className="check-inline">
              <input
                type="checkbox"
                checked={allSelected}
                onChange={toggleAll}
                aria-label={t("trash.selectAll")}
              />
              <span>{allSelected ? t("common.all") : t("trash.selectAll")}</span>
            </label>
            <span className="text-faint text-small">
              {fill(t("trash.selected"), selected.size)}
            </span>
            <div className="spacer" />
            <button
              className="btn secondary"
              disabled={selected.size === 0 || busy}
              onClick={() => void restore([...selected])}
            >
              <Icon name="refresh" size={14} /> {t("trash.restore")}
            </button>
            <button
              className="btn danger"
              disabled={selected.size === 0 || busy}
              onClick={() => setPurgeOpen(true)}
            >
              <Icon name="trash" size={14} /> {t("trash.deleteForever")}
            </button>
          </div>

          <div className="card list-card">
            <div className="tx-list">
              {transactions.map((tx) => {
                const category = tx.categoryId ? categoriesById[tx.categoryId] : undefined;
                const sign = txSign(tx);
                return (
                  <div className={`tx-row selectable ${selected.has(tx.id) ? "selected" : ""}`} key={tx.id}>
                    <input
                      type="checkbox"
                      checked={selected.has(tx.id)}
                      onChange={() => toggle(tx.id)}
                      aria-label={`Select ${category?.name ?? tx.kind}`}
                    />
                    <div className="tx-icon" aria-hidden="true">
                      {category?.name?.charAt(0) ?? "৳"}
                    </div>
                    <div className="tx-main">
                      <div className="tx-title">
                        {category?.name ?? t(`transactions.${tx.kind}`)}
                        {tx.note ? ` — ${tx.note}` : ""}
                      </div>
                      <div className="tx-meta">
                        {formatDate(tx.date, bengaliNumerals)} • {accountsById[tx.accountId] ?? ""}
                        {tx.loanId ? " · loan" : ""}
                        {tx.deletedAt
                          ? ` · ${t("trash.deletedAt")} ${new Date(tx.deletedAt).toLocaleString()}`
                          : ""}
                      </div>
                    </div>
                    <div
                      className={`tx-amount ${
                        sign > 0 ? "amount-positive" : sign < 0 ? "amount-negative" : ""
                      }`}
                    >
                      {sign === 0 ? (
                        <Money amount={tx.amount} bengali={bengaliNumerals} />
                      ) : (
                        <Money amount={sign * tx.amount} bengali={bengaliNumerals} showSign />
                      )}
                    </div>
                    <div className="row-actions">
                      <button
                        className="icon-button small"
                        title={t("trash.restore")}
                        aria-label={t("trash.restore")}
                        onClick={() => void restore([tx.id])}
                      >
                        <Icon name="refresh" size={14} />
                      </button>
                      <button
                        className="icon-button small danger"
                        title={t("trash.deleteForever")}
                        aria-label={t("trash.deleteForever")}
                        onClick={() => {
                          setSelected(new Set([tx.id]));
                          setPurgeOpen(true);
                        }}
                      >
                        <Icon name="trash" size={14} />
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        </>
      )}

      {purgeOpen && (
        <ConfirmDialog
          title={t("trash.purgeTitle")}
          message={t("trash.purgeBody")}
          warning={loanSelected ? t("trash.purgeLoanWarning") : undefined}
          confirmLabel={t("trash.deleteForever")}
          danger
          onConfirm={() => purge([...selected])}
          onClose={() => setPurgeOpen(false)}
        />
      )}
    </>
  );
}
