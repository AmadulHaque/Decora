import { useEffect, useMemo, useState } from "react";
import type { FormEvent } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import { formatDate, parseAmount, todayISO } from "../lib/money";
import { toast } from "../lib/toast";
import type {
  AccountView,
  LoanDetail,
  LoanView,
  Person,
} from "../lib/types";
import {
  EmptyState,
  Icon,
  Modal,
  Money,
  Progress,
  SkeletonRows,
  Spinner,
  useAnimatedClose,
} from "../components/ui";
import Combobox from "../components/Combobox";
import ConfirmDialog from "../components/ConfirmDialog";
import { useCachedQuery } from "../lib/cache";

const EMPTY_LOANS: LoanView[] = [];
const EMPTY_PEOPLE: Person[] = [];
const EMPTY_ACCOUNTS: AccountView[] = [];

type Side = "receivable" | "payable";

function statusTone(status: string): string {
  if (status === "repaid") return "income";
  if (status === "overdue") return "expense";
  if (status === "written_off") return "";
  if (status === "partial") return "accent";
  return "";
}

export default function Loans(props: {
  i18n: I18n;
  refreshKey: number;
  onChanged: () => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const query = useCachedQuery(
    "finance:loans",
    async () => {
      const [loanList, personList, accountList] = await Promise.all([
        api.getLoans(),
        api.getPeople(""),
        api.getAccountViews(false),
      ]);
      return { loans: loanList, people: personList, accounts: accountList };
    },
    props.refreshKey,
  );
  const loans = query.data?.loans ?? EMPTY_LOANS;
  const people = query.data?.people ?? EMPTY_PEOPLE;
  const accounts = query.data?.accounts ?? EMPTY_ACCOUNTS;
  const [side, setSide] = useState<Side>("receivable");
  const error = query.error;
  const loading = query.loading;
  const [formOpen, setFormOpen] = useState(false);
  const [editLoan, setEditLoan] = useState<LoanView | null>(null);
  const [repayLoan, setRepayLoan] = useState<LoanView | null>(null);
  const [writeOffLoan, setWriteOffLoan] = useState<LoanView | null>(null);
  const [deleteLoan, setDeleteLoan] = useState<LoanView | null>(null);

  const totals = useMemo(() => {
    let receivable = 0;
    let payable = 0;
    for (const loan of loans) {
      if (loan.status === "written_off") continue;
      if (loan.direction === "receivable") receivable += loan.remaining;
      else payable += loan.remaining;
    }
    return { receivable, payable };
  }, [loans]);

  const visible = loans.filter((loan) => loan.direction === side);
  const receivableCount = loans.filter((l) => l.direction === "receivable").length;
  const payableCount = loans.filter((l) => l.direction === "payable").length;

  async function writeOff(loan: LoanView) {
    await api.writeOffLoan(loan.id, "");
    toast(t("loans.writtenOffToast"));
    props.onChanged();
  }

  async function remove(loan: LoanView) {
    await api.deleteLoan(loan.id);
    toast(t("loans.deletedToast"));
    props.onChanged();
  }

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("loans.title")}</h1>
          <p className="page-subtitle">{t("loans.subtitle")}</p>
        </div>
        <div className="page-actions">
          <button className="btn primary" onClick={() => setFormOpen(true)}>
            <Icon name="plus" size={16} /> {t("loans.new")}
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
          {t("loans.owedToMe")}:{" "}
          <strong className="amount-positive">
            <Money amount={totals.receivable} bengali={bengaliNumerals} />
          </strong>
        </span>
        <span>
          {t("loans.iOwe")}:{" "}
          <strong className="amount-negative">
            <Money amount={totals.payable} bengali={bengaliNumerals} />
          </strong>
        </span>
      </div>

      <div className="segmented large" style={{ marginBottom: 12 }}>
        <button className={side === "receivable" ? "active" : ""} onClick={() => setSide("receivable")}>
          {t("loans.owedToMe")} ({receivableCount})
        </button>
        <button className={side === "payable" ? "active" : ""} onClick={() => setSide("payable")}>
          {t("loans.iOwe")} ({payableCount})
        </button>
      </div>

      {loading && loans.length === 0 ? (
        <div className="card">
          <SkeletonRows rows={4} />
        </div>
      ) : visible.length === 0 ? (
        <EmptyState
          title={
            side === "receivable" ? t("loans.emptyReceivable") : t("loans.emptyPayable")
          }
          hint={t("loans.emptyHint")}
          mark={<Icon name="users" size={20} />}
          action={
            <button className="btn primary" onClick={() => setFormOpen(true)}>
              {t("loans.new")}
            </button>
          }
        />
      ) : (
        <div className="loan-list">
          {visible.map((loan) => {
            const isReceivable = loan.direction === "receivable";
            const person = loan.personName || "—";
            return (
            <div className={`card loan-card ${loan.status}`} key={loan.id}>
              <div className="loan-card-head">
                <div className="loan-person">
                  <span className="row-avatar">
                    <Icon name="users" size={14} />
                  </span>
                  <div>
                    <div className="loan-name">
                      {isReceivable
                        ? t("loans.personWillPay").replace("{name}", person)
                        : t("loans.iWillPay").replace("{name}", person)}
                    </div>
                    <div className="row-meta">
                      {(isReceivable ? t("loans.gaveOn") : t("loans.tookOn")).replace(
                        "{date}",
                        formatDate(loan.date, bengaliNumerals),
                      )}
                      {loan.dueDate
                        ? ` · ${t("loans.dueDate")} ${formatDate(loan.dueDate, bengaliNumerals)}`
                        : ""}
                    </div>
                  </div>
                </div>
                <span className={`badge ${statusTone(loan.status)}`}>
                  {t(`loans.status.${loan.status}`)}
                </span>
              </div>

              {loan.note && <div className="loan-note">{loan.note}</div>}

              <div className="loan-figures">
                <div>
                  <span className="loan-figure-label">{t("loans.principal")}</span>
                  <span className="loan-figure">
                    <Money amount={loan.principal} bengali={bengaliNumerals} />
                  </span>
                </div>
                <div>
                  <span className="loan-figure-label">
                    {isReceivable ? t("loans.gotBack") : t("loans.paidBack")}
                  </span>
                  <span className="loan-figure">
                    <Money amount={loan.paid} bengali={bengaliNumerals} />
                  </span>
                </div>
                <div>
                  <span className="loan-figure-label">
                    {isReceivable ? t("loans.remainingGet") : t("loans.remainingPay")}
                  </span>
                  <span className="loan-figure strong">
                    <Money amount={loan.remaining} bengali={bengaliNumerals} />
                  </span>
                </div>
              </div>

              <Progress
                value={loan.principal > 0 ? (loan.paid / loan.principal) * 100 : 0}
                tone={loan.status === "overdue" ? "expense" : "accent"}
              />

              <div className="loan-actions">
                <button
                  className="btn secondary small"
                  disabled={loan.status === "repaid" || loan.status === "written_off"}
                  onClick={() => setRepayLoan(loan)}
                >
                  <Icon name="plus" size={13} />{" "}
                  {isReceivable ? t("loans.recordBack") : t("loans.recordPaid")}
                </button>
                <button
                  className="btn ghost small"
                  disabled={loan.status === "repaid" || loan.status === "written_off"}
                  onClick={() => setWriteOffLoan(loan)}
                >
                  {t("loans.writeOff")}
                </button>
                <button className="btn ghost small" onClick={() => setEditLoan(loan)}>
                  <Icon name="edit" size={13} /> {t("common.edit")}
                </button>
                <div className="spacer" />
                <button
                  className="btn ghost small danger-text"
                  title={t("loans.delete")}
                  onClick={() => setDeleteLoan(loan)}
                >
                  <Icon name="trash" size={13} /> {t("loans.delete")}
                </button>
              </div>
            </div>
            );
          })}
        </div>
      )}

      {formOpen && (
        <LoanForm
          i18n={props.i18n}
          people={people}
          accounts={accounts}
          onClose={() => setFormOpen(false)}
          onSaved={() => {
            setFormOpen(false);
            props.onChanged();
          }}
        />
      )}

      {editLoan && (
        <LoanForm
          i18n={props.i18n}
          people={people}
          accounts={accounts}
          initial={editLoan}
          onClose={() => setEditLoan(null)}
          onSaved={() => {
            setEditLoan(null);
            props.onChanged();
          }}
        />
      )}

      {repayLoan && (
        <RepayForm
          i18n={props.i18n}
          loan={repayLoan}
          accounts={accounts}
          onClose={() => setRepayLoan(null)}
          onSaved={() => {
            setRepayLoan(null);
            props.onChanged();
          }}
        />
      )}

      {writeOffLoan && (
        <ConfirmDialog
          title={t("loans.writeOffTitle")}
          message={t("loans.writeOffBody")}
          confirmLabel={t("loans.writeOff")}
          danger
          onConfirm={() => writeOff(writeOffLoan)}
          onClose={() => setWriteOffLoan(null)}
        />
      )}

      {deleteLoan && (
        <ConfirmDialog
          title={t("loans.deleteTitle")}
          message={t("loans.deleteBody")}
          warning={t("loans.deleteWarning")}
          confirmLabel={t("loans.delete")}
          danger
          onConfirm={() => remove(deleteLoan)}
          onClose={() => setDeleteLoan(null)}
        />
      )}
    </>
  );
}

function LoanForm(props: {
  i18n: I18n;
  people: Person[];
  accounts: AccountView[];
  initial?: LoanView;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = props.i18n;
  const editing = props.initial;
  const { closing, close } = useAnimatedClose(props.onClose);
  const initialPrincipal = editing
    ? String(editing.principal / 100).replace(/\.0+$/, "")
    : "";
  const [direction, setDirection] = useState<Side>(editing?.direction ?? "receivable");
  const [personId, setPersonId] = useState(editing?.personId ?? "");
  const [principal, setPrincipal] = useState(initialPrincipal);
  const [date, setDate] = useState(editing?.date ?? todayISO());
  const [accountId, setAccountId] = useState(editing?.accountId ?? props.accounts[0]?.id ?? "");
  const [dueDate, setDueDate] = useState(editing?.dueDate ?? "");
  const [note, setNote] = useState(editing?.note ?? "");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [discardOpen, setDiscardOpen] = useState(false);
  const [people, setPeople] = useState(props.people);

  const hasRepayments = (editing?.paid ?? 0) > 0;
  const settled = editing?.status === "repaid";
  const dirty =
    Boolean(editing) &&
    (direction !== editing!.direction ||
      personId !== editing!.personId ||
      principal !== initialPrincipal ||
      date !== editing!.date ||
      accountId !== editing!.accountId ||
      dueDate !== (editing!.dueDate ?? "") ||
      note !== (editing!.note ?? ""));

  function requestClose() {
    if (dirty) setDiscardOpen(true);
    else close();
  }

  const personOptions = useMemo(
    () => people.map((p) => ({ id: p.id, label: p.name, hint: p.phone })),
    [people],
  );

  async function createPerson(name: string) {
    try {
      const person = await api.createPerson(name);
      setPeople((prev) => (prev.some((p) => p.id === person.id) ? prev : [...prev, person]));
      setPersonId(person.id);
      return { id: person.id, label: person.name };
    } catch (e) {
      setError(errorMessage(e));
      return null;
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    const poisha = parseAmount(principal);
    if (!personId) {
      setError(t("loans.personRequired"));
      return;
    }
    if (!Number.isFinite(poisha) || poisha <= 0) {
      setError(t("common.amount"));
      return;
    }
    if (!accountId) {
      setError(t("common.account"));
      return;
    }
    if (editing && poisha < editing.paid) {
      setError(
        `The amount cannot be less than ৳${(editing.paid / 100).toLocaleString()} already repaid.`,
      );
      return;
    }
    setSaving(true);
    try {
      const input = {
        personId,
        direction,
        principal: poisha,
        date,
        accountId,
        dueDate: dueDate || undefined,
        note: note.trim() || undefined,
      };
      if (editing) {
        await api.updateLoan(editing.id, input);
      } else {
        await api.createLoan(input);
      }
      toast(editing ? "Record updated" : t("loans.created"));
      close(props.onSaved);
    } catch (err) {
      setError(errorMessage(err));
      setSaving(false);
    }
  }

  return (
    <Modal
      title={editing ? "Edit record" : t("loans.new")}
      onClose={requestClose}
      closing={closing}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={requestClose}>
            {t("common.cancel")}
          </button>
          <button className="btn primary" type="submit" form="loan-form" disabled={saving}>
            {saving && <Spinner size={13} />}
            {saving ? t("common.saving") : t("loans.save")}
          </button>
        </>
      }
    >
      <form id="loan-form" className="form-grid" onSubmit={submit}>
        <div className="segmented large">
          <button
            type="button"
            className={direction === "receivable" ? "active" : ""}
            disabled={hasRepayments}
            onClick={() => setDirection("receivable")}
          >
            <Icon name="arrowUp" size={13} /> {t("loans.lent")}
          </button>
          <button
            type="button"
            className={direction === "payable" ? "active" : ""}
            disabled={hasRepayments}
            onClick={() => setDirection("payable")}
          >
            <Icon name="arrowDown" size={13} /> {t("loans.borrowed")}
          </button>
        </div>
        {hasRepayments && (
          <div className="form-note">
            The type is locked because a repayment has already been recorded.
          </div>
        )}
        {settled && (
          <div className="form-note">
            This record is settled. Increasing the amount reopens it as outstanding.
          </div>
        )}

        <div className="entry-field">
          <span>{t("loans.person")}</span>
          <Combobox
            value={personId}
            options={personOptions}
            placeholder={t("loans.personPlaceholder")}
            ariaLabel={t("loans.person")}
            onChange={setPersonId}
            onCreate={createPerson}
            createLabel={(name) => t("loans.createPerson").replace("{name}", name)}
          />
        </div>

        <div className="form-row">
          <label className="field">
            <span>{t("loans.principal")}</span>
            <input
              inputMode="decimal"
              placeholder="0"
              value={principal}
              onChange={(e) => setPrincipal(e.target.value)}
            />
          </label>
          <label className="field">
            <span>{t("common.date")}</span>
            <input type="date" value={date} onChange={(e) => setDate(e.target.value)} />
          </label>
        </div>

        <div className="form-row">
          <label className="field">
            <span>{t("common.account")}</span>
            <select value={accountId} onChange={(e) => setAccountId(e.target.value)}>
              {props.accounts.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>{t("loans.dueDate")}</span>
            <input type="date" value={dueDate} onChange={(e) => setDueDate(e.target.value)} />
          </label>
        </div>

        <label className="field">
          <span>{t("loans.note")}</span>
          <input value={note} onChange={(e) => setNote(e.target.value)} />
        </label>

        {error && <div className="form-error">{error}</div>}
      </form>

      {discardOpen && (
        <ConfirmDialog
          title="Discard changes?"
          message="Your edits to this record have not been saved."
          confirmLabel="Discard"
          danger
          onConfirm={() => close()}
          onClose={() => setDiscardOpen(false)}
        />
      )}
    </Modal>
  );
}

function RepayForm(props: {
  i18n: I18n;
  loan: LoanView;
  accounts: AccountView[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const isReceivable = props.loan.direction === "receivable";
  const { closing, close } = useAnimatedClose(props.onClose);
  const [detail, setDetail] = useState<LoanDetail | null>(null);
  const [amount, setAmount] = useState(String(props.loan.remaining / 100).replace(/\.0+$/, ""));
  const [date, setDate] = useState(todayISO());
  const [accountId, setAccountId] = useState(props.loan.accountId || props.accounts[0]?.id || "");
  const [note, setNote] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    api
      .getLoan(props.loan.id)
      .then(setDetail)
      .catch((e) => setError(errorMessage(e)));
  }, [props.loan.id]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    const poisha = parseAmount(amount);
    if (!Number.isFinite(poisha) || poisha <= 0) {
      setError(t("common.amount"));
      return;
    }
    if (poisha > props.loan.remaining) {
      setError(t("loans.overpayment"));
      return;
    }
    setSaving(true);
    try {
      await api.addLoanPayment({
        loanId: props.loan.id,
        amount: poisha,
        date,
        accountId,
        note: note.trim() || undefined,
      });
      toast(isReceivable ? t("loans.receivedToast") : t("loans.repaidToast"));
      close(props.onSaved);
    } catch (err) {
      setError(errorMessage(err));
      setSaving(false);
    }
  }

  return (
    <Modal
      title={isReceivable ? t("loans.repayTitleGet") : t("loans.repayTitlePay")}
      onClose={close}
      closing={closing}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={() => close()}>
            {t("common.cancel")}
          </button>
          <button className="btn primary" type="submit" form="repay-form" disabled={saving}>
            {saving && <Spinner size={13} />}
            {saving ? t("common.saving") : t("loans.saveRepayment")}
          </button>
        </>
      }
    >
      <form id="repay-form" className="form-grid" onSubmit={submit}>
        <div className="loan-summary">
          <div>
            <span className="loan-figure-label">{t("loans.principal")}</span>
            <span className="loan-figure">
              <Money amount={props.loan.principal} bengali={bengaliNumerals} />
            </span>
          </div>
          <div>
            <span className="loan-figure-label">
              {isReceivable ? t("loans.gotBack") : t("loans.paidBack")}
            </span>
            <span className="loan-figure">
              <Money amount={props.loan.paid} bengali={bengaliNumerals} />
            </span>
          </div>
          <div>
            <span className="loan-figure-label">
              {isReceivable ? t("loans.remainingGet") : t("loans.remainingPay")}
            </span>
            <span className="loan-figure strong">
              <Money amount={props.loan.remaining} bengali={bengaliNumerals} />
            </span>
          </div>
        </div>

        <div className="form-row">
          <label className="field">
            <span>
              {isReceivable ? t("loans.repayAmountGet") : t("loans.repayAmountPay")}
            </span>
            <input
              autoFocus
              inputMode="decimal"
              value={amount}
              onChange={(e) => setAmount(e.target.value)}
            />
          </label>
          <label className="field">
            <span>{t("common.date")}</span>
            <input type="date" value={date} onChange={(e) => setDate(e.target.value)} />
          </label>
        </div>

        <div className="form-row">
          <label className="field">
            <span>{t("common.account")}</span>
            <select value={accountId} onChange={(e) => setAccountId(e.target.value)}>
              {props.accounts.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>{t("loans.repayNote")}</span>
            <input value={note} onChange={(e) => setNote(e.target.value)} />
          </label>
        </div>

        <div>
          <div className="entry-field">
            <span>{t("loans.history")}</span>
          </div>
          {!detail ? (
            <SkeletonRows rows={2} />
          ) : detail.payments.length === 0 ? (
            <p className="text-faint text-small">{t("loans.noHistory")}</p>
          ) : (
            <div className="repay-history">
              {detail.payments.map((payment) => (
                <div className="repay-row" key={payment.id}>
                  <span>{formatDate(payment.date, bengaliNumerals)}</span>
                  <span className="text-faint text-small">{payment.note ?? ""}</span>
                  <Money amount={payment.amount} bengali={bengaliNumerals} />
                </div>
              ))}
            </div>
          )}
        </div>

        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}
