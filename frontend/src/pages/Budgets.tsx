import { useEffect, useMemo, useState } from "react";
import type { FormEvent } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import { parseAmount } from "../lib/money";
import type { BudgetProgress, Category } from "../lib/types";
import { EmptyState, Icon, Modal, Money, Progress } from "../components/ui";

const PERIODS = [
  { value: "monthly", label: "Monthly" },
  { value: "weekly", label: "Weekly" },
  { value: "yearly", label: "Yearly" },
  { value: "custom", label: "Custom range" },
];

function firstOfMonth(): string {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-01`;
}

export default function Budgets(props: { i18n: I18n }) {
  const { t, bengaliNumerals } = props.i18n;
  const [budgets, setBudgets] = useState<BudgetProgress[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [formOpen, setFormOpen] = useState(false);

  function reload() {
    Promise.all([api.getBudgets(), api.getCategories("expense")])
      .then(([list, cats]) => {
        setBudgets(list);
        setCategories(cats);
        setError("");
      })
      .catch((e) => setError(errorMessage(e)))
      .finally(() => setLoading(false));
  }

  useEffect(reload, []);

  async function remove(budget: BudgetProgress) {
    if (!window.confirm(`Delete the “${budget.name}” budget?`)) return;
    try {
      await api.deleteBudget(budget.id);
      setBudgets((prev) => prev.filter((b) => b.id !== budget.id));
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("nav.budgets")}</h1>
          <p className="page-subtitle">Monthly limits with live progress from the ledger.</p>
        </div>
        <div className="page-actions">
          <button className="btn primary" onClick={() => setFormOpen(true)}>
            <Icon name="plus" size={14} /> New budget
          </button>
        </div>
      </header>

      {error && (
        <div className="form-error" style={{ marginBottom: 16 }}>
          {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
        </div>
      )}

      {loading ? (
        <p className="loading-line">{t("common.loading")}</p>
      ) : budgets.length === 0 ? (
        <EmptyState
          title="No budgets yet"
          hint="Set a monthly limit for a category and watch the progress bar fill as you spend."
          mark={<Icon name="chart" size={20} />}
          action={
            <button className="btn primary" onClick={() => setFormOpen(true)}>
              New budget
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
                    {budget.categoryName || "All categories"} · {budget.period} ·{" "}
                    {Math.round(budget.percent)}%
                  </div>
                </div>
                <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
                  <span className="money">
                    <Money amount={budget.spent} bengali={bengaliNumerals} /> /{" "}
                    <Money amount={budget.limit} bengali={bengaliNumerals} />
                  </span>
                  <button
                    className="icon-button"
                    title="Delete budget"
                    onClick={() => void remove(budget)}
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
          categories={categories}
          bengaliNumerals={bengaliNumerals}
          onClose={() => setFormOpen(false)}
          onSaved={() => {
            setFormOpen(false);
            reload();
          }}
        />
      )}
    </>
  );
}

function BudgetForm(props: {
  categories: Category[];
  bengaliNumerals: boolean;
  onClose: () => void;
  onSaved: () => void;
}) {
  const [name, setName] = useState("");
  const [categoryId, setCategoryId] = useState("");
  const [period, setPeriod] = useState("monthly");
  const [limit, setLimit] = useState("");
  const [startDate, setStartDate] = useState(firstOfMonth());
  const [endDate, setEndDate] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  const needsEnd = period === "custom" || period === "event";

  const limitPreview = useMemo(() => parseAmount(limit), [limit]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!name.trim()) {
      setError("Budget name is required.");
      return;
    }
    const poisha = parseAmount(limit);
    if (!Number.isFinite(poisha) || poisha <= 0) {
      setError("Limit must be a positive amount.");
      return;
    }
    if (needsEnd && !endDate) {
      setError("End date is required for a custom range.");
      return;
    }
    setSaving(true);
    try {
      await api.createBudget({
        name: name.trim(),
        categoryId: categoryId || undefined,
        period,
        limit: poisha,
        startDate,
        endDate: needsEnd && endDate ? endDate : undefined,
      });
      props.onSaved();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal
      title="New budget"
      onClose={props.onClose}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={props.onClose}>
            Cancel
          </button>
          <button className="btn primary" type="submit" form="budget-form" disabled={saving}>
            {saving ? "Saving…" : "Create budget"}
          </button>
        </>
      }
    >
      <form id="budget-form" className="form-grid" onSubmit={submit}>
        <div className="form-row">
          <label className="field">
            <span>Name</span>
            <input
              autoFocus
              placeholder="Groceries"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <label className="field">
            <span>Category</span>
            <select value={categoryId} onChange={(e) => setCategoryId(e.target.value)}>
              <option value="">All categories</option>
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
            <span>Period</span>
            <select value={period} onChange={(e) => setPeriod(e.target.value)}>
              {PERIODS.map((p) => (
                <option key={p.value} value={p.value}>
                  {p.label}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>Limit {limitPreview > 0 ? `· ৳ ${(limitPreview / 100).toFixed(0)}` : ""}</span>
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
            <span>Start date</span>
            <input type="date" value={startDate} onChange={(e) => setStartDate(e.target.value)} />
          </label>
          {needsEnd ? (
            <label className="field">
              <span>End date</span>
              <input type="date" value={endDate} onChange={(e) => setEndDate(e.target.value)} />
            </label>
          ) : (
            <div className="field">
              <span>End date</span>
              <div className="form-note" style={{ lineHeight: "30px" }}>
                Calculated automatically from the period.
              </div>
            </div>
          )}
        </div>

        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}
