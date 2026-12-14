import { useMemo, useState } from "react";
import type { FormEvent } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import { formatDate, parseAmount, todayISO } from "../lib/money";
import { toast } from "../lib/toast";
import type { AccountView, Bill, BillRecurrence, Category } from "../lib/types";
import { useCachedQuery } from "../lib/cache";
import {
  EmptyState,
  Icon,
  Modal,
  Money,
  SkeletonRows,
  Spinner,
  useAnimatedClose,
} from "../components/ui";
import ConfirmDialog from "../components/ConfirmDialog";

function fill(template: string, count: number): string {
  return template.replace("{count}", String(count));
}

const EMPTY_BILLS: Bill[] = [];
const EMPTY_ACCOUNTS: AccountView[] = [];
const EMPTY_CATEGORIES: Category[] = [];

const RECURRENCES: { value: BillRecurrence; key: string }[] = [
  { value: "monthly", key: "bills.recurrence.monthly" },
  { value: "weekly", key: "bills.recurrence.weekly" },
  { value: "once", key: "bills.recurrence.once" },
];

function statusTone(status: Bill["status"]): string {
  switch (status) {
    case "overdue":
      return "expense";
    case "due_soon":
      return "warning";
    case "paid":
      return "income";
    default:
      return "accent";
  }
}

export default function Bills(props: {
  i18n: I18n;
  refreshKey: number;
  onChanged: () => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const query = useCachedQuery(
    "finance:bills",
    async () => {
      const [billList, accountList, categoryList] = await Promise.all([
        api.getBills(),
        api.getAccountViews(false),
        api.getCategories("expense"),
      ]);
      return { bills: billList, accounts: accountList, categories: categoryList };
    },
    props.refreshKey,
  );
  const bills = query.data?.bills ?? EMPTY_BILLS;
  const accounts = query.data?.accounts ?? EMPTY_ACCOUNTS;
  const categories = query.data?.categories ?? EMPTY_CATEGORIES;
  const loading = query.loading;
  const error = query.error;
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<Bill | undefined>();
  const [pendingDelete, setPendingDelete] = useState<Bill | null>(null);
  const [payingId, setPayingId] = useState<string | null>(null);

  const counts = useMemo(() => {
    const out = { overdue: 0, due_soon: 0, upcoming: 0, paid: 0 };
    for (const bill of bills) out[bill.status] += 1;
    return out;
  }, [bills]);

  function openCreate() {
    setEditing(undefined);
    setFormOpen(true);
  }

  function openEdit(bill: Bill) {
    setEditing(bill);
    setFormOpen(true);
  }

  async function pay(bill: Bill) {
    setPayingId(bill.id);
    try {
      const updated = await api.payBill(bill.id);
      query.setData((prev) =>
        prev
          ? {
              ...prev,
              bills: prev.bills.map((item) => (item.id === updated.id ? updated : item)),
            }
          : prev,
      );
      toast(t("bills.paidToast"));
      props.onChanged();
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setPayingId(null);
    }
  }

  async function remove(bill: Bill) {
    await api.deleteBill(bill.id);
    query.setData((prev) =>
      prev ? { ...prev, bills: prev.bills.filter((item) => item.id !== bill.id) } : prev,
    );
    toast(t("bills.deleted"));
    props.onChanged();
  }

  function reminderLabel(days: number): string {
    return days === 0
      ? t("bills.reminder.none")
      : fill(t("bills.reminder.days"), days);
  }

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("bills.title")}</h1>
          <p className="page-subtitle">{t("bills.subtitle")}</p>
        </div>
        <div className="page-actions">
          <button className="btn primary" onClick={openCreate}>
            <Icon name="plus" size={16} /> {t("bills.new")}
          </button>
        </div>
      </header>

      {error && (
        <div className="form-error" style={{ marginBottom: 16 }}>
          {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
        </div>
      )}

      {bills.length > 0 && (
        <div className="summary-strip">
          <span>
            {fill(t("bills.count.overdue"), counts.overdue)}
          </span>
          <span>
            {fill(t("bills.count.dueSoon"), counts.due_soon)}
          </span>
          <span>
            {fill(t("bills.count.upcoming"), counts.upcoming)}
          </span>
        </div>
      )}

      {loading && bills.length === 0 ? (
        <div className="card">
          <SkeletonRows rows={4} />
        </div>
      ) : bills.length === 0 ? (
        <EmptyState
          title={t("bills.empty")}
          hint={t("bills.emptyHint")}
          mark={<Icon name="receipt" size={20} />}
          action={
            <button className="btn primary" onClick={openCreate}>
              {t("bills.new")}
            </button>
          }
        />
      ) : (
        <div className="bill-list">
          {bills.map((bill) => {
            const isPaid = bill.status === "paid";
            return (
              <div className={`card bill-card status-${bill.status}`} key={bill.id}>
                <div className="bill-card-head">
                  <div className="bill-title">
                    <span className="row-avatar">
                      <Icon name="receipt" size={14} />
                    </span>
                    <div>
                      <div className="bill-name">{bill.name}</div>
                      <div className="row-meta">
                        {t(`bills.recurrence.${bill.recurrence}`)}
                        {bill.accountName ? ` · ${bill.accountName}` : ""}
                        {bill.categoryName ? ` · ${bill.categoryName}` : ""}
                      </div>
                    </div>
                  </div>
                  <span className={`badge ${statusTone(bill.status)}`}>
                    {t(`bills.status.${bill.status}`)}
                  </span>
                </div>

                <div className="bill-figures">
                  <div>
                    <span className="loan-figure-label">{t("bills.amount")}</span>
                    <span className="loan-figure strong">
                      <Money amount={bill.amount} bengali={bengaliNumerals} />
                    </span>
                  </div>
                  <div>
                    <span className="loan-figure-label">{t("bills.nextDue")}</span>
                    <span className="loan-figure">
                      {bill.nextDue
                        ? formatDate(bill.nextDue, bengaliNumerals)
                        : isPaid
                          ? t("bills.status.paid")
                          : "—"}
                    </span>
                  </div>
                  <div>
                    <span className="loan-figure-label">{t("bills.reminder")}</span>
                    <span className="loan-figure">{reminderLabel(bill.reminderDays)}</span>
                  </div>
                </div>

                <div className="bill-actions">
                  <button
                    className="btn primary small"
                    disabled={isPaid || payingId === bill.id}
                    onClick={() => void pay(bill)}
                  >
                    {payingId === bill.id ? (
                      <Spinner size={13} />
                    ) : (
                      <Icon name="check" size={13} />
                    )}
                    {t("bills.markPaid")}
                  </button>
                  <button className="btn ghost small" onClick={() => openEdit(bill)}>
                    <Icon name="edit" size={13} /> {t("common.edit")}
                  </button>
                  <div className="spacer" />
                  <button
                    className="btn ghost small danger-text"
                    onClick={() => setPendingDelete(bill)}
                  >
                    <Icon name="trash" size={13} /> {t("common.delete")}
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      )}

      {formOpen && (
        <BillForm
          i18n={props.i18n}
          initial={editing}
          accounts={accounts}
          categories={categories}
          onClose={() => setFormOpen(false)}
          onSaved={() => {
            setFormOpen(false);
            props.onChanged();
          }}
        />
      )}

      {pendingDelete && (
        <ConfirmDialog
          title={t("bills.deleteTitle")}
          message={t("bills.deleteBody")}
          confirmLabel={t("common.delete")}
          danger
          onConfirm={() => remove(pendingDelete)}
          onClose={() => setPendingDelete(null)}
        />
      )}
    </>
  );
}

function BillForm(props: {
  i18n: I18n;
  initial?: Bill;
  accounts: AccountView[];
  categories: Category[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = props.i18n;
  const editing = Boolean(props.initial);
  const { closing, close } = useAnimatedClose(props.onClose);
  const [name, setName] = useState(props.initial?.name ?? "");
  const [amount, setAmount] = useState(
    props.initial ? String(props.initial.amount / 100).replace(/\.0+$/, "") : "",
  );
  const [accountId, setAccountId] = useState(
    props.initial?.accountId || props.accounts[0]?.id || "",
  );
  const [categoryId, setCategoryId] = useState(props.initial?.categoryId ?? "");
  const [recurrence, setRecurrence] = useState<BillRecurrence>(
    props.initial?.recurrence ?? "monthly",
  );
  const [dueDate, setDueDate] = useState(props.initial?.dueDate ?? todayISO());
  const [reminderDays, setReminderDays] = useState(props.initial?.reminderDays ?? 3);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!name.trim()) {
      setError(t("bills.nameRequired"));
      return;
    }
    const poisha = parseAmount(amount);
    if (!Number.isFinite(poisha) || poisha <= 0) {
      setError(t("bills.amountInvalid"));
      return;
    }
    if (!accountId) {
      setError(t("bills.accountRequired"));
      return;
    }
    if (!dueDate) {
      setError(t("bills.dueDate"));
      return;
    }
    setSaving(true);
    try {
      const input = {
        name: name.trim(),
        amount: poisha,
        accountId,
        categoryId: categoryId || undefined,
        recurrence,
        dueDate,
        reminderDays,
      };
      if (props.initial) await api.updateBill(props.initial.id, input);
      else await api.createBill(input);
      toast(editing ? t("bills.updated") : t("bills.saved"));
      close(props.onSaved);
    } catch (err) {
      setError(errorMessage(err));
      setSaving(false);
    }
  }

  return (
    <Modal
      title={editing ? t("bills.editTitle") : t("bills.new")}
      onClose={close}
      closing={closing}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={() => close()}>
            {t("common.cancel")}
          </button>
          <button className="btn primary" type="submit" form="bill-form" disabled={saving}>
            {saving && <Spinner size={13} />}
            {saving ? t("common.saving") : t("common.save")}
          </button>
        </>
      }
    >
      <form id="bill-form" className="form-grid" onSubmit={submit}>
        <label className="field">
          <span>{t("bills.name")}</span>
          <input
            autoFocus
            placeholder="Electricity"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </label>

        <div className="form-row">
          <label className="field">
            <span>{t("bills.amount")}</span>
            <input
              inputMode="decimal"
              placeholder="0"
              value={amount}
              onChange={(e) => setAmount(e.target.value)}
            />
          </label>
          <label className="field">
            <span>{t("bills.recurrence")}</span>
            <select
              value={recurrence}
              onChange={(e) => setRecurrence(e.target.value as BillRecurrence)}
            >
              {RECURRENCES.map((item) => (
                <option key={item.value} value={item.value}>
                  {t(item.key)}
                </option>
              ))}
            </select>
          </label>
        </div>

        <div className="form-row">
          <label className="field">
            <span>{t("bills.account")}</span>
            <select value={accountId} onChange={(e) => setAccountId(e.target.value)}>
              {props.accounts.map((account) => (
                <option key={account.id} value={account.id}>
                  {account.name}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>{t("bills.category")}</span>
            <select value={categoryId} onChange={(e) => setCategoryId(e.target.value)}>
              <option value="">{t("budgets.allCategories")}</option>
              {props.categories.map((category) => (
                <option key={category.id} value={category.id}>
                  {category.name}
                </option>
              ))}
            </select>
          </label>
        </div>

        <div className="form-row">
          <label className="field">
            <span>{t("bills.dueDate")}</span>
            <input type="date" value={dueDate} onChange={(e) => setDueDate(e.target.value)} />
          </label>
          <label className="field">
            <span>{t("bills.reminderLabel")}</span>
            <select
              value={reminderDays}
              onChange={(e) => setReminderDays(Number(e.target.value))}
            >
              {[0, 1, 3, 7].map((days) => (
                <option key={days} value={days}>
                  {days === 0
                    ? t("bills.reminder.none")
                    : fill(t("bills.reminder.days"), days)}
                </option>
              ))}
            </select>
          </label>
        </div>

        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}
