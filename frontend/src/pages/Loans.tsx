import { useEffect, useMemo, useState } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import { formatDate } from "../lib/money";
import type { LoanView } from "../lib/types";
import { EmptyState, Icon, Money } from "../components/ui";

type Side = "receivable" | "payable";

export default function Loans(props: { i18n: I18n }) {
  const { t, bengaliNumerals } = props.i18n;
  const [loans, setLoans] = useState<LoanView[]>([]);
  const [side, setSide] = useState<Side>("receivable");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    api
      .getLoans()
      .then((list) => {
        setLoans(list);
        setError("");
      })
      .catch((e) => setError(errorMessage(e)))
      .finally(() => setLoading(false));
  }, []);

  const totals = useMemo(() => {
    let receivable = 0;
    let payable = 0;
    for (const loan of loans) {
      if (loan.direction === "receivable") receivable += loan.remaining;
      else payable += loan.remaining;
    }
    return { receivable, payable };
  }, [loans]);

  const visible = loans.filter((l) => l.direction === side);

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("nav.loans")}</h1>
          <p className="page-subtitle">Money lent and borrowed, with repayments applied.</p>
        </div>
      </header>

      {error && (
        <div className="form-error" style={{ marginBottom: 16 }}>
          {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
        </div>
      )}

      <div className="summary-strip">
        <span>
          Owed to me:{" "}
          <strong className="amount-positive">
            <Money amount={totals.receivable} bengali={bengaliNumerals} />
          </strong>
        </span>
        <span>
          I owe:{" "}
          <strong className="amount-negative">
            <Money amount={totals.payable} bengali={bengaliNumerals} />
          </strong>
        </span>
      </div>

      <div className="segmented" style={{ marginBottom: 12 }}>
        <button
          className={side === "receivable" ? "active" : ""}
          onClick={() => setSide("receivable")}
        >
          Owed to me ({loans.filter((l) => l.direction === "receivable").length})
        </button>
        <button
          className={side === "payable" ? "active" : ""}
          onClick={() => setSide("payable")}
        >
          I owe ({loans.filter((l) => l.direction === "payable").length})
        </button>
      </div>

      {loading ? (
        <p className="loading-line">{t("common.loading")}</p>
      ) : visible.length === 0 ? (
        <EmptyState
          title={side === "receivable" ? "Nothing lent out right now" : "Nothing borrowed right now"}
          hint="Loans recorded in the ledger appear here with their remaining balance."
          mark={<Icon name="users" size={20} />}
        />
      ) : (
        <div className="card flush">
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>Person</th>
                  <th className="num">Principal</th>
                  <th className="num">Paid</th>
                  <th className="num">Remaining</th>
                  <th>Due</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {visible.map((loan) => (
                  <tr key={loan.id}>
                    <td>
                      <div style={{ fontWeight: 600 }}>{loan.personName || "—"}</div>
                      {loan.note && <div className="row-meta">{loan.note}</div>}
                    </td>
                    <td className="num">
                      <Money amount={loan.principal} bengali={bengaliNumerals} />
                    </td>
                    <td className="num muted">
                      <Money amount={loan.paid} bengali={bengaliNumerals} />
                    </td>
                    <td className="num">
                      <Money amount={loan.remaining} bengali={bengaliNumerals} />
                    </td>
                    <td className="muted">
                      {loan.dueDate ? formatDate(loan.dueDate, bengaliNumerals) : "—"}
                    </td>
                    <td>
                      <span className={`badge ${loan.status === "repaid" ? "income" : ""}`}>
                        {loan.status.replace("_", " ")}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </>
  );
}
