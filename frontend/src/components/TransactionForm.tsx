import { useEffect, useMemo, useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import { parseAmount, todayISO } from "../lib/money";
import { toast } from "../lib/toast";
import type {
  AccountView,
  Category,
  Transaction,
  TransactionInput,
  TransactionKind,
} from "../lib/types";
import type { I18n } from "../i18n";
import { Icon, Modal, Spinner, useAnimatedClose } from "./ui";
import Combobox from "./Combobox";

const PRIMARY: { kind: TransactionKind; icon: string; tone: string }[] = [
  { kind: "expense", icon: "arrowDown", tone: "expense" },
  { kind: "income", icon: "arrowUp", tone: "income" },
];

const SECONDARY: { kind: TransactionKind; labelKey: string; icon: string }[] = [
  { kind: "transfer", labelKey: "transactions.transfer", icon: "transfer" },
  { kind: "adjustment", labelKey: "transactions.adjustment", icon: "activity" },
];

export default function TransactionForm(props: {
  initialKind: TransactionKind;
  initial?: Transaction;
  i18n: I18n;
  onClose: () => void;
  onSaved: (tx: Transaction) => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const editing = Boolean(props.initial);
  const { closing, close } = useAnimatedClose(props.onClose);
  const lockedLoan = Boolean(props.initial?.loanId);

  const startKind: TransactionKind =
    props.initial?.kind ??
    (props.initialKind === "income" ||
    props.initialKind === "expense" ||
    props.initialKind === "transfer" ||
    props.initialKind === "adjustment"
      ? props.initialKind
      : "expense");

  const [kind, setKind] = useState<TransactionKind>(startKind);
  const [amount, setAmount] = useState(
    props.initial
      ? String(props.initial.amount / 100).replace(/\.0+$/, "").replace(/(\.\d)0$/, "$1")
      : "",
  );
  const [date, setDate] = useState(props.initial?.date ?? todayISO());
  const [accountId, setAccountId] = useState(props.initial?.accountId ?? "");
  const [toAccountId, setToAccountId] = useState(props.initial?.toAccountId ?? "");
  const [categoryId, setCategoryId] = useState(props.initial?.categoryId ?? "");
  const [direction, setDirection] = useState<"in" | "out">(
    props.initial?.direction === "in" ? "in" : "out",
  );
  const [note, setNote] = useState(props.initial?.note ?? "");
  const [accounts, setAccounts] = useState<AccountView[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    Promise.all([api.getAccountViews(false), api.getCategories("")])
      .then(([accs, cats]) => {
        setAccounts(accs);
        setCategories(cats);
        setAccountId((prev) => prev || accs[0]?.id || "");
        setToAccountId((prev) => prev || accs[1]?.id || accs[0]?.id || "");
      })
      .catch((e) => setError(errorMessage(e)));
  }, []);

  const showCategory = kind === "income" || kind === "expense";
  const showToAccount = kind === "transfer";
  const showDirection = kind === "adjustment";
  const primaryIndex = PRIMARY.findIndex((item) => item.kind === kind);

  const kindCategories = useMemo(
    () => categories.filter((c) => c.kind === (kind === "income" ? "income" : "expense")),
    [categories, kind],
  );

  const categoryOptions = useMemo(
    () =>
      kindCategories.map((c) => ({
        id: c.id,
        label: c.name,
        hint: c.isSystem ? undefined : "custom",
      })),
    [kindCategories],
  );

  const otherAccounts = accounts.filter((a) => a.id !== accountId);

  function pickKind(next: TransactionKind) {
    if (lockedLoan) return;
    if (next !== kind) setCategoryId("");
    setKind(next);
  }

  async function createCategory(name: string) {
    try {
      const created = await api.createCategory({
        name,
        kind: kind === "income" ? "income" : "expense",
        icon: "",
        color: "",
      });
      setCategories((prev) => [...prev, created]);
      setCategoryId(created.id);
      toast(t("transactions.categoryCreated"));
      return { id: created.id, label: created.name };
    } catch (e) {
      setError(errorMessage(e));
      return null;
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");

    const poisha = parseAmount(amount);
    if (!Number.isFinite(poisha) || poisha <= 0) {
      setError(`${t("common.amount")} — ${t("common.error")}`);
      return;
    }
    if (!accountId) {
      setError(t("common.account"));
      return;
    }
    if (showCategory && !categoryId) {
      setError(t("transactions.chooseCategory"));
      return;
    }
    if (showToAccount && (!toAccountId || toAccountId === accountId)) {
      setError(t("transactions.toAccount"));
      return;
    }

    const input: TransactionInput = {
      kind,
      amount: poisha,
      date,
      accountId,
      toAccountId: showToAccount ? toAccountId : undefined,
      categoryId: showCategory ? categoryId : undefined,
      direction: showDirection ? direction : undefined,
      note: note.trim() || undefined,
    };

    setSaving(true);
    try {
      const saved = props.initial
        ? await api.updateTransaction(props.initial.id, input)
        : await api.createTransaction(input);
      toast(editing ? t("transactions.updated") : t("transactions.saved"));
      close(() => props.onSaved(saved));
    } catch (err) {
      setError(errorMessage(err));
      setSaving(false);
    }
  }

  return (
    <Modal
      title={editing ? t("transactions.editTitle") : t("transactions.new")}
      onClose={close}
      closing={closing}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={() => close()}>
            {t("common.cancel")}
          </button>
          <button type="submit" form="transaction-form" className="btn primary" disabled={saving}>
            {saving && <Spinner size={13} />}
            {saving ? t("common.saving") : t("common.save")}
          </button>
        </>
      }
    >
      <form id="transaction-form" className="entry-form" onSubmit={submit}>
        {lockedLoan && <div className="form-note">{t("transactions.loanLocked")}</div>}

        <div className="entry-kind">
          <div className={`kind-toggle ${kind}`}>
            <span
              className="kind-indicator"
              style={{
                opacity: primaryIndex < 0 ? 0 : 1,
                transform: primaryIndex < 0 ? "scaleX(0.85)" : `translateX(${primaryIndex * 100}%)`,
              }}
              aria-hidden="true"
            />
            {PRIMARY.map((item) => (
              <button
                key={item.kind}
                type="button"
                className={`kind-option ${item.tone} ${kind === item.kind ? "active" : ""}`}
                aria-pressed={kind === item.kind}
                disabled={lockedLoan}
                onClick={() => pickKind(item.kind)}
              >
                <Icon name={item.icon} size={15} />
                {t(`transactions.${item.kind}`)}
              </button>
            ))}
          </div>
          <div className="kind-secondary">
            {SECONDARY.map((item) => (
              <button
                key={item.kind}
                type="button"
                className={`chip ${kind === item.kind ? "active" : ""}`}
                aria-pressed={kind === item.kind}
                disabled={lockedLoan}
                onClick={() => pickKind(item.kind)}
              >
                <Icon name={item.icon} size={13} />
                {t(item.labelKey)}
              </button>
            ))}
          </div>
        </div>

        <label className="entry-amount">
          <span className="amount-label">{t("common.amount")}</span>
          <span className="amount-box">
            <span className="amount-currency">৳</span>
            <input
              className="amount-input"
              inputMode="decimal"
              autoFocus
              placeholder={bengaliNumerals ? "০" : "0"}
              value={amount}
              onChange={(e) => setAmount(e.target.value)}
            />
          </span>
        </label>

        <div className="form-row">
          <label className="field">
            <span>{t("common.date")}</span>
            <input type="date" value={date} onChange={(e) => setDate(e.target.value)} />
          </label>
          <label className="field">
            <span>{t("common.account")}</span>
            <select value={accountId} onChange={(e) => setAccountId(e.target.value)}>
              {accounts.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </select>
          </label>
        </div>

        {showCategory && (
          <div className="entry-field">
            <span>{t("common.category")}</span>
            <Combobox
              value={categoryId}
              options={categoryOptions}
              placeholder={t("transactions.searchCategory")}
              ariaLabel={t("common.category")}
              onChange={setCategoryId}
              onCreate={createCategory}
              createLabel={(name) =>
                t("transactions.createCategory").replace("{name}", name)
              }
              emptyLabel={t("transactions.searchCategory")}
            />
          </div>
        )}

        {showToAccount && (
          <label className="field">
            <span>{t("transactions.toAccount")}</span>
            <select value={toAccountId} onChange={(e) => setToAccountId(e.target.value)}>
              {otherAccounts.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </select>
          </label>
        )}

        {showDirection && (
          <div className="entry-field">
            <span>{t("transactions.direction")}</span>
            <div className="segmented">
              <button
                type="button"
                className={direction === "out" ? "active" : ""}
                onClick={() => setDirection("out")}
              >
                {t("transactions.direction.out")}
              </button>
              <button
                type="button"
                className={direction === "in" ? "active" : ""}
                onClick={() => setDirection("in")}
              >
                {t("transactions.direction.in")}
              </button>
            </div>
          </div>
        )}

        <label className="field">
          <span>{t("common.note")}</span>
          <input
            type="text"
            placeholder={t("transactions.notePlaceholder")}
            value={note}
            onChange={(e) => setNote(e.target.value)}
          />
        </label>

        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}
