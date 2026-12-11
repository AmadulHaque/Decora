import { useEffect, useMemo, useState } from "react";
import type { FormEvent } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import { formatDate, parseAmount } from "../lib/money";
import { toast } from "../lib/toast";
import type { BudgetProgress, Category } from "../lib/types";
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

const PERIODS = [
  { value: "monthly", key: "budgets.period.monthly" },
  { value: "weekly", key: "budgets.period.weekly" },
  { value: "yearly", key: "budgets.period.yearly" },
  { value: "custom", key: "budgets.period.custom" },
];

function firstOfMonth(): string {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-01`;
}

export default function Budgets(props: {
  i18n: I18n;
  refreshKey: number;
  onChanged: () => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const [budgets, setBudgets] = useState<BudgetProgress[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<BudgetProgress | undefined>();
  const [pendingDelete, setPendingDelete] = useState<BudgetProgress | null>(null);

  function openCreate() {
    setEditing(undefined);
    setFormOpen(true);
  }

  function openEdit(budget: BudgetProgress) {
    setEditing(budget);
    setFormOpen(true);
  }

  useEffect(() => {
    let alive = true;
    Promise.all([api.getBudgets(), api.getCategories("expense")])
      .then(([list, cats]) => {
        if (!alive) return;
        setBudgets(list);
        setCategories(cats);
        setError("");
      })
      .catch((e) => {
        if (alive) setError(errorMessage(e));
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [props.refreshKey]);

  async function remove(budget: BudgetProgress) {
    await api.deleteBudget(budget.id);
    setBudgets((prev) => prev.filter((b) => b.id !== budget.id));
    props.onChanged();
    toast(t("budgets.deleted"), {
      action: {
        label: t("common.undo"),
        onClick: () => {
          api
            .restoreBudget(budget.id)
            .then(() => {
              toast(t("budgets.restored"));
              props.onChanged();
            })
            .catch((e) => toast(errorMessage(e), { tone: "error" }));
        },
      },
    });
  }

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("nav.budgets")}</h1>
          <p className="page-subtitle">{t("budgets.subtitle")}</p>
        </div>
        <div className="page-actions">
          <button className="btn primary" onClick={openCreate}>
            <Icon name="plus" size={14} /> {t("budgets.new")}
          </button>
        </div>
      </header>

      {error && (
        <div className="form-error" style={{ marginBottom: 16 }}>
          {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
        </div>
      )}

      {loading && budgets.length === 0 ? (
        <div className="card">
          <SkeletonRows rows={4} />
        </div>
      ) : budgets.length === 0 ? (
        <EmptyState
          title={t("budgets.empty")}
          hint={t("budgets.emptyHint")}
          mark={<Icon name="chart" size={20} />}
          action={
            <button className="btn primary" onClick={openCreate}>
              {t("budgets.new")}
            </button>
          }
        />
      ) : (
        <div className="budget-list">
          {budgets.map((budget) => (
            <div className="card" key={budget.id}>
              <div className="budget-row-head" style={{ marginBottom: 8 }}>
                <div>
                  <div style={{ fontWeight: 600 }}>{budget.name}</div>
                  <div className="row-meta">
                    {budget.categoryName || t("budgets.allCategories")} · {budget.period}
                    {budget.periodStart && budget.periodEnd
                      ? ` · ${formatDate(budget.periodStart, bengaliNumerals)} – ${formatDate(
                          budget.periodEnd,
                          bengaliNumerals,
                        )}`
                      : ""}{" "}
                    · {Math.round(budget.percent)}%
                  </div>
                </div>
                <div style={{ display: "flex", alignItems: "center", gap: 4 }}>
                  <span className="money">
                    <Money amount={budget.spent} bengali={bengaliNumerals} /> /{" "}
                    <Money amount={budget.limit} bengali={bengaliNumerals} />
                  </span>
                  <button
                    className="icon-button small"
                    title={t("common.edit")}
                    aria-label={`${t("common.edit")} ${budget.name}`}
                    onClick={() => openEdit(budget)}
                  >
                    <Icon name="edit" size={15} />
                  </button>
                  <button
                    className="icon-button small danger"
                    title={t("common.delete")}
                    aria-label={`${t("common.delete")} ${budget.name}`}
                    onClick={() => setPendingDelete(budget)}
                  >
                    <Icon name="trash" size={15} />
                  </button>
                </div>
              </div>
              <Progress
                value={budget.percent}
                tone={budget.percent > 100 ? "expense" : budget.percent >= 80 ? "warning" : "accent"}
              />
            </div>
          ))}
        </div>
      )}

      {formOpen && (
        <BudgetForm
          i18n={props.i18n}
          initial={editing}
          categories={categories}
          bengaliNumerals={bengaliNumerals}
          onClose={() => {
            setFormOpen(false);
            setEditing(undefined);
          }}
          onSaved={() => {
            setFormOpen(false);
            setEditing(undefined);
            props.onChanged();
          }}
        />
      )}

      {pendingDelete && (
        <ConfirmDialog
          title={t("budgets.deleteTitle")}
          message={t("budgets.deleteBody")}
          confirmLabel={t("common.delete")}
          danger
          onConfirm={() => remove(pendingDelete)}
          onClose={() => setPendingDelete(null)}
        />
      )}
    </>
  );
}

function BudgetForm(props: {
  i18n: I18n;
  initial?: BudgetProgress;
  categories: Category[];
  bengaliNumerals: boolean;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = props.i18n;
  const editing = Boolean(props.initial);
  const { closing, close } = useAnimatedClose(props.onClose);
  const [name, setName] = useState(props.initial?.name ?? "");
  const [categoryId, setCategoryId] = useState(props.initial?.categoryId ?? "");
  const [period, setPeriod] = useState(props.initial?.period ?? "monthly");
  const [limit, setLimit] = useState(
    props.initial ? String(props.initial.limit / 100).replace(/\.0+$/, "") : "",
  );
  const [startDate, setStartDate] = useState(props.initial?.startDate ?? firstOfMonth());
  const [endDate, setEndDate] = useState(props.initial?.endDate ?? "");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  const needsEnd = period === "custom" || period === "event";

  const limitPreview = useMemo(() => parseAmount(limit), [limit]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!name.trim()) {
      setError(t("budgets.nameRequired"));
      return;
    }
    const poisha = parseAmount(limit);
    if (!Number.isFinite(poisha) || poisha <= 0) {
      setError(t("budgets.limitInvalid"));
      return;
    }
    if (needsEnd && !endDate) {
      setError(t("budgets.endRequired"));
      return;
    }
    setSaving(true);
    try {
      const input = {
        name: name.trim(),
        categoryId: categoryId || undefined,
        period,
        limit: poisha,
        startDate,
        endDate: needsEnd && endDate ? endDate : undefined,
      };
      if (props.initial) await api.updateBudget(props.initial.id, input);
      else await api.createBudget(input);
      toast(editing ? t("budgets.updated") : t("budgets.created"));
      close(props.onSaved);
    } catch (err) {
      setError(errorMessage(err));
      setSaving(false);
    }
  }

  return (
    <Modal
      title={editing ? t("budgets.editTitle") : t("budgets.new")}
      onClose={close}
      closing={closing}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={() => close()}>
            {t("common.cancel")}
          </button>
          <button className="btn primary" type="submit" form="budget-form" disabled={saving}>
            {saving && <Spinner size={13} />}
            {saving ? t("common.saving") : editing ? t("common.save") : t("budgets.create")}
          </button>
        </>
      }
    >
      <form id="budget-form" className="form-grid" onSubmit={submit}>
        <div className="form-row">
          <label className="field">
            <span>{t("budgets.name")}</span>
            <input autoFocus placeholder="Groceries" value={name} onChange={(e) => setName(e.target.value)} />
          </label>
          <label className="field">
            <span>{t("budgets.category")}</span>
            <select value={categoryId} onChange={(e) => setCategoryId(e.target.value)}>
              <option value="">{t("budgets.allCategories")}</option>
              {props.categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          </label>
        </div>

        <div className="form-row">
          <label className="field">
            <span>{t("budgets.period")}</span>
            <select value={period} onChange={(e) => setPeriod(e.target.value)}>
              {PERIODS.map((p) => (
                <option key={p.value} value={p.value}>
                  {t(p.key)}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>
              {t("budgets.limit")}{" "}
              {limitPreview > 0 ? `· ৳ ${(limitPreview / 100).toFixed(0)}` : ""}
            </span>
            <input
              inputMode="decimal"
              placeholder="8000"
              value={limit}
              onChange={(e) => setLimit(e.target.value)}
            />
          </label>
        </div>

        <div className="form-row">
          <label className="field">
            <span>{t("budgets.startDate")}</span>
            <input type="date" value={startDate} onChange={(e) => setStartDate(e.target.value)} />
          </label>
          {needsEnd ? (
            <label className="field">
              <span>{t("budgets.endDate")}</span>
              <input type="date" value={endDate} onChange={(e) => setEndDate(e.target.value)} />
            </label>
          ) : (
            <div className="field">
              <span>{t("budgets.endDate")}</span>
              <div className="form-note" style={{ lineHeight: "30px" }}>
                {t("budgets.autoEnd")}
              </div>
            </div>
          )}
        </div>

        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}
