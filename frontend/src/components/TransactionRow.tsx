import type { ReactNode } from "react";
import type { I18n } from "../i18n";
import { formatDate } from "../lib/money";
import type { Category, Transaction } from "../lib/types";
import { Icon, Money } from "./ui";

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
  onEdit?: () => void;
  onDelete?: () => void;
  meta?: ReactNode;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const { tx } = props;
  const sign = txSign(tx);
  const label = props.category?.name ?? t(`transactions.${tx.kind}`);
  const linked = Boolean(tx.loanId);

  return (
    <div className="tx-row">
      <div className="tx-icon" aria-hidden="true">
        {props.category?.name?.charAt(0) ?? "৳"}
      </div>
      <div className="tx-main">
        <div className="tx-title">
          {label}
          {tx.note ? ` — ${tx.note}` : ""}
        </div>
        <div className="tx-meta">
          {props.meta ?? (
            <>
              {formatDate(tx.date, bengaliNumerals)} • {props.accountName}
              {tx.toAccountId ? ` → ${props.toAccountName ?? ""}` : ""}
              {linked ? " · money record" : ""}
            </>
          )}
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
      <div className="row-actions">
        {props.onEdit && (
          <button
            className="icon-button small"
            aria-label={`${t("common.edit")} ${label}`}
            title={t("common.edit")}
            onClick={props.onEdit}
          >
            <Icon name="edit" size={14} />
          </button>
        )}
        {props.onDelete && (
          <button
            className="icon-button small danger"
            aria-label={`${t("common.delete")} ${label}`}
            title={t("common.delete")}
            onClick={props.onDelete}
          >
            <Icon name="trash" size={14} />
          </button>
        )}
      </div>
    </div>
  );
}
