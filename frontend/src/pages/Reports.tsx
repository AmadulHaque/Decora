import { useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { formatDate, monthRange } from "../lib/money";
import type { Category, Summary } from "../lib/types";
import type { I18n } from "../i18n";
import { Card, Money, SkeletonRows } from "../components/ui";

export default function Reports(props: { i18n: I18n; refreshKey: number }) {
  const { t, bengaliNumerals } = props.i18n;
  const now = new Date();
  const [year, setYear] = useState(now.getFullYear());
  const [month, setMonth] = useState(now.getMonth() + 1);
  const [summary, setSummary] = useState<Summary | null>(null);
  const [categories, setCategories] = useState<Category[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    let alive = true;
    Promise.all([api.getMonthlySummary(year, month), api.getCategories("")])
      .then(([s, c]) => {
        if (!alive) return;
        setSummary(s);
        setCategories(c);
        setError("");
      })
      .catch((e) => {
        if (alive) setError(errorMessage(e));
      });
    return () => {
      alive = false;
    };
  }, [year, month, props.refreshKey]);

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

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("nav.reports")}</h1>
          <p className="page-subtitle">{t("dashboard.title")}</p>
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
              <div className="stat-hint">
                {summary.savingsRate.toFixed(1)}%
              </div>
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
