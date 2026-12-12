import type { I18n } from "../i18n";
import type { FinanceRoute, Transaction } from "../lib/types";
import { Icon } from "../components/ui";
import Dashboard from "./Dashboard";
import Transactions from "./Transactions";
import Trash from "./Trash";
import Accounts from "./Accounts";
import Categories from "./Categories";
import Loans from "./Loans";
import Budgets from "./Budgets";
import Bills from "./Bills";
import Goals from "./Goals";
import Reports from "./Reports";
import Tasks from "./Tasks";

const ITEMS: { id: FinanceRoute; icon: string }[] = [
  { id: "dashboard", icon: "dashboard" },
  { id: "transactions", icon: "list" },
  { id: "accounts", icon: "wallet" },
  { id: "categories", icon: "layers" },
  { id: "loans", icon: "users" },
  { id: "budgets", icon: "chart" },
  { id: "bills", icon: "receipt" },
  { id: "goals", icon: "target" },
  { id: "reports", icon: "chart" },
  { id: "trash", icon: "trash" },
];

export default function FinanceTab(props: {
  i18n: I18n;
  route: FinanceRoute;
  onRoute: (route: FinanceRoute) => void;
  refreshKey: number;
  accountId?: string;
  onClearAccount: () => void;
  onOpenAccount: (id: string) => void;
  onNewTransaction: (kind: "income" | "expense" | "transfer") => void;
  onEditTransaction: (tx: Transaction) => void;
  onChanged: () => void;
  onSettings: () => void;
}) {
  const { t } = props.i18n;

  return (
    <div className="finance-shell">
      <aside className="finance-sidebar">
        <div className="finance-sidebar-head">Finance</div>
        <nav className="sidebar-nav" aria-label="Finance">
          {ITEMS.map((item) => (
            <button
              key={item.id}
              type="button"
              className={`nav-item ${props.route === item.id ? "active" : ""}`}
              onClick={() => {
                if (item.id === "transactions") props.onClearAccount();
                props.onRoute(item.id);
              }}
            >
              <Icon name={item.icon} size={15} />
              <span>{t(`nav.${item.id}`)}</span>
            </button>
          ))}
        </nav>
        <div className="sidebar-spacer" />
        <div className="sidebar-foot">
          <button
            type="button"
            className={`nav-item ${props.route === "tasks" ? "active" : ""}`}
            onClick={() => props.onRoute("tasks")}
          >
            <Icon name="check" size={15} />
            <span>{t("nav.tasks")}</span>
          </button>
          <button type="button" className="nav-item" onClick={props.onSettings}>
            <Icon name="gear" size={15} />
            <span>{t("nav.settings")}</span>
          </button>
        </div>
      </aside>

      <div className="finance-main">
        <div className="scroll-page page-pad">
          <div className="page-narrow">
            {props.route === "dashboard" && (
              <Dashboard
                i18n={props.i18n}
                refreshKey={props.refreshKey}
                onEditTransaction={props.onEditTransaction}
                onChanged={props.onChanged}
                onNewTransaction={() => props.onNewTransaction("expense")}
                onNavigate={(route) => props.onRoute(route)}
                onOpenAccount={props.onOpenAccount}
              />
            )}
            {props.route === "transactions" && (
              <Transactions
                i18n={props.i18n}
                refreshKey={props.refreshKey}
                accountId={props.accountId}
                onClearAccount={props.onClearAccount}
                onNew={() => props.onNewTransaction("expense")}
                onEdit={props.onEditTransaction}
                onChanged={props.onChanged}
              />
            )}
            {props.route === "trash" && (
              <Trash i18n={props.i18n} refreshKey={props.refreshKey} onChanged={props.onChanged} />
            )}
            {props.route === "accounts" && (
              <Accounts
                i18n={props.i18n}
                refreshKey={props.refreshKey}
                onChanged={props.onChanged}
                onTransfer={() => props.onNewTransaction("transfer")}
                onOpenAccount={props.onOpenAccount}
              />
            )}
            {props.route === "categories" && (
              <Categories
                i18n={props.i18n}
                refreshKey={props.refreshKey}
                onChanged={props.onChanged}
              />
            )}
            {props.route === "loans" && (
              <Loans i18n={props.i18n} refreshKey={props.refreshKey} onChanged={props.onChanged} />
            )}
            {props.route === "budgets" && (
              <Budgets
                i18n={props.i18n}
                refreshKey={props.refreshKey}
                onChanged={props.onChanged}
              />
            )}
            {props.route === "bills" && (
              <Bills i18n={props.i18n} refreshKey={props.refreshKey} onChanged={props.onChanged} />
            )}
            {props.route === "goals" && (
              <Goals i18n={props.i18n} refreshKey={props.refreshKey} onChanged={props.onChanged} />
            )}
            {props.route === "reports" && (
              <Reports i18n={props.i18n} refreshKey={props.refreshKey} />
            )}
            {props.route === "tasks" && <Tasks i18n={props.i18n} refreshKey={props.refreshKey} />}
          </div>
        </div>
      </div>
    </div>
  );
}
