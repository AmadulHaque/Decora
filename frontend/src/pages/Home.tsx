import { useEffect, useState } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import type { Dashboard as DashboardData, FinanceRoute } from "../lib/types";
import { Icon, Money } from "../components/ui";

export default function Home(props: {
  i18n: I18n;
  brandName: string;
  brandIcon?: string;
  refreshKey: number;
  onOpenFinance: (route: FinanceRoute) => void;
  onNewTransaction: () => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const [data, setData] = useState<DashboardData | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    api
      .getDashboard()
      .then((d) => {
        setData(d);
        setError("");
      })
      .catch((e) => setError(errorMessage(e)));
  }, [props.refreshKey]);

  return (
    <div className="scroll-page">
      <div className="home">
        <div className="home-inner">
          <div className="home-hero">
            <div>
              <div className="home-title">{props.brandName || "daystack"}</div>
              <div className="home-subtitle">
                Servers, databases, finance and notes — one calm workspace.
              </div>
            </div>
            {props.brandIcon && (
              <span className="brand-preview" style={{ width: 48, height: 48 }}>
                <img src={props.brandIcon} alt="" />
              </span>
            )}
          </div>

          {error && (
            <div className="form-error" style={{ marginBottom: 16 }}>
              {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
            </div>
          )}

          <section className="home-section">
            <div className="home-section-head">
              <div className="home-section-title">
                <Icon name="wallet" size={15} />
                Finance
              </div>
              <div className="home-section-actions">
                <button
                  className="btn primary small"
                  onClick={props.onNewTransaction}
                >
                  <Icon name="plus" size={13} /> Add transaction
                </button>
              </div>
            </div>

            <div className="service-card">
              <div className="finance-mini">
                <div className="finance-mini-cell">
                  <div className="finance-mini-label">Balance</div>
                  <div className="finance-mini-value">
                    {data ? (
                      <Money amount={data.totalBalance} bengali={bengaliNumerals} />
                    ) : (
                      "—"
                    )}
                  </div>
                </div>
                <div className="finance-mini-cell">
                  <div className="finance-mini-label">Income this month</div>
                  <div className="finance-mini-value">
                    {data ? (
                      <Money amount={data.monthIncome} bengali={bengaliNumerals} />
                    ) : (
                      "—"
                    )}
                  </div>
                </div>
                <div className="finance-mini-cell">
                  <div className="finance-mini-label">Expenses this month</div>
                  <div className="finance-mini-value">
                    {data ? (
                      <Money amount={data.monthExpense} bengali={bengaliNumerals} />
                    ) : (
                      "—"
                    )}
                  </div>
                </div>
              </div>

              {(["dashboard", "transactions", "accounts"] as FinanceRoute[]).map((route) => (
                <div className="service-row" key={route}>
                  <span className="row-avatar">
                    <Icon name={route === "dashboard" ? "dashboard" : route === "transactions" ? "list" : "wallet"} size={14} />
                  </span>
                  <div className="row-main">
                    <div className="row-title">{t(`nav.${route}`)}</div>
                    <div className="row-meta">
                      {route === "dashboard"
                        ? "Summary, cash flow and recent entries"
                        : route === "transactions"
                          ? "Income and expense ledger"
                          : "Balances and account details"}
                    </div>
                  </div>
                  <div className="row-actions">
                    <button className="btn small" onClick={() => props.onOpenFinance(route)}>
                      Open
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </section>
        </div>
      </div>
    </div>
  );
}
