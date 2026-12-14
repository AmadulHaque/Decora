import { useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { formatDate, monthRange } from "../lib/money";
import { toast } from "../lib/toast";
import type {
  AccountView,
  Category,
  Transaction,
  TransactionKind,
  TransactionPreset,
} from "../lib/types";
import type { I18n } from "../i18n";
import { EmptyState, Icon, Money, SkeletonRows } from "../components/ui";
import { TxRow } from "../components/TransactionRow";
import ConfirmDialog from "../components/ConfirmDialog";
import { useCachedQuery } from "../lib/cache";

const EMPTY_TRANSACTIONS: Transaction[] = [];
const EMPTY_ACCOUNTS: AccountView[] = [];
const EMPTY_CATEGORIES: Category[] = [];

const KINDS: TransactionKind[] = [
  "income",
  "expense",
  "transfer",
  "adjustment",
  "loan_out",
  "loan_in",
  "loan_repayment_in",
  "loan_repayment_out",
];

export default function Transactions(props: {
  i18n: I18n;
  refreshKey: number;
  accountId?: string;
  preset?: TransactionPreset;
  onPresetConsumed?: () => void;
  onClearAccount: () => void;
  onNew: () => void;
  onEdit: (tx: Transaction) => void;
  onChanged: () => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const now = new Date();
  const initialRange = monthRange(now.getFullYear(), now.getMonth() + 1);
  const [from, setFrom] = useState(initialRange.from);
  const [to, setTo] = useState(initialRange.to);
  const [searchInput, setSearchInput] = useState("");
  const [search, setSearch] = useState("");
  const [categoryId, setCategoryId] = useState("");
  const [kind, setKind] = useState<TransactionKind | "">("");
  const [accountId, setAccountId] = useState(props.accountId ?? "");
  const [pendingDelete, setPendingDelete] = useState<Transaction | null>(null);

  const filtersKey = [from, to, accountId, categoryId, kind, search].join("\u0000");
  const query = useCachedQuery(
    `finance:transactions:${filtersKey}`,
    async () => {
      const [txs, accs, cats] = await Promise.all([
        api.getTransactions({
          from: from || undefined,
          to: to || undefined,
          accountId: accountId || undefined,
          categoryId: categoryId || undefined,
          kinds: kind ? [kind] : undefined,
          search: search || undefined,
          limit: 500,
        }),
        api.getAccountViews(false),
        api.getCategories(""),
      ]);
      return { transactions: txs, accounts: accs, categories: cats };
    },
    props.refreshKey,
  );
  const transactions = query.data?.transactions ?? EMPTY_TRANSACTIONS;
  const accounts = query.data?.accounts ?? EMPTY_ACCOUNTS;
  const categories = query.data?.categories ?? EMPTY_CATEGORIES;
  const error = query.error;
  const loading = query.loading;

  useEffect(() => {
    const timer = window.setTimeout(() => setSearch(searchInput.trim()), 220);
    return () => window.clearTimeout(timer);
  }, [searchInput]);

  useEffect(() => {
    setAccountId(props.accountId ?? "");
  }, [props.accountId]);

  useEffect(() => {
    if (!props.preset) return;
    setFrom(props.preset.from ?? "");
    setTo(props.preset.to ?? "");
    setCategoryId(props.preset.categoryId ?? "");
    setKind(props.preset.kind ?? "");
    setAccountId(props.preset.accountId ?? "");
    setSearchInput("");
    setSearch("");
    props.onPresetConsumed?.();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.preset?.nonce]);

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
    const base = from ? new Date(`${from}T00:00:00`) : new Date();
    const d = new Date(base.getFullYear(), base.getMonth() + delta, 1);
    const range = monthRange(d.getFullYear(), d.getMonth() + 1);
    setFrom(range.from);
    setTo(range.to);
  }

  function clearFilters() {
    setSearchInput("");
    setSearch("");
    setCategoryId("");
    setKind("");
    setAccountId("");
    props.onClearAccount();
    const range = monthRange(now.getFullYear(), now.getMonth() + 1);
    setFrom(range.from);
    setTo(range.to);
  }

  async function remove(tx: Transaction) {
    await api.deleteTransaction(tx.id);
    query.setData((prev) =>
      prev
        ? {
            ...prev,
            transactions: prev.transactions.filter((item) => item.id !== tx.id),
          }
        : prev,
    );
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

  const monthLabel = from
    ? formatDate(from, bengaliNumerals).split(" ").slice(1).join(" ")
    : t("common.all");
  const hasFilters = Boolean(search || categoryId || kind || accountId);

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("transactions.title")}</h1>
          <p className="page-subtitle">{t("transactions.subtitle")}</p>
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

      <div className="filter-bar">
        <label className="filter-search">
          <Icon name="search" size={14} />
          <input
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder={t("transactions.searchPlaceholder")}
            aria-label={t("common.search")}
          />
        </label>
        <label className="filter-field">
          <span>{t("common.category")}</span>
          <select value={categoryId} onChange={(e) => setCategoryId(e.target.value)}>
            <option value="">{t("common.all")}</option>
            {categories.map((category) => (
              <option key={category.id} value={category.id}>
                {category.name}
              </option>
            ))}
          </select>
        </label>
        <label className="filter-field">
          <span>{t("transactions.kind")}</span>
          <select
            value={kind}
            onChange={(e) => setKind(e.target.value as TransactionKind | "")}
          >
            <option value="">{t("transactions.allTypes")}</option>
            {KINDS.map((item) => (
              <option key={item} value={item}>
                {t(`transactions.${item}`)}
              </option>
            ))}
          </select>
        </label>
        <label className="filter-field">
          <span>{t("common.account")}</span>
          <select value={accountId} onChange={(e) => setAccountId(e.target.value)}>
            <option value="">{t("common.all")}</option>
            {accounts.map((account) => (
              <option key={account.id} value={account.id}>
                {account.name}
              </option>
            ))}
          </select>
        </label>
        <label className="filter-field">
          <span>{t("transactions.from")}</span>
          <input type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
        </label>
        <label className="filter-field">
          <span>{t("transactions.to")}</span>
          <input type="date" value={to} onChange={(e) => setTo(e.target.value)} />
        </label>
        <button className="btn ghost small" onClick={clearFilters}>
          <Icon name="close" size={13} /> {t("transactions.clearFilters")}
        </button>
      </div>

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
          hint={hasFilters ? t("transactions.emptyFiltered") : undefined}
          action={
            hasFilters ? (
              <button className="btn secondary" onClick={clearFilters}>
                {t("transactions.clearFilters")}
              </button>
            ) : (
              <button className="btn primary" onClick={props.onNew}>
                {t("transactions.new")}
              </button>
            )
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
