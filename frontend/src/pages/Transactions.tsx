import { useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { formatDate, monthRange } from "../lib/money";
import { toast } from "../lib/toast";
import type { AccountView, Category, Transaction } from "../lib/types";
import type { I18n } from "../i18n";
import { EmptyState, Icon, Money, SkeletonRows } from "../components/ui";
import { TxRow } from "../components/TransactionRow";
import ConfirmDialog from "../components/ConfirmDialog";

export default function Transactions(props: {
  i18n: I18n;
  refreshKey: number;
  accountId?: string;
  onClearAccount: () => void;
  onNew: () => void;
  onEdit: (tx: Transaction) => void;
  onChanged: () => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const now = new Date();
  const [year, setYear] = useState(now.getFullYear());
  const [month, setMonth] = useState(now.getMonth() + 1);
  const [transactions, setTransactions] = useState<Transaction[]>([]);
  const [accounts, setAccounts] = useState<AccountView[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [pendingDelete, setPendingDelete] = useState<Transaction | null>(null);

  useEffect(() => {
    let alive = true;
    const { from, to } = monthRange(year, month);
    Promise.all([
      api.getTransactions({ from, to, accountId: props.accountId, limit: 500 }),
      api.getAccountViews(false),
      api.getCategories(""),
    ])
      .then(([txs, accs, cats]) => {
        if (!alive) return;
        setTransactions(txs);
        setAccounts(accs);
        setCategories(cats);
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
  }, [year, month, props.accountId, props.refreshKey]);

  const categoriesByID = useMemo(() => {
    const map: Record<string, Category> = {};
    for (const c of categories) map[c.id] = c;
    return map;
  }, [categories]);

  const accountsByID = useMemo(() => {
    const map: Record<string, string> = {};
    for (const a of accounts) map[a.id] = a.name;
    return map;
  }, [accounts]);

  const totals = useMemo(() => {
    let income = 0;
    let expense = 0;
    for (const tx of transactions) {
      if (tx.kind === "income") income += tx.amount;
      if (tx.kind === "expense") expense += tx.amount;
    }
    return { income, expense };
  }, [transactions]);

  const groups = useMemo(() => {
    const map = new Map<string, Transaction[]>();
    for (const tx of transactions) {
      const list = map.get(tx.date) ?? [];
      list.push(tx);
      map.set(tx.date, list);
    }
    return [...map.entries()].sort((a, b) => (a[0] < b[0] ? 1 : -1));
  }, [transactions]);

  function shiftMonth(delta: number) {
    const d = new Date(year, month - 1 + delta, 1);
    setYear(d.getFullYear());
    setMonth(d.getMonth() + 1);
  }

  async function remove(tx: Transaction) {
    await api.deleteTransaction(tx.id);
    setTransactions((prev) => prev.filter((item) => item.id !== tx.id));
    props.onChanged();
    toast(t("transactions.deleted"), {
      action: {
        label: t("common.undo"),
        onClick: () => {
          api
            .restoreTransaction(tx.id)
            .then(() => {
              toast(t("transactions.restored"));
              props.onChanged();
            })
            .catch((e) => toast(errorMessage(e), { tone: "error" }));
        },
      },
    });
  }

  const monthLabel = formatDate(
    `${year}-${String(month).padStart(2, "0")}-01`,
    bengaliNumerals,
  )
    .split(" ")
    .slice(1)
    .join(" ");

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("transactions.title")}</h1>
          {props.accountId && (
            <p className="page-subtitle">
              {accountsByID[props.accountId] ?? ""}{" "}
              <button className="btn secondary small" onClick={props.onClearAccount}>
                {t("common.all")}
              </button>
            </p>
          )}
        </div>
        <div className="page-actions">
          <div className="month-nav">
            <button className="icon-button" onClick={() => shiftMonth(-1)} aria-label="Previous month">
              ‹
            </button>
            <span className="month-label">{monthLabel}</span>
            <button className="icon-button" onClick={() => shiftMonth(1)} aria-label="Next month">
              ›
            </button>
          </div>
          <button className="btn primary" onClick={props.onNew}>
            <Icon name="plus" size={16} /> {t("transactions.new")}
          </button>
        </div>
      </header>

      {error && (
        <div className="form-error" style={{ marginBottom: 16 }}>
          {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
        </div>
      )}

      <div className="summary-strip">
        <span>
          {t("transactions.totalIncome")}:{" "}
          <strong className="amount-positive">
            <Money amount={totals.income} bengali={bengaliNumerals} />
          </strong>
        </span>
        <span>
          {t("transactions.totalExpense")}:{" "}
          <strong className="amount-negative">
            <Money amount={totals.expense} bengali={bengaliNumerals} />
          </strong>
        </span>
        <span>
          {t("dashboard.savings")}:{" "}
          <strong>
            <Money amount={totals.income - totals.expense} bengali={bengaliNumerals} />
          </strong>
        </span>
      </div>

      {loading && transactions.length === 0 ? (
        <div className="card list-card">
          <SkeletonRows rows={7} />
        </div>
      ) : groups.length === 0 ? (
        <EmptyState
          title={t("transactions.empty")}
          action={
            <button className="btn primary" onClick={props.onNew}>
              {t("transactions.new")}
            </button>
          }
        />
      ) : (
        groups.map(([date, list]) => (
          <div className="date-group" key={date}>
            <div className="date-group-title">{formatDate(date, bengaliNumerals)}</div>
            <div className="card list-card">
              <div className="tx-list">
                {list.map((tx) => (
                  <TxRow
                    key={tx.id}
                    tx={tx}
                    category={tx.categoryId ? categoriesByID[tx.categoryId] : undefined}
                    accountName={accountsByID[tx.accountId] ?? ""}
                    toAccountName={tx.toAccountId ? accountsByID[tx.toAccountId] : ""}
                    i18n={props.i18n}
                    onEdit={tx.loanId ? undefined : () => props.onEdit(tx)}
                    onDelete={() => setPendingDelete(tx)}
                  />
                ))}
              </div>
            </div>
          </div>
        ))
      )}

      {pendingDelete && (
        <ConfirmDialog
          title={t("transactions.deleteTitle")}
          message={t("transactions.deleteBody")}
          warning={
            pendingDelete.loanId ? t("transactions.loanDeleteWarning") : undefined
          }
          confirmLabel={t("common.delete")}
          danger
          onConfirm={() => remove(pendingDelete)}
          onClose={() => setPendingDelete(null)}
        />
      )}
    </>
  );
}
