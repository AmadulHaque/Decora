import { useCallback, useEffect, useMemo, useState } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import { formatDate } from "../lib/money";
import { toast } from "../lib/toast";
import type {
  Bill,
  BudgetProgress,
  CashFlowPoint,
  Category,
  DashboardPeriod,
  FinanceRoute,
  PeriodDashboard,
  Transaction,
  TransactionPreset,
} from "../lib/types";
import { Icon, Money, Progress, SkeletonRows } from "../components/ui";
import ConfirmDialog from "../components/ConfirmDialog";
import { txSign } from "../components/TransactionRow";
import CommandPalette from "../components/CommandPalette";
import { useCachedQuery } from "../lib/cache";

const EMPTY_CASHFLOW: CashFlowPoint[] = [];
const EMPTY_BUDGETS: BudgetProgress[] = [];
const EMPTY_BILLS: Bill[] = [];
const EMPTY_CATEGORIES: Category[] = [];

type Preset = Omit<TransactionPreset, "nonce">;

export default function Dashboard(props: {
  i18n: I18n;
  refreshKey: number;
  onEditTransaction: (tx: Transaction) => void;
  onChanged: () => void;
  onNewTransaction: () => void;
  onNavigate: (route: FinanceRoute) => void;
  onOpenAccount: (id: string) => void;
  onOpenTransactions: (preset: Preset) => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const [period, setPeriod] = useState<DashboardPeriod>("month");
  const [month, setMonth] = useState("");
  const query = useCachedQuery(
    `finance:dashboard:${period}:${month}`,
    async () => {
      const board = await api.financeDashboard({
        period,
        month: period === "month" && month ? month : undefined,
      });
      const [recent, flow, budgetList, cats, billList] = await Promise.all([
        api.getTransactions({
          from: board.from || undefined,
          to: board.to || undefined,
          limit: 6,
        }),
        api.getCashFlow(6),
        api.getBudgets(),
        api.getCategories(""),
        api.getBills(),
      ]);
      return {
        board,
        recent,
        flow,
        budgets: budgetList,
        categories: cats,
        bills: billList,
      };
    },
    props.refreshKey,
  );
  const data: PeriodDashboard | null = query.data?.board ?? null;
  const recent = query.data?.recent ?? [];
  const cashflow = query.data?.flow ?? EMPTY_CASHFLOW;
  const budgets = query.data?.budgets ?? EMPTY_BUDGETS;
  const bills = query.data?.bills ?? EMPTY_BILLS;
  const categories = query.data?.categories ?? EMPTY_CATEGORIES;
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<Transaction | null>(null);

  const openPalette = useCallback(() => setPaletteOpen(true), []);

  useEffect(() => {
    function onKey(e: globalThis.KeyboardEvent) {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPaletteOpen((open) => !open);
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const categoriesById = useMemo(() => {
    const map: Record<string, Category> = {};
    for (const c of categories) map[c.id] = c;
    return map;
  }, [categories]);

  const accountsById = useMemo(() => {
    const map: Record<string, string> = {};
    for (const a of data?.accounts ?? []) map[a.id] = a.name;
    return map;
  }, [data]);

  async function remove(tx: Transaction) {
    await api.deleteTransaction(tx.id);
    query.setData((prev) =>
      prev
        ? { ...prev, recent: prev.recent.filter((item) => item.id !== tx.id) }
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

  if (query.error && !data) {
    return (
      <div className="form-error">
        {query.error === "backend_unavailable"
          ? t("common.backendUnavailable")
          : query.error}
      </div>
    );
  }

  const periodLabel = data?.label ?? "This month";
  const range = data ? { from: data.from, to: data.to } : {};
  const dashboardAccounts = data?.accounts ?? [];
  const expenseCategories = Object.entries(data?.expenseByCategory ?? {})
    .map(([id, amount]) => ({
      id,
      name: categoriesById[id]?.name ?? (id ? id : "Uncategorised"),
      amount,
    }))
    .sort((a, b) => b.amount - a.amount);
  const maxCategory = Math.max(1, ...expenseCategories.map((item) => item.amount));
  const maxFlow = Math.max(1, ...cashflow.flatMap((p) => [p.income, p.expense]));
  const budgetsToShow = [...budgets].sort((a, b) => b.percent - a.percent).slice(0, 4);
  const dueBills = bills.filter(
    (bill) => bill.status === "overdue" || bill.status === "due_soon",
  );
  const overdueBills = dueBills.filter((bill) => bill.status === "overdue").length;
  const dueSoonBills = dueBills.length - overdueBills;
  const monthValue = month || (data?.from ? data.from.slice(0, 7) : "");

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("dashboard.title")}</h1>
          <p className="page-subtitle">A calm overview of where your money is going.</p>
        </div>
      </header>

      <div className="dashboard-toolbar">
        <div className="segmented">
          <button
            type="button"
            className={period === "today" ? "active" : ""}
            onClick={() => {
              setMonth("");
              setPeriod("today");
            }}
          >
            Today
          </button>
          <button
            type="button"
            className={period === "month" && !month ? "active" : ""}
            onClick={() => {
              setMonth("");
              setPeriod("month");
            }}
          >
            This month
          </button>
          <button
            type="button"
            className={period === "all" ? "active" : ""}
            onClick={() => {
              setMonth("");
              setPeriod("all");
            }}
          >
            All time
          </button>
        </div>
        <input
          type="month"
          className="dashboard-month"
          aria-label="Select a month"
          value={monthValue}
          onChange={(event) => {
            const value = event.target.value;
            setMonth(value);
            setPeriod("month");
          }}
        />
        <div className="spacer" />
        <button
          type="button"
          className="dashboard-search"
          onClick={openPalette}
          aria-label="Search transactions and accounts"
        >
          <Icon name="search" size={14} />
          <span style={{ flex: 1, textAlign: "left" }}>Search transactions, accounts…</span>
          <span className="kbd">⌘K</span>
        </button>
        <button className="btn secondary" onClick={query.refresh} disabled={query.refreshing}>
          <Icon name="refresh" size={14} /> Refresh
        </button>
        <button className="btn primary" onClick={props.onNewTransaction}>
          <Icon name="plus" size={14} /> Add transaction
        </button>
      </div>

      {!data ? (
        <div className="card">
          <SkeletonRows rows={6} />
        </div>
      ) : (
        <>
          <div className="dashboard-period">
            <Icon name="calendar" size={14} />
            <span>Showing</span>
            <strong>{periodLabel}</strong>
            {data.from && data.to && data.from !== data.to && (
              <span className="text-faint text-small">
                {formatDate(data.from, bengaliNumerals)} – {formatDate(data.to, bengaliNumerals)}
              </span>
            )}
          </div>

          {dueBills.length > 0 && (
            <button
              type="button"
              className="card bill-reminder"
              onClick={() => props.onNavigate("bills")}
            >
              <span className="bill-reminder-icon">
                <Icon name="receipt" size={16} />
              </span>
              <span className="bill-reminder-main">
                <span className="bill-reminder-title">
                  {t("bills.reminderTitle").replace("{count}", String(dueBills.length))}
                </span>
                <span className="bill-reminder-hint">{t("bills.reminderHint")}</span>
              </span>
              {overdueBills > 0 && (
                <span className="badge expense">
                  {t("bills.count.overdue").replace("{count}", String(overdueBills))}
                </span>
              )}
              {dueSoonBills > 0 && (
                <span className="badge warning">
                  {t("bills.count.dueSoon").replace("{count}", String(dueSoonBills))}
                </span>
              )}
              <Icon name="chevronRight" size={14} />
            </button>
          )}

          <div className="stat-grid">
            <button
              type="button"
              className="card stat-card"
              onClick={() => props.onOpenTransactions({ ...range, kind: "income" })}
              title="Show these transactions"
            >
              <div className="card-title">
                {t("dashboard.monthIncome")} · {periodLabel}
              </div>
              <div className="stat-value income">
                <Money amount={data.income} bengali={bengaliNumerals} />
              </div>
              <div className="stat-hint">Tap to see the income entries</div>
            </button>

            <button
              type="button"
              className="card stat-card"
              onClick={() => props.onOpenTransactions({ ...range, kind: "expense" })}
              title="Show these transactions"
            >
              <div className="card-title">
                {t("dashboard.monthExpense")} · {periodLabel}
              </div>
              <div className="stat-value expense">
                <Money amount={data.expense} bengali={bengaliNumerals} />
              </div>
              <div className="stat-hint">Tap to see the expense entries</div>
            </button>

            <button
              type="button"
              className="card stat-card"
              onClick={() => props.onOpenTransactions(range)}
              title="Show these transactions"
            >
              <div className="card-title">Savings · {periodLabel}</div>
              <div className="stat-value">
                <Money amount={data.savings} bengali={bengaliNumerals} />
              </div>
              <div className="stat-hint">Income minus expense, in BDT</div>
            </button>

            <button
              type="button"
              className="card stat-card"
              onClick={() => props.onNavigate("accounts")}
              title="Open accounts"
            >
              <div className="card-title">Total balance now</div>
              <div className="stat-value">
                <Money amount={data.totalBalance} bengali={bengaliNumerals} />
              </div>
              <div className="stat-hint">
                {data.accountCount} {data.accountCount === 1 ? "account" : "accounts"}
              </div>
            </button>
          </div>

          <div className="card flush section-gap">
            <div className="card-head" style={{ padding: "12px 14px 0", marginBottom: 8 }}>
              <div>
                <div className="panel-title" style={{ margin: 0 }}>
                  Account overview
                </div>
                <div className="text-faint text-small">
                  Balances now · in and out for {periodLabel}
                </div>
              </div>
              <button className="btn ghost small" onClick={() => props.onNavigate("accounts")}>
                Manage <Icon name="chevronRight" size={12} />
              </button>
            </div>
            <div className="table-wrap">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Account</th>
                    <th className="num">Balance now</th>
                    <th className="num">In · {periodLabel}</th>
                    <th className="num">Out · {periodLabel}</th>
                  </tr>
                </thead>
                <tbody>
                  {dashboardAccounts.length === 0 ? (
                    <tr>
                      <td colSpan={4} className="table-empty">
                        No accounts yet.
                      </td>
                    </tr>
                  ) : (
                    dashboardAccounts.map((account) => (
                      <tr
                        key={account.id}
                        className="clickable-row"
                        onClick={() =>
                          props.onOpenTransactions({ ...range, accountId: account.id })
                        }
                      >
                        <td>
                          <div className="row-title">{account.name}</div>
                          <div className="row-meta">{t(`accounts.type.${account.type}`)}</div>
                        </td>
                        <td className={`num ${account.balance < 0 ? "amount-negative" : ""}`}>
                          <Money amount={account.balance} bengali={bengaliNumerals} />
                        </td>
                        <td className="num amount-positive">
                          <Money amount={account.income} bengali={bengaliNumerals} />
                        </td>
                        <td className="num amount-negative">
                          <Money amount={account.expense} bengali={bengaliNumerals} />
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>

          <div className="loan-stat-pair section-gap">
            <button
              type="button"
              className="card loan-stat-card"
              onClick={() => props.onNavigate("loans")}
            >
              <span className="loan-stat-top">
                <span className="card-title">{t("dashboard.owedToMe")}</span>
                <span className="loan-stat-icon income">
                  <Icon name="arrowUp" size={13} />
                </span>
              </span>
              <span className="stat-value income">
                <Money amount={data.receivable} bengali={bengaliNumerals} />
              </span>
              <span className="stat-hint">
                {data.overdueCount > 0
                  ? `${data.overdueCount} overdue`
                  : "Nothing overdue"}
              </span>
            </button>
            <button
              type="button"
              className="card loan-stat-card"
              onClick={() => props.onNavigate("loans")}
            >
              <span className="loan-stat-top">
                <span className="card-title">{t("dashboard.iOwe")}</span>
                <span className="loan-stat-icon expense">
                  <Icon name="arrowDown" size={13} />
                </span>
              </span>
              <span className="stat-value expense">
                <Money amount={data.payable} bengali={bengaliNumerals} />
              </span>
              <span className="stat-hint">Outstanding now</span>
            </button>
          </div>

          <div className="two-col-even section-gap">
            <div className="card">
              <div className="card-head">
                <div>
                  <div className="panel-title" style={{ margin: 0 }}>
                    Expense by category
                  </div>
                  <div className="text-faint text-small">{periodLabel}</div>
                </div>
                <button
                  className="btn ghost small"
                  onClick={() =>
                    props.onOpenTransactions({ ...range, kind: "expense" })
                  }
                >
                  View all
                </button>
              </div>
              {expenseCategories.length === 0 ? (
                <p className="text-muted text-small">No expenses in this period.</p>
              ) : (
                <div className="budget-list">
                  {expenseCategories.map((item) => (
                    <button
                      key={item.id || "uncategorised"}
                      type="button"
                      className="budget-row category-row"
                      onClick={() =>
                        props.onOpenTransactions({
                          ...range,
                          categoryId: item.id || undefined,
                          kind: "expense",
                        })
                      }
                    >
                      <div className="budget-row-head">
                        <span className="row-title">{item.name}</span>
                        <span className="money">
                          <Money amount={item.amount} bengali={bengaliNumerals} />
                        </span>
                      </div>
                      <Progress value={(item.amount / maxCategory) * 100} />
                    </button>
                  ))}
                </div>
              )}
            </div>

            <div className="card">
              <div className="card-head">
                <div className="panel-title" style={{ margin: 0 }}>
                  Budgets
                </div>
                <button className="btn ghost small" onClick={() => props.onNavigate("budgets")}>
                  Manage
                </button>
              </div>
              {budgetsToShow.length === 0 ? (
                <p className="text-muted text-small">
                  No budgets yet. Create one to track a monthly limit.
                </p>
              ) : (
                <div className="budget-list">
                  {budgetsToShow.map((budget) => (
                    <div key={budget.id} className="budget-row">
                      <div className="budget-row-head">
                        <span className="row-title">{budget.name}</span>
                        <span className="text-faint text-small">
                          {Math.round(budget.percent)}%
                        </span>
                      </div>
                      <Progress value={budget.percent} />
                      <div className="row-meta">
                        <Money amount={budget.spent} bengali={bengaliNumerals} /> of{" "}
                        <Money amount={budget.limit} bengali={bengaliNumerals} />
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>

          <div className="card section-gap">
            <div className="card-head">
              <div>
                <div className="panel-title">Cash flow</div>
                <div className="text-faint text-small">Income and expense, last 6 months</div>
              </div>
              <div className="chart-legend">
                <span>
                  <span className="legend-dot income" /> Income
                </span>
                <span>
                  <span className="legend-dot expense" /> Expense
                </span>
              </div>
            </div>
            {cashflow.length === 0 ? (
              <p className="text-muted text-small">No cash flow data yet.</p>
            ) : (
              <div className="bar-chart" role="img" aria-label="Six month income and expense chart">
                {cashflow.map((point) => (
                  <div className="bar-group" key={point.month}>
                    <div className="bars">
                      <div
                        className="bar income"
                        style={{ height: `${Math.max(1, (point.income / maxFlow) * 100)}%` }}
                        title={`${point.label} income ${(point.income / 100).toFixed(0)}`}
                      />
                      <div
                        className="bar expense"
                        style={{ height: `${Math.max(1, (point.expense / maxFlow) * 100)}%` }}
                        title={`${point.label} expense ${(point.expense / 100).toFixed(0)}`}
                      />
                    </div>
                    <div className="bar-label">{point.label}</div>
                  </div>
                ))}
              </div>
            )}
          </div>

          <div className="card flush section-gap">
            <div className="card-head" style={{ padding: "12px 14px 0", marginBottom: 8 }}>
              <div>
                <div className="panel-title" style={{ margin: 0 }}>
                  {t("dashboard.recent")}
                </div>
                <div className="text-faint text-small">{periodLabel}</div>
              </div>
              <button
                className="btn ghost small"
                onClick={() => props.onOpenTransactions(range)}
              >
                View all <Icon name="chevronRight" size={12} />
              </button>
            </div>
            <div className="table-wrap">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Date</th>
                    <th>Description</th>
                    <th>Account</th>
                    <th className="num">Amount</th>
                    <th className="actions-col" aria-label="Actions" />
                  </tr>
                </thead>
                <tbody>
                  {recent.length === 0 ? (
                    <tr>
                      <td colSpan={5} className="table-empty">
                        No transactions in this period.
                      </td>
                    </tr>
                  ) : (
                    recent.map((tx) => {
                      const sign = txSign(tx);
                      const category = tx.categoryId ? categoriesById[tx.categoryId] : undefined;
                      return (
                        <tr key={tx.id}>
                          <td className="muted" style={{ whiteSpace: "nowrap" }}>
                            {formatDate(tx.date, bengaliNumerals)}
                          </td>
                          <td>
                            {category?.name ?? t(`transactions.${tx.kind}`)}
                            {tx.note ? ` — ${tx.note}` : ""}
                          </td>
                          <td className="muted">{accountsById[tx.accountId] ?? ""}</td>
                          <td
                            className={`num ${
                              sign > 0 ? "amount-positive" : sign < 0 ? "amount-negative" : ""
                            }`}
                          >
                            {sign === 0 ? (
                              <Money amount={tx.amount} bengali={bengaliNumerals} />
                            ) : (
                              <Money
                                amount={sign * tx.amount}
                                bengali={bengaliNumerals}
                                showSign
                              />
                            )}
                          </td>
                          <td className="actions-col">
                            <div className="row-actions">
                              {!tx.loanId && (
                                <button
                                  className="icon-button small"
                                  title={t("common.edit")}
                                  aria-label={t("common.edit")}
                                  onClick={() => props.onEditTransaction(tx)}
                                >
                                  <Icon name="edit" size={14} />
                                </button>
                              )}
                              <button
                                className="icon-button small danger"
                                title={t("common.delete")}
                                aria-label={t("common.delete")}
                                onClick={() => setPendingDelete(tx)}
                              >
                                <Icon name="trash" size={14} />
                              </button>
                            </div>
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </>
      )}

      {pendingDelete && (
        <ConfirmDialog
          title={t("transactions.deleteTitle")}
          message={t("transactions.deleteBody")}
          warning={pendingDelete.loanId ? t("transactions.loanDeleteWarning") : undefined}
          confirmLabel={t("common.delete")}
          danger
          onConfirm={() => remove(pendingDelete)}
          onClose={() => setPendingDelete(null)}
        />
      )}

      {paletteOpen && (
        <CommandPalette
          i18n={props.i18n}
          onClose={() => setPaletteOpen(false)}
          onNavigate={(route) => props.onNavigate(route)}
          onOpenAccount={props.onOpenAccount}
        />
      )}
    </>
  );
}
