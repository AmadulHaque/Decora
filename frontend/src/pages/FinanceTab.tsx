import type { I18n } from "../i18n";
import type { FinanceRoute } from "../lib/types";
import { Icon } from "../components/ui";
import Dashboard from "./Dashboard";
import Transactions from "./Transactions";
import Accounts from "./Accounts";
import Loans from "./Loans";
import Budgets from "./Budgets";
import Reports from "./Reports";
import Tasks from "./Tasks";

const ITEMS: { id: FinanceRoute; icon: string }[] = [
  { id: "dashboard", icon: "dashboard" },
  { id: "transactions", icon: "list" },
  { id: "accounts", icon: "wallet" },
  { id: "loans", icon: "users" },
  { id: "budgets", icon: "chart" },
  { id: "reports", icon: "chart" },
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
                key={`d-${props.refreshKey}`}
                i18n={props.i18n}
                onNewTransaction={() => props.onNewTransaction("expense")}
                onNavigate={(route) => props.onRoute(route)}
                onOpenAccount={props.onOpenAccount}
              />
            )}
            {props.route === "transactions" && (
              <Transactions
                key={`t-${props.refreshKey}-${props.accountId ?? "all"}`}
                i18n={props.i18n}
                accountId={props.accountId}
                onClearAccount={props.onClearAccount}
                onNew={() => props.onNewTransaction("expense")}
              />
            )}
            {props.route === "accounts" && (
              <Accounts
                key={`a-${props.refreshKey}`}
                i18n={props.i18n}
                onChanged={props.onChanged}
                onTransfer={() => props.onNewTransaction("transfer")}
                onOpenAccount={props.onOpenAccount}
              />
            )}
            {props.route === "loans" && <Loans key={`l-${props.refreshKey}`} i18n={props.i18n} />}
            {props.route === "budgets" && (
              <Budgets key={`b-${props.refreshKey}`} i18n={props.i18n} />
            )}
            {props.route === "reports" && (
              <Reports key={`r-${props.refreshKey}`} i18n={props.i18n} />
            )}
            {props.route === "tasks" && <Tasks key={`k-${props.refreshKey}`} i18n={props.i18n} />}
          </div>
        </div>
      </div>
    </div>
  );
}
