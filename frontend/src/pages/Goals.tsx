import { useMemo, useState } from "react";
import type { FormEvent } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import { formatDate, parseAmount, todayISO } from "../lib/money";
import { toast } from "../lib/toast";
import type { AccountView, Goal, GoalContribution } from "../lib/types";
import { useCachedQuery } from "../lib/cache";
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
import ConfirmDialog from "../components/ConfirmDialog";

const EMPTY_GOALS: Goal[] = [];
const EMPTY_ACCOUNTS: AccountView[] = [];

function fill(template: string, value: string | number): string {
  return template.replace("{count}", String(value)).replace("{date}", String(value));
}

export default function Goals(props: {
  i18n: I18n;
  refreshKey: number;
  onChanged: () => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const query = useCachedQuery(
    "finance:goals",
    async () => {
      const [goalList, accountList] = await Promise.all([
        api.getGoals(),
        api.getAccountViews(false),
      ]);
      return { goals: goalList, accounts: accountList };
    },
    props.refreshKey,
  );
  const goals = query.data?.goals ?? EMPTY_GOALS;
  const accounts = query.data?.accounts ?? EMPTY_ACCOUNTS;
  const loading = query.loading;
  const error = query.error;
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<Goal | undefined>();
  const [moneyGoal, setMoneyGoal] = useState<Goal | null>(null);
  const [pendingWithdraw, setPendingWithdraw] = useState<GoalContribution | null>(null);
  const [pendingDelete, setPendingDelete] = useState<Goal | null>(null);

  const totals = useMemo(() => {
    let saved = 0;
    let target = 0;
    for (const goal of goals) {
      saved += goal.saved;
      target += goal.targetAmount;
    }
    return { saved, target };
  }, [goals]);

  function replaceGoal(updated: Goal) {
    query.setData((prev) => {
      const list = prev?.goals ?? [];
      const exists = list.some((goal) => goal.id === updated.id);
      return {
        goals: exists
          ? list.map((goal) => (goal.id === updated.id ? updated : goal))
          : [...list, updated],
        accounts: prev?.accounts ?? [],
      };
    });
  }

  async function withdraw(contribution: GoalContribution) {
    const updated = await api.withdrawGoalContribution(contribution.id);
    replaceGoal(updated);
    toast(t("goals.withdrawnToast"));
  }

  async function remove(goal: Goal) {
    await api.deleteGoal(goal.id);
    query.setData((prev) =>
      prev ? { ...prev, goals: prev.goals.filter((item) => item.id !== goal.id) } : prev,
    );
    toast(t("goals.deleted"));
    props.onChanged();
  }

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("goals.title")}</h1>
          <p className="page-subtitle">{t("goals.subtitle")}</p>
        </div>
        <div className="page-actions">
          <button
            className="btn primary"
            onClick={() => {
              setEditing(undefined);
              setFormOpen(true);
            }}
          >
            <Icon name="plus" size={16} /> {t("goals.new")}
          </button>
        </div>
      </header>

      {error && (
        <div className="form-error" style={{ marginBottom: 16 }}>
          {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
        </div>
      )}

      {goals.length > 0 && (
        <div className="summary-strip">
          <span>
            {t("goals.totalSaved")}:{" "}
            <strong>
              <Money amount={totals.saved} bengali={bengaliNumerals} />
            </strong>{" "}
            / <Money amount={totals.target} bengali={bengaliNumerals} />
          </span>
          <span>{fill(t("goals.active"), goals.length)}</span>
        </div>
      )}

      {loading && goals.length === 0 ? (
        <div className="card">
          <SkeletonRows rows={4} />
        </div>
      ) : goals.length === 0 ? (
        <EmptyState
          title={t("goals.empty")}
          hint={t("goals.emptyHint")}
          mark={<Icon name="target" size={20} />}
          action={
            <button
              className="btn primary"
              onClick={() => {
                setEditing(undefined);
                setFormOpen(true);
              }}
            >
              {t("goals.new")}
            </button>
          }
        />
      ) : (
        <div className="goal-list">
          {goals.map((goal) => {
            const percent = Math.round(goal.progress);
            return (
              <div className="card goal-card" key={goal.id}>
                <div className="goal-card-head">
                  <div className="goal-title">
                    <span className="row-avatar">
                      <Icon name="target" size={14} />
                    </span>
                    <div>
                      <div className="goal-name">{goal.name}</div>
                      <div className="row-meta">
                        {goal.targetDate
                          ? fill(
                              t("goals.targetBy"),
                              formatDate(goal.targetDate, bengaliNumerals),
                            )
                          : t("goals.noDeadline")}
                        {goal.accountName ? ` · ${goal.accountName}` : ""}
                      </div>
                    </div>
                  </div>
                  <span className="badge accent">{percent}%</span>
                </div>

                <div className="goal-figures">
                  <div>
                    <span className="loan-figure-label">{t("goals.saved")}</span>
                    <span className="loan-figure strong">
                      <Money amount={goal.saved} bengali={bengaliNumerals} />
                    </span>
                  </div>
                  <div>
                    <span className="loan-figure-label">{t("goals.target")}</span>
                    <span className="loan-figure">
                      <Money amount={goal.targetAmount} bengali={bengaliNumerals} />
                    </span>
                  </div>
                  <div>
                    <span className="loan-figure-label">{t("goals.monthly")}</span>
                    <span className="loan-figure">
                      {goal.monthlyContribution > 0 ? (
                        <Money amount={goal.monthlyContribution} bengali={bengaliNumerals} />
                      ) : (
                        "—"
                      )}
                    </span>
                  </div>
                </div>

                <Progress value={goal.progress} />

                <div className="goal-actions">
                  <button className="btn primary small" onClick={() => setMoneyGoal(goal)}>
                    <Icon name="plus" size={13} /> {t("goals.addMoney")}
                  </button>
                  <button
                    className="btn ghost small"
                    onClick={() => {
                      setEditing(goal);
                      setFormOpen(true);
                    }}
                  >
                    <Icon name="edit" size={13} /> {t("common.edit")}
                  </button>
                  <div className="spacer" />
                  <button
                    className="btn ghost small danger-text"
                    onClick={() => setPendingDelete(goal)}
                  >
                    <Icon name="trash" size={13} /> {t("common.delete")}
                  </button>
                </div>

                <div className="goal-history">
                  <div className="goal-history-title">{t("goals.history")}</div>
                  {goal.contributions.length === 0 ? (
                    <p className="text-faint text-small">{t("goals.noHistory")}</p>
                  ) : (
                    goal.contributions.map((contribution) => (
                      <div className="goal-history-row" key={contribution.id}>
                        <span>{formatDate(contribution.date, bengaliNumerals)}</span>
                        <span className="text-faint text-small">
                          {contribution.note ?? contribution.accountName}
                        </span>
                        <Money amount={contribution.amount} bengali={bengaliNumerals} />
                        <button
                          className="icon-button small"
                          title={t("goals.withdraw")}
                          aria-label={t("goals.withdraw")}
                          onClick={() => setPendingWithdraw(contribution)}
                        >
                          <Icon name="minus" size={14} />
                        </button>
                      </div>
                    ))
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}

      {formOpen && (
        <GoalForm
          i18n={props.i18n}
          initial={editing}
          accounts={accounts}
          onClose={() => setFormOpen(false)}
          onSaved={(goal) => {
            replaceGoal(goal);
            setFormOpen(false);
          }}
        />
      )}

      {moneyGoal && (
        <ContributionForm
          i18n={props.i18n}
          goal={moneyGoal}
          accounts={accounts}
          onClose={() => setMoneyGoal(null)}
          onSaved={(goal) => {
            replaceGoal(goal);
            setMoneyGoal(null);
          }}
        />
      )}

      {pendingWithdraw && (
        <ConfirmDialog
          title={t("goals.withdrawTitle")}
          message={t("goals.withdrawBody")}
          confirmLabel={t("goals.withdraw")}
          danger
          onConfirm={() => withdraw(pendingWithdraw)}
          onClose={() => setPendingWithdraw(null)}
        />
      )}

      {pendingDelete && (
        <ConfirmDialog
          title={t("goals.deleteTitle")}
          message={t("goals.deleteBody")}
          confirmLabel={t("common.delete")}
          danger
          onConfirm={() => remove(pendingDelete)}
          onClose={() => setPendingDelete(null)}
        />
      )}
    </>
  );
}

function GoalForm(props: {
  i18n: I18n;
  initial?: Goal;
  accounts: AccountView[];
  onClose: () => void;
  onSaved: (goal: Goal) => void;
}) {
  const { t } = props.i18n;
  const editing = Boolean(props.initial);
  const { closing, close } = useAnimatedClose(props.onClose);
  const [name, setName] = useState(props.initial?.name ?? "");
  const [target, setTarget] = useState(
    props.initial ? String(props.initial.targetAmount / 100).replace(/\.0+$/, "") : "",
  );
  const [targetDate, setTargetDate] = useState(props.initial?.targetDate ?? "");
  const [accountId, setAccountId] = useState(props.initial?.accountId ?? "");
  const [monthly, setMonthly] = useState(
    props.initial && props.initial.monthlyContribution > 0
      ? String(props.initial.monthlyContribution / 100).replace(/\.0+$/, "")
      : "",
  );
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!name.trim()) {
      setError(t("goals.nameRequired"));
      return;
    }
    const targetAmount = parseAmount(target);
    if (!Number.isFinite(targetAmount) || targetAmount <= 0) {
      setError(t("goals.targetInvalid"));
      return;
    }
    const monthlyContribution = monthly.trim() ? parseAmount(monthly) : 0;
    if (!Number.isFinite(monthlyContribution) || monthlyContribution < 0) {
      setError(t("goals.targetInvalid"));
      return;
    }
    setSaving(true);
    try {
      const input = {
        name: name.trim(),
        targetAmount,
        targetDate: targetDate || undefined,
        accountId: accountId || undefined,
        monthlyContribution,
      };
      const saved = props.initial
        ? await api.updateGoal(props.initial.id, input)
        : await api.createGoal(input);
      toast(editing ? t("goals.updated") : t("goals.created"));
      close(() => props.onSaved(saved));
    } catch (err) {
      setError(errorMessage(err));
      setSaving(false);
    }
  }

  return (
    <Modal
      title={editing ? t("goals.editTitle") : t("goals.new")}
      onClose={close}
      closing={closing}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={() => close()}>
            {t("common.cancel")}
          </button>
          <button className="btn primary" type="submit" form="goal-form" disabled={saving}>
            {saving && <Spinner size={13} />}
            {saving ? t("common.saving") : t("common.save")}
          </button>
        </>
      }
    >
      <form id="goal-form" className="form-grid" onSubmit={submit}>
        <label className="field">
          <span>{t("goals.name")}</span>
          <input
            autoFocus
            placeholder="Emergency fund"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </label>

        <div className="form-row">
          <label className="field">
            <span>{t("goals.target")}</span>
            <input
              inputMode="decimal"
              placeholder="0"
              value={target}
              onChange={(e) => setTarget(e.target.value)}
            />
          </label>
          <label className="field">
            <span>{t("goals.targetDate")}</span>
            <input
              type="date"
              value={targetDate}
              onChange={(e) => setTargetDate(e.target.value)}
            />
          </label>
        </div>

        <div className="form-row">
          <label className="field">
            <span>{t("goals.account")}</span>
            <select value={accountId} onChange={(e) => setAccountId(e.target.value)}>
              <option value="">{t("goals.noAccount")}</option>
              {props.accounts.map((account) => (
                <option key={account.id} value={account.id}>
                  {account.name}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>{t("goals.monthly")}</span>
            <input
              inputMode="decimal"
              placeholder="0"
              value={monthly}
              onChange={(e) => setMonthly(e.target.value)}
            />
          </label>
        </div>

        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}

function ContributionForm(props: {
  i18n: I18n;
  goal: Goal;
  accounts: AccountView[];
  onClose: () => void;
  onSaved: (goal: Goal) => void;
}) {
  const { t } = props.i18n;
  const { closing, close } = useAnimatedClose(props.onClose);
  const [amount, setAmount] = useState("");
  const [date, setDate] = useState(todayISO());
  const [accountId, setAccountId] = useState(
    props.goal.accountId || props.accounts[0]?.id || "",
  );
  const [note, setNote] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    const poisha = parseAmount(amount);
    if (!Number.isFinite(poisha) || poisha <= 0) {
      setError(t("goals.contributionInvalid"));
      return;
    }
    if (!accountId) {
      setError(t("goals.accountRequired"));
      return;
    }
    setSaving(true);
    try {
      const saved = await api.addGoalContribution({
        goalId: props.goal.id,
        amount: poisha,
        date,
        accountId,
        note: note.trim() || undefined,
      });
      toast(t("goals.savedToast"));
      close(() => props.onSaved(saved));
    } catch (err) {
      setError(errorMessage(err));
      setSaving(false);
    }
  }

  return (
    <Modal
      title={t("goals.addTitle")}
      onClose={close}
      closing={closing}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={() => close()}>
            {t("common.cancel")}
          </button>
          <button className="btn primary" type="submit" form="goal-money-form" disabled={saving}>
            {saving && <Spinner size={13} />}
            {saving ? t("common.saving") : t("goals.addMoney")}
          </button>
        </>
      }
    >
      <form id="goal-money-form" className="form-grid" onSubmit={submit}>
        <p className="form-note">{props.goal.name}</p>
        <div className="form-row">
          <label className="field">
            <span>{t("goals.amount")}</span>
            <input
              autoFocus
              inputMode="decimal"
              placeholder="0"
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
            <span>{t("goals.account")}</span>
            <select value={accountId} onChange={(e) => setAccountId(e.target.value)}>
              {props.accounts.map((account) => (
                <option key={account.id} value={account.id}>
                  {account.name}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>{t("goals.note")}</span>
            <input value={note} onChange={(e) => setNote(e.target.value)} />
          </label>
        </div>
        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}
