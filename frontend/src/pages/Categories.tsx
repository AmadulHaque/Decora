import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import type { Category, CategoryKind } from "../lib/types";
import { toast } from "../lib/toast";
import {
  EmptyState,
  Icon,
  Modal,
  SkeletonRows,
  Spinner,
  useAnimatedClose,
} from "../components/ui";
import ConfirmDialog from "../components/ConfirmDialog";

const KINDS: CategoryKind[] = ["expense", "income", "transfer"];
const COLORS = ["#64748b", "#16a34a", "#0284c7", "#7c3aed", "#ea580c", "#ca8a04", "#db2777"];

function countText(template: string, count: number): string {
  return template.replace("{count}", String(count));
}

export default function Categories(props: {
  i18n: I18n;
  refreshKey: number;
  onChanged: () => void;
}) {
  const { t } = props.i18n;
  const [categories, setCategories] = useState<Category[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [filter, setFilter] = useState<"all" | CategoryKind>("all");
  const [formOpen, setFormOpen] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<Category | null>(null);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    api
      .getCategories("")
      .then((list) => {
        if (!alive) return;
        setCategories(list);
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

  const visible = categories.filter((category) => filter === "all" || category.kind === filter);
  const groups = (filter === "all" ? KINDS : [filter]).filter((kind) =>
    visible.some((category) => category.kind === kind),
  );

  async function remove(category: Category) {
    await api.deleteCategory(category.id);
    setCategories((prev) => prev.filter((item) => item.id !== category.id));
    toast(t("categories.deleted"));
    props.onChanged();
  }

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("nav.categories")}</h1>
          <p className="page-subtitle">{t("categories.subtitle")}</p>
        </div>
        <div className="page-actions">
          <button className="btn primary" onClick={() => setFormOpen(true)}>
            <Icon name="plus" size={14} /> {t("categories.new")}
          </button>
        </div>
      </header>

      <div className="category-filter-row">
        <div className="segmented" role="group" aria-label={t("categories.filter")}>
          <button className={filter === "all" ? "active" : ""} onClick={() => setFilter("all")}>
            {t("categories.all")}
          </button>
          {KINDS.map((kind) => (
            <button
              key={kind}
              className={filter === kind ? "active" : ""}
              onClick={() => setFilter(kind)}
            >
              {t(`categories.kind.${kind}`)}
            </button>
          ))}
        </div>
      </div>

      {error && (
        <div className="form-error" style={{ marginBottom: 16 }}>
          {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
        </div>
      )}

      {loading && categories.length === 0 ? (
        <div className="card">
          <SkeletonRows rows={4} />
        </div>
      ) : visible.length === 0 ? (
        <EmptyState
          title={t("categories.empty")}
          hint={t("categories.emptyHint")}
          mark={<Icon name="layers" size={20} />}
          action={
            <button className="btn primary" onClick={() => setFormOpen(true)}>
              {t("categories.new")}
            </button>
          }
        />
      ) : (
        groups.map((kind) => {
          const items = visible.filter((category) => category.kind === kind);
          return (
            <section className="category-group" key={kind}>
              <div className="category-group-head">
                <h2 className="panel-title" style={{ margin: 0 }}>
                  {t(`categories.kind.${kind}`)}
                </h2>
                <span className="badge">{items.length}</span>
              </div>
              <div className="card flush">
                {items.map((category) => (
                  <div className="category-list-row" key={category.id}>
                    <span
                      className="category-list-swatch"
                      style={{ background: category.color }}
                      aria-hidden="true"
                    />
                    <div className="category-list-main">
                      <div className="row-title">{category.name}</div>
                      <div className="row-meta">
                        {countText(
                          t(
                            category.transactionCount === 1
                              ? "categories.transactionOne"
                              : "categories.transactions",
                          ),
                          category.transactionCount,
                        )}
                        {category.budgetCount > 0 &&
                          ` · ${countText(
                            t(
                              category.budgetCount === 1
                                ? "categories.usage.budgetOne"
                                : "categories.usage.budget",
                            ),
                            category.budgetCount,
                          )}`}
                        {category.billCount > 0 &&
                          ` · ${countText(
                            t(
                              category.billCount === 1
                                ? "categories.usage.billOne"
                                : "categories.usage.bill",
                            ),
                            category.billCount,
                          )}`}
                      </div>
                    </div>
                    <div className="category-list-side">
                      {!category.canDelete && category.deleteBlockedReason && (
                        <span className="category-reason" title={category.deleteBlockedReason}>
                          {category.deleteBlockedReason}
                        </span>
                      )}
                      <button
                        className="icon-button small danger"
                        title={category.canDelete ? t("common.delete") : category.deleteBlockedReason}
                        aria-label={`${t("common.delete")} ${category.name}`}
                        disabled={!category.canDelete}
                        onClick={() => setPendingDelete(category)}
                      >
                        <Icon name="trash" size={15} />
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </section>
          );
        })
      )}

      {formOpen && (
        <CategoryForm
          i18n={props.i18n}
          onClose={() => setFormOpen(false)}
          onSaved={() => {
            setFormOpen(false);
            props.onChanged();
          }}
        />
      )}

      {pendingDelete && (
        <ConfirmDialog
          title={t("categories.deleteTitle")}
          message={
            <>
              <p>
                Delete <strong>{pendingDelete.name}</strong>?
              </p>
              <p className="text-muted text-small">{t("categories.deleteBody")}</p>
            </>
          }
          confirmLabel={t("common.delete")}
          danger
          onConfirm={() => remove(pendingDelete)}
          onClose={() => setPendingDelete(null)}
        />
      )}
    </>
  );
}

function CategoryForm(props: { i18n: I18n; onClose: () => void; onSaved: () => void }) {
  const { t } = props.i18n;
  const { closing, close } = useAnimatedClose(props.onClose);
  const [name, setName] = useState("");
  const [kind, setKind] = useState<CategoryKind>("expense");
  const [color, setColor] = useState(COLORS[0]);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!name.trim()) {
      setError(t("categories.nameRequired"));
      return;
    }
    setSaving(true);
    try {
      await api.createCategory({ name: name.trim(), kind, icon: "", color });
      toast(t("categories.created"));
      close(props.onSaved);
    } catch (err) {
      setError(errorMessage(err));
      setSaving(false);
    }
  }

  return (
    <Modal
      title={t("categories.new")}
      onClose={close}
      closing={closing}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={() => close()}>
            {t("common.cancel")}
          </button>
          <button className="btn primary" type="submit" form="category-form" disabled={saving}>
            {saving && <Spinner size={13} />}
            {saving ? t("common.saving") : t("common.create")}
          </button>
        </>
      }
    >
      <form id="category-form" className="form-grid" onSubmit={submit}>
        <label className="field">
          <span>{t("categories.name")}</span>
          <input
            autoFocus
            value={name}
            placeholder={t("categories.namePlaceholder")}
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        <div className="form-row">
          <label className="field">
            <span>{t("categories.kind")}</span>
            <select value={kind} onChange={(e) => setKind(e.target.value as CategoryKind)}>
              {KINDS.map((value) => (
                <option key={value} value={value}>
                  {t(`categories.kind.${value}`)}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>{t("categories.color")}</span>
            <span className="category-color-row">
              <input type="color" value={color} onChange={(e) => setColor(e.target.value)} />
              <span className="mono text-small text-faint">{color}</span>
            </span>
          </label>
        </div>
        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}
