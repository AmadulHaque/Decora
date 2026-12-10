import { useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { formatDate } from "../lib/money";
import type { Category, Dashboard as DashboardData, Transaction } from "../lib/types";
import type { I18n } from "../i18n";
import { Card, EmptyState, Icon, Money } from "../components/ui";

export default function Dashboard(props: {
  i18n: I18n;
  onQuickAdd: (kind: "income" | "expense") => void;
  onNavigate: (route: "transactions" | "reports") => void;
  onOpenAccount: (id: string) => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const [data, setData] = useState<DashboardData | null>(null);
  const [categories, setCategories] = useState<Category[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    Promise.all([api.getDashboard(), api.getCategories("")])
      .then(([d, c]) => {
        setData(d);
        setCategories(c);
      })
      .catch((e) => setError(errorMessage(e)));
  }, []);

  const categoriesByID = useMemo(() => {
    const map: Record<string, Category> = {};
    for (const c of categories) map[c.id] = c;
    return map;
  }, [categories]);

  const accountsByID = useMemo(() => {
    const map: Record<string, string> = {};
    for (const a of data?.accounts ?? []) map[a.id] = a.name;
    return map;
  }, [data]);

  if (error) {
    return (
      <div className="form-error">
        {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
      </div>
    );
  }
  if (!data) return <p className="text-muted">{t("common.loading")}</p>;

  const spending = Object.entries(data.expenseByCategory)
    .map(([id, amount]) => ({
      id,
      amount,
      name: categoriesByID[id]?.name ?? "—",
      color: categoriesByID[id]?.color ?? "#64748b",
    }))
    .sort((a, b) => b.amount - a.amount);
  const maxSpend = spending[0]?.amount ?? 0;

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("dashboard.title")}</h1>
          <p className="page-subtitle">{t("app.tagline")}</p>
        </div>
        <div className="page-actions">
          <button className="btn secondary" onClick={() => props.onQuickAdd("income")}>
            <Icon name="plus" size={16} /> {t("transactions.income")}
          </button>
          <button className="btn primary" onClick={() => props.onQuickAdd("expense")}>
            <Icon name="plus" size={16} /> {t("transactions.expense")}
          </button>
        </div>
      </header>

      <div className="stat-grid">
        <Card>
          <div className="card-title">{t("dashboard.totalBalance")}</div>
          <div className="stat-value">
            <Money amount={data.totalBalance} bengali={bengaliNumerals} />
          </div>
          <div className="stat-hint">
            {data.accounts.length} {t("dashboard.accounts")}
          </div>
        </Card>

        <Card>
          <div className="card-title">{t("dashboard.monthIncome")}</div>
          <div className="stat-value income">
            <Money amount={data.monthIncome} bengali={bengaliNumerals} />
          </div>
          <div className="stat-hint">
            {t("dashboard.vsPrev")}:{" "}
            <Money amount={data.prevIncome} bengali={bengaliNumerals} />
          </div>
        </Card>

        <Card>
          <div className="card-title">{t("dashboard.monthExpense")}</div>
          <div className="stat-value expense">
            <Money amount={data.monthExpense} bengali={bengaliNumerals} />
          </div>
          <div className="stat-hint">
            {t("dashboard.savings")}:{" "}
            <Money amount={data.monthSavings} bengali={bengaliNumerals} />
          </div>
        </Card>

        <Card>
          <div className="card-title">
            {t("dashboard.receivable")} / {t("dashboard.payable")}
          </div>
          <div className="stat-value income">
            <Money amount={data.receivable} bengali={bengaliNumerals} />
          </div>
          <div className="stat-hint">
            {data.receivablePeople} {t("dashboard.people")} •{" "}
            {t("dashboard.payable")}{" "}
            <Money amount={data.payable} bengali={bengaliNumerals} /> (
            {data.payablePeople})
          </div>
        </Card>
      </div>

      <div className="two-col">
        <Card>
          <div className="card-title">{t("dashboard.accounts")}</div>
          <div className="tx-list">
            {data.accounts.map((a) => (
              <div
                key={a.id}
                className="tx-row"
                style={{ cursor: "pointer" }}
                onClick={() => props.onOpenAccount(a.id)}
                role="button"
                tabIndex={0}
                onKeyDown={(e) => {
                  if (e.key === "Enter") props.onOpenAccount(a.id);
                }}
              >
                <div className="tx-icon">৳</div>
                <div className="tx-main">
                  <div className="tx-title">{a.name}</div>
                  <div className="tx-meta">{t(`accounts.type.${a.type}`)}</div>
                </div>
                <div className={`tx-amount ${a.balance < 0 ? "amount-negative" : ""}`}>
                  <Money amount={a.balance} bengali={bengaliNumerals} />
                </div>
              </div>
            ))}
          </div>
        </Card>

        <Card>
          <div className="card-title">{t("dashboard.spending")}</div>
          {spending.length === 0 ? (
            <p className="text-muted" style={{ padding: "12px 0" }}>
              {t("dashboard.noSpending")}
            </p>
          ) : (
            <div>
              {spending.slice(0, 6).map((s) => (
                <div className="category-row" key={s.id}>
                  <div className="category-name">
                    <span className="dot" style={{ background: s.color }} />
                    {s.name}
                  </div>
                  <div>
                    <Money amount={s.amount} bengali={bengaliNumerals} />
                  </div>
                  <div className="category-bar">
                    <span
                      style={{
                        width: `${maxSpend ? (s.amount / maxSpend) * 100 : 0}%`,
                        background: s.color,
                      }}
                    />
                  </div>
                </div>
              ))}
            </div>
          )}
        </Card>
      </div>

      <Card>
        <div className="card-title" style={{ display: "flex", justifyContent: "space-between" }}>
          <span>{t("dashboard.recent")}</span>
          <button
            className="btn secondary small"
            onClick={() => props.onNavigate("transactions")}
          >
            {t("nav.transactions")}
          </button>
        </div>
        {data.recent.length === 0 ? (
          <EmptyState
            title={t("dashboard.empty")}
            action={
              <button className="btn primary" onClick={() => props.onQuickAdd("expense")}>
                {t("transactions.new")}
              </button>
            }
          />
        ) : (
          <div className="tx-list">
            {data.recent.map((tx) => (
              <TxRow
                key={tx.id}
                tx={tx}
                category={tx.categoryId ? categoriesByID[tx.categoryId] : undefined}
                accountName={accountsByID[tx.accountId] ?? ""}
                toAccountName={tx.toAccountId ? accountsByID[tx.toAccountId] : ""}
                i18n={props.i18n}
              />
            ))}
          </div>
        )}
      </Card>
    </>
  );
}

export function txSign(tx: Transaction): 1 | -1 | 0 {
  if (tx.kind === "income" || tx.kind === "loan_in" || tx.kind === "loan_repayment_in") return 1;
  if (
    tx.kind === "expense" ||
    tx.kind === "loan_out" ||
    tx.kind === "loan_repayment_out"
  )
    return -1;
  if (tx.kind === "adjustment") return tx.direction === "in" ? 1 : -1;
  return 0;
}

export function TxRow(props: {
  tx: Transaction;
  category?: Category;
  accountName: string;
  toAccountName?: string;
  i18n: I18n;
  onDelete?: () => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const { tx } = props;
  const sign = txSign(tx);
  const label =
    props.category?.name ??
    t(`transactions.${tx.kind}`) ??
    tx.kind;

  return (
    <div className="tx-row">
      <div
        className="tx-icon"
        aria-hidden="true"
      >
        {props.category?.name?.charAt(0) ?? "৳"}
      </div>
      <div className="tx-main">
        <div className="tx-title">
          {label}
          {tx.note ? ` — ${tx.note}` : ""}
        </div>
        <div className="tx-meta">
          {formatDate(tx.date, bengaliNumerals)} • {props.accountName}
          {tx.toAccountId ? ` → ${props.toAccountName ?? ""}` : ""}
        </div>
      </div>
      <div
        className={`tx-amount ${sign > 0 ? "amount-positive" : sign < 0 ? "amount-negative" : ""}`}
      >
        {sign === 0 ? (
          <Money amount={tx.amount} bengali={bengaliNumerals} />
        ) : (
          <Money amount={sign * tx.amount} bengali={bengaliNumerals} showSign />
        )}
      </div>
      {props.onDelete && (
        <button
          className="icon-button"
          aria-label={t("common.delete")}
          onClick={props.onDelete}
        >
          <Icon name="close" size={16} />
        </button>
      )}
    </div>
  );
}
