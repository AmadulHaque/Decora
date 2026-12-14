import { useMemo, useState } from "react";
import { api } from "../lib/api";
import { formatDate, monthRange } from "../lib/money";
import type {
  AccountSummary,
  CashFlowPoint,
  Category,
  LoanView,
  Summary,
} from "../lib/types";
import type { I18n } from "../i18n";
import { Card, Icon, Money, SkeletonRows } from "../components/ui";
import { useCachedQuery } from "../lib/cache";

const EMPTY_CASHFLOW: CashFlowPoint[] = [];
const EMPTY_ACCOUNTS: AccountSummary[] = [];
const EMPTY_LOANS: LoanView[] = [];
const EMPTY_CATEGORIES: Category[] = [];

function fill(template: string, value: string | number): string {
  return template
    .replace("{count}", String(value))
    .replace("{month}", String(value));
}

export default function Reports(props: { i18n: I18n; refreshKey: number }) {
  const { t, bengaliNumerals } = props.i18n;
  const now = new Date();
  const [year, setYear] = useState(now.getFullYear());
  const [month, setMonth] = useState(now.getMonth() + 1);
  const query = useCachedQuery(
    `finance:reports:${year}-${month}`,
    async () => {
      const [s, flow, accountRows, loanRows, cats] = await Promise.all([
        api.getMonthlySummary(year, month),
        api.getCashFlow(6),
        api.getAccountSummary(year, month),
        api.getLoans(),
        api.getCategories(""),
      ]);
      return {
        summary: s,
        cashflow: flow,
        accounts: accountRows,
        loans: loanRows,
        categories: cats,
      };
    },
    props.refreshKey,
  );
  const summary: Summary | null = query.data?.summary ?? null;
  const cashflow = query.data?.cashflow ?? EMPTY_CASHFLOW;
  const accounts = query.data?.accounts ?? EMPTY_ACCOUNTS;
  const loans = query.data?.loans ?? EMPTY_LOANS;
  const categories = query.data?.categories ?? EMPTY_CATEGORIES;
  const error = query.error;

  const byID = useMemo(() => {
    const map: Record<string, Category> = {};
    for (const c of categories) map[c.id] = c;
    return map;
  }, [categories]);

  function shift(delta: number) {
    const d = new Date(year, month - 1 + delta, 1);
    setYear(d.getFullYear());
    setMonth(d.getMonth() + 1);
  }

  const { from } = monthRange(year, month);
  const label = formatDate(from, bengaliNumerals).split(" ").slice(1).join(" ");

  if (error) {
    return (
      <div className="form-error">
        {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
      </div>
    );
  }

  const expenseRows = summary
    ? Object.entries(summary.expenseByCategory).sort((a, b) => b[1] - a[1])
    : [];
  const maxExpense = expenseRows[0]?.[1] ?? 0;
  const maxFlow = Math.max(1, ...cashflow.flatMap((point) => [point.income, point.expense]));

  const activeLoans = loans.filter(
    (loan) => loan.status !== "written_off" && loan.remaining > 0,
  );
  const receivableLoans = activeLoans.filter(
    (loan) => loan.direction === "receivable" && loan.remaining > 0,
  );
  const payableLoans = activeLoans.filter(
    (loan) => loan.direction === "payable" && loan.remaining > 0,
  );
  const receivableTotal = receivableLoans.reduce((sum, loan) => sum + loan.remaining, 0);
  const payableTotal = payableLoans.reduce((sum, loan) => sum + loan.remaining, 0);

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("nav.reports")}</h1>
          <p className="page-subtitle">{fill(t("reports.subtitle"), label)}</p>
        </div>
        <div className="month-nav">
          <button className="icon-button" onClick={() => shift(-1)} aria-label="Previous month">
            ‹
          </button>
          <span className="month-label">{label}</span>
          <button className="icon-button" onClick={() => shift(1)} aria-label="Next month">
            ›
          </button>
        </div>
      </header>

      {!summary ? (
        <div className="card">
          <SkeletonRows rows={5} />
        </div>
      ) : (
        <>
          <div className="stat-grid" style={{ gridTemplateColumns: "repeat(3, minmax(0, 1fr))" }}>
            <Card>
              <div className="card-title">{t("dashboard.monthIncome")}</div>
              <div className="stat-value income">
                <Money amount={summary.income} bengali={bengaliNumerals} />
              </div>
            </Card>
            <Card>
              <div className="card-title">{t("dashboard.monthExpense")}</div>
              <div className="stat-value expense">
                <Money amount={summary.expense} bengali={bengaliNumerals} />
              </div>
            </Card>
            <Card>
              <div className="card-title">{t("dashboard.savings")}</div>
              <div className="stat-value">
                <Money amount={summary.savings} bengali={bengaliNumerals} />
              </div>
              <div className="stat-hint">{summary.savingsRate.toFixed(1)}%</div>
            </Card>
          </div>

          <div className="card section-gap">
            <div className="card-head">
              <div>
                <div className="panel-title">{t("reports.trend")}</div>
                <div className="text-faint text-small">{t("reports.trendHint")}</div>
              </div>
              <div className="chart-legend">
                <span>
                  <span className="legend-dot income" /> {t("dashboard.monthIncome")}
                </span>
                <span>
                  <span className="legend-dot expense" /> {t("dashboard.monthExpense")}
                </span>
              </div>
            </div>
            <div className="bar-chart" role="img" aria-label={t("reports.trend")}>
              {cashflow.map((point) => (
                <div className="bar-group" key={point.month}>
                  <div className="bars">
                    <div
                      className="bar income"
                      style={{ height: `${Math.max(1, (point.income / maxFlow) * 100)}%` }}
                      title={`${point.label} ${t("dashboard.monthIncome")}`}
                    />
                    <div
                      className="bar expense"
                      style={{ height: `${Math.max(1, (point.expense / maxFlow) * 100)}%` }}
                      title={`${point.label} ${t("dashboard.monthExpense")}`}
                    />
                  </div>
                  <div className="bar-label">{point.label}</div>
                </div>
              ))}
            </div>
          </div>

          <div className="two-col-even section-gap">
            <Card>
              <div className="card-title">{t("reports.byAccount")}</div>
              {accounts.length === 0 ? (
                <p className="text-muted" style={{ padding: "12px 0" }}>
                  {t("reports.noAccounts")}
                </p>
              ) : (
                <div className="table-wrap">
                  <table className="data-table report-table">
                    <thead>
                      <tr>
                        <th>{t("reports.account")}</th>
                        <th className="num">{t("dashboard.monthIncome")}</th>
                        <th className="num">{t("dashboard.monthExpense")}</th>
                        <th className="num">{t("reports.net")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {accounts.map((account) => (
                        <tr key={account.accountId}>
                          <td>{account.name}</td>
                          <td className="num amount-positive">
                            <Money amount={account.income} bengali={bengaliNumerals} />
                          </td>
                          <td className="num amount-negative">
                            <Money amount={account.expense} bengali={bengaliNumerals} />
                          </td>
                          <td className={`num ${account.net >= 0 ? "amount-positive" : "amount-negative"}`}>
                            <Money amount={account.net} bengali={bengaliNumerals} showSign />
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </Card>

            <Card>
              <div className="card-title">{t("reports.loans")}</div>
              {activeLoans.length === 0 ? (
                <p className="text-muted" style={{ padding: "12px 0" }}>
                  {t("reports.noLoans")}
                </p>
              ) : (
                <div className="report-loans">
                  <div className="report-loan-row">
                    <span className="report-loan-icon income">
                      <Icon name="arrowUp" size={14} />
                    </span>
                    <span className="report-loan-main">
                      <span className="row-title">{t("reports.owedToMe")}</span>
                      <span className="row-meta">
                        {fill(
                          receivableLoans.length === 1
                            ? t("reports.person")
                            : t("reports.people"),
                          receivableLoans.length,
                        )}
                      </span>
                    </span>
                    <span className="money amount-positive">
                      <Money amount={receivableTotal} bengali={bengaliNumerals} />
                    </span>
                  </div>
                  <div className="report-loan-row">
                    <span className="report-loan-icon expense">
                      <Icon name="arrowDown" size={14} />
                    </span>
                    <span className="report-loan-main">
                      <span className="row-title">{t("reports.iOwe")}</span>
                      <span className="row-meta">
                        {fill(
                          payableLoans.length === 1
                            ? t("reports.person")
                            : t("reports.people"),
                          payableLoans.length,
                        )}
                      </span>
                    </span>
                    <span className="money amount-negative">
                      <Money amount={payableTotal} bengali={bengaliNumerals} />
                    </span>
                  </div>
                  {activeLoans.slice(0, 3).map((loan) => (
                    <div className="report-loan-row compact" key={loan.id}>
                      <span className="report-loan-main">
                        <span className="row-title">{loan.personName || "—"}</span>
                        <span className="row-meta">
                          {t(`loans.status.${loan.status}`)}
                          {loan.dueDate
                            ? ` · ${t("loans.dueDate")} ${formatDate(loan.dueDate, bengaliNumerals)}`
                            : ""}
                        </span>
                      </span>
                      <span className="money">
                        <Money amount={loan.remaining} bengali={bengaliNumerals} />
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </Card>
          </div>

          <div className="two-col">
            <Card>
              <div className="card-title">{t("dashboard.spending")}</div>
              {expenseRows.length === 0 ? (
                <p className="text-muted" style={{ padding: "12px 0" }}>
                  {t("dashboard.noSpending")}
                </p>
              ) : (
                expenseRows.map(([id, amount]) => {
                  const cat = byID[id];
                  return (
                    <div className="category-row" key={id}>
                      <div className="category-name">
                        <span className="dot" style={{ background: "var(--text-faint)" }} />
                        {cat?.name ?? "—"}
                      </div>
                      <div>
                        <Money amount={amount} bengali={bengaliNumerals} />
                      </div>
                      <div className="category-bar">
                        <span
                          style={{
                            width: `${maxExpense ? (amount / maxExpense) * 100 : 0}%`,
                            background: "var(--accent)",
                          }}
                        />
                      </div>
                    </div>
                  );
                })
              )}
            </Card>

            <Card>
              <div className="card-title">{t("dashboard.monthIncome")}</div>
              {Object.entries(summary.incomeByCategory).length === 0 ? (
                <p className="text-muted" style={{ padding: "12px 0" }}>
                  {t("common.none")}
                </p>
              ) : (
                Object.entries(summary.incomeByCategory)
                  .sort((a, b) => b[1] - a[1])
                  .map(([id, amount]) => (
                    <div className="category-row" key={id}>
                      <div className="category-name">
                        <span className="dot" style={{ background: "var(--income)" }} />
                        {byID[id]?.name ?? "—"}
                      </div>
                      <div className="amount-positive">
                        <Money amount={amount} bengali={bengaliNumerals} />
                      </div>
                    </div>
                  ))
              )}
            </Card>
          </div>
        </>
      )}
    </>
  );
}
