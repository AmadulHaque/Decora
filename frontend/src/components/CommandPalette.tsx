import { useEffect, useMemo, useRef, useState } from "react";
import type { KeyboardEvent } from "react";
import type { I18n } from "../i18n";
import { api } from "../lib/api";
import { formatDate } from "../lib/money";
import type { AccountView, FinanceRoute, Transaction } from "../lib/types";
import { Icon, Spinner } from "./ui";

interface Item {
  key: string;
  group: string;
  label: string;
  meta?: string;
  icon: string;
  run: () => void;
}

const ROUTES: { route: FinanceRoute; label: string; icon: string }[] = [
  { route: "dashboard", label: "Dashboard", icon: "dashboard" },
  { route: "transactions", label: "Transactions", icon: "list" },
  { route: "accounts", label: "Accounts", icon: "wallet" },
  { route: "categories", label: "Categories", icon: "layers" },
  { route: "loans", label: "Given & taken", icon: "users" },
  { route: "budgets", label: "Budgets", icon: "chart" },
  { route: "reports", label: "Reports", icon: "chart" },
  { route: "tasks", label: "Tasks", icon: "check" },
];

export default function CommandPalette(props: {
  i18n: I18n;
  onClose: () => void;
  onNavigate: (route: FinanceRoute) => void;
  onOpenAccount: (id: string) => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const [query, setQuery] = useState("");
  const [accounts, setAccounts] = useState<AccountView[]>([]);
  const [transactions, setTransactions] = useState<Transaction[]>([]);
  const [loading, setLoading] = useState(false);
  const [cursor, setCursor] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    inputRef.current?.focus();
    api.getAccountViews(false).then(setAccounts).catch(() => setAccounts([]));
  }, []);

  useEffect(() => {
    const q = query.trim();
    if (!q) {
      setTransactions([]);
      return;
    }
    setLoading(true);
    const timer = window.setTimeout(() => {
      api
        .getTransactions({ search: q, limit: 12 })
        .then(setTransactions)
        .catch(() => setTransactions([]))
        .finally(() => setLoading(false));
    }, 180);
    return () => window.clearTimeout(timer);
  }, [query]);

  const accountsById = useMemo(() => {
    const map: Record<string, string> = {};
    for (const a of accounts) map[a.id] = a.name;
    return map;
  }, [accounts]);

  const items = useMemo(() => {
    const q = query.trim().toLowerCase();
    const out: Item[] = [];
    for (const r of ROUTES) {
      const label = t(`nav.${r.route}`);
      if (!q || label.toLowerCase().includes(q)) {
        out.push({
          key: `route-${r.route}`,
          group: "Go to",
          label,
          icon: r.icon,
          run: () => props.onNavigate(r.route),
        });
      }
    }
    for (const a of accounts) {
      if (q && !a.name.toLowerCase().includes(q)) continue;
      out.push({
        key: `acc-${a.id}`,
        group: "Accounts",
        label: a.name,
        meta: t(`accounts.type.${a.type}`),
        icon: "wallet",
        run: () => props.onOpenAccount(a.id),
      });
    }
    for (const tx of transactions) {
      out.push({
        key: `tx-${tx.id}`,
        group: "Transactions",
        label: tx.note || t(`transactions.${tx.kind}`),
        meta: `${formatDate(tx.date, bengaliNumerals)} · ${accountsById[tx.accountId] ?? ""}`,
        icon: "list",
        run: () => props.onOpenAccount(tx.accountId),
      });
    }
    return out;
  }, [query, accounts, transactions, accountsById, props, t, bengaliNumerals]);

  useEffect(() => setCursor(0), [query]);

  const grouped = useMemo(() => {
    const map = new Map<string, { item: Item; index: number }[]>();
    items.forEach((item, index) => {
      const list = map.get(item.group) ?? [];
      list.push({ item, index });
      map.set(item.group, list);
    });
    return [...map.entries()];
  }, [items]);

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === "Escape") {
      props.onClose();
      return;
    }
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setCursor((c) => Math.min(items.length - 1, c + 1));
    }
    if (e.key === "ArrowUp") {
      e.preventDefault();
      setCursor((c) => Math.max(0, c - 1));
    }
    if (e.key === "Enter") {
      e.preventDefault();
      const item = items[cursor];
      if (item) {
        item.run();
        props.onClose();
      }
    }
  }

  return (
    <div
      className="palette-overlay"
      role="presentation"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) props.onClose();
      }}
    >
      <div className="palette" role="dialog" aria-modal="true" aria-label="Search">
        <div className="palette-search">
          <Icon name="search" size={16} />
          <input
            ref={inputRef}
            placeholder="Search transactions, accounts…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={onKeyDown}
          />
          {loading && <Spinner size={13} />}
          <span className="kbd">Esc</span>
        </div>
        <div className="palette-results">
          {items.length === 0 ? (
            <div className="popover-empty">
              {query.trim() ? "No matches." : "Type to search, or pick a page."}
            </div>
          ) : (
            grouped.map(([group, list]) => (
              <div key={group}>
                <div className="palette-group">{group}</div>
                {list.map(({ item, index }) => (
                  <button
                    key={item.key}
                    className={`palette-item ${index === cursor ? "active" : ""}`}
                    onMouseEnter={() => setCursor(index)}
                    onClick={() => {
                      item.run();
                      props.onClose();
                    }}
                  >
                    <Icon name={item.icon} size={14} />
                    <span>{item.label}</span>
                    {item.meta && <span className="palette-meta">{item.meta}</span>}
                  </button>
                ))}
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  );
}
