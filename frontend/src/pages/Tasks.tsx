import { useEffect, useMemo, useState } from "react";
import type { FormEvent } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import type { Task } from "../lib/types";
import { EmptyState, Icon, SkeletonRows } from "../components/ui";

export default function Tasks(props: { i18n: I18n; refreshKey: number }) {
  const { t } = props.i18n;
  const [tasks, setTasks] = useState<Task[]>([]);
  const [title, setTitle] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let alive = true;
    api
      .getTasks()
      .then((list) => {
        if (alive) setTasks(list);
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

  const open = useMemo(() => tasks.filter((task) => !task.done), [tasks]);
  const done = useMemo(() => tasks.filter((task) => task.done), [tasks]);

  async function add(e: FormEvent) {
    e.preventDefault();
    if (!title.trim()) return;
    setSaving(true);
    try {
      const task = await api.createTask(title.trim());
      setTasks((prev) => [...prev, task]);
      setTitle("");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  async function toggle(task: Task) {
    try {
      await api.setTaskDone(task.id, !task.done);
      setTasks((prev) => prev.map((t) => (t.id === task.id ? { ...t, done: !t.done } : t)));
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  async function remove(task: Task) {
    try {
      await api.deleteTask(task.id);
      setTasks((prev) => prev.filter((t) => t.id !== task.id));
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t("nav.tasks")}</h1>
          <p className="page-subtitle">Small money chores, kept next to the ledger.</p>
        </div>
      </header>

      {error && (
        <div className="form-error" style={{ marginBottom: 16 }}>
          {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
        </div>
      )}

      <form className="task-add" onSubmit={add}>
        <Icon name="plus" size={14} />
        <input
          placeholder="Add a task — pay electricity bill…"
          value={title}
          onChange={(e) => setTitle(e.target.value)}
        />
        <button className="btn primary small" type="submit" disabled={saving || !title.trim()}>
          Add
        </button>
      </form>

      {loading ? (
        <div className="card">
          <SkeletonRows rows={4} />
        </div>
      ) : tasks.length === 0 ? (
        <EmptyState
          title="No tasks yet"
          hint="Add a small reminder for bills, transfers or anything you need to finish."
          mark={<Icon name="check" size={20} />}
        />
      ) : (
        <>
          <div className="task-list">
            {open.map((task) => (
              <TaskRow key={task.id} task={task} onToggle={toggle} onDelete={remove} />
            ))}
          </div>
          {done.length > 0 && (
            <>
              <div className="date-group-title" style={{ marginTop: 20 }}>
                Completed
              </div>
              <div className="task-list">
                {done.map((task) => (
                  <TaskRow key={task.id} task={task} onToggle={toggle} onDelete={remove} />
                ))}
              </div>
            </>
          )}
        </>
      )}
    </>
  );
}

function TaskRow(props: {
  task: Task;
  onToggle: (task: Task) => void;
  onDelete: (task: Task) => void;
}) {
  return (
    <div className={`task-row ${props.task.done ? "done" : ""}`}>
      <button
        className="task-check"
        aria-label={props.task.done ? "Mark as not done" : "Mark as done"}
        onClick={() => props.onToggle(props.task)}
      >
        {props.task.done ? <Icon name="check" size={12} /> : null}
      </button>
      <span className="task-title">{props.task.title}</span>
      <button className="icon-button small" title="Delete task" onClick={() => props.onDelete(props.task)}>
        <Icon name="trash" size={14} />
      </button>
    </div>
  );
}
