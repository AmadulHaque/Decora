import { useCallback, useEffect, useMemo, useState } from "react";
import { api } from "./lib/api";
import { makeI18n } from "./i18n";
import type {
  FinanceRoute,
  SettingsMap,
  ShellTab,
  TransactionKind,
} from "./lib/types";
import {
  applyTheme,
  cacheTheme,
  readCachedTheme,
  watchSystemTheme,
  type ThemeMode,
} from "./lib/theme";
import TabBar, { type NewTabItem } from "./components/TabBar";
import SettingsModal from "./components/SettingsModal";
import TransactionForm from "./components/TransactionForm";
import Home from "./pages/Home";
import FinanceTab from "./pages/FinanceTab";

const HOME_TAB: ShellTab = { id: "home", kind: "home", title: "Home" };

function newId(prefix: string): string {
  const rand =
    typeof crypto !== "undefined" && "randomUUID" in crypto
      ? crypto.randomUUID()
      : Math.random().toString(36).slice(2);
  return `${prefix}-${rand}`;
}

export default function App() {
  const [settings, setSettings] = useState<SettingsMap>({});
  const [version, setVersion] = useState("");
  const [themeMode, setThemeMode] = useState<ThemeMode>(() => readCachedTheme());
  const [tabs, setTabs] = useState<ShellTab[]>([HOME_TAB]);
  const [activeId, setActiveId] = useState("home");
  const [financeRoute, setFinanceRoute] = useState<FinanceRoute>("dashboard");
  const [accountFilter, setAccountFilter] = useState<string | undefined>();
  const [refreshKey, setRefreshKey] = useState(0);
  const [txKind, setTxKind] = useState<TransactionKind | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);

  const i18n = useMemo(() => makeI18n(settings), [settings]);
  const brandName = settings.brand_name || "daystack";
  const brandIcon = settings.brand_icon || undefined;

  useEffect(() => {
    applyTheme(readCachedTheme());
  }, []);

  useEffect(() => {
    api
      .getSettings()
      .then((s) => {
        setSettings(s);
        const mode: ThemeMode =
          s.theme === "light" || s.theme === "dark" || s.theme === "system"
            ? s.theme
            : "system";
        setThemeMode(mode);
        applyTheme(mode);
        cacheTheme(mode);
      })
      .catch(() => setSettings({}));
    api.getVersion().then(setVersion).catch(() => setVersion(""));
  }, []);

  useEffect(() => {
    if (themeMode !== "system") return;
    const stop = watchSystemTheme(() => applyTheme("system"));
    return stop;
  }, [themeMode]);

  useEffect(() => {
    document.title = brandName;
  }, [brandName]);

  const bump = useCallback(() => setRefreshKey((k) => k + 1), []);

  const changeSetting = useCallback(async (key: string, value: string) => {
    await api.setSetting(key, value);
    setSettings((prev) => ({ ...prev, [key]: value }));
  }, []);

  const changeTheme = useCallback(
    (mode: ThemeMode) => {
      setThemeMode(mode);
      cacheTheme(mode);
      applyTheme(mode);
      changeSetting("theme", mode).catch(() => undefined);
    },
    [changeSetting],
  );

  const focusOrOpen = useCallback(
    (kind: ShellTab["kind"], make: () => ShellTab) => {
      const existing = tabs.find((t) => t.kind === kind);
      if (existing) {
        setActiveId(existing.id);
        return;
      }
      const tab = make();
      setTabs((prev) => [...prev, tab]);
      setActiveId(tab.id);
    },
    [tabs],
  );

  const openFinance = useCallback(
    (route: FinanceRoute = "dashboard") => {
      setFinanceRoute(route);
      focusOrOpen("finance", () => ({ id: newId("finance"), kind: "finance", title: "Finance" }));
    },
    [focusOrOpen],
  );

  const closeTab = useCallback(
    (id: string) => {
      const tab = tabs.find((t) => t.id === id);
      if (!tab || tab.kind === "home") return;
      const idx = tabs.findIndex((t) => t.id === id);
      const next = tabs.filter((t) => t.id !== id);
      setTabs(next);
      if (activeId === id) {
        setActiveId((next[idx] ?? next[idx - 1] ?? HOME_TAB).id);
      }
    },
    [tabs, activeId],
  );

  const openAccount = useCallback((id: string) => {
    setAccountFilter(id);
    openFinance("transactions");
  }, [openFinance]);

  const activeTab = tabs.find((t) => t.id === activeId) ?? tabs[0] ?? HOME_TAB;

  const newTabHome = useCallback(() => {
    const tab: ShellTab = { ...HOME_TAB, id: newId("home") };
    setTabs((prev) => [...prev, tab]);
    setActiveId(tab.id);
  }, []);

  const newTabItems: NewTabItem[] = [
    { key: "home", label: "Home", icon: "home", onSelect: newTabHome },
    {
      key: "finance",
      label: "Finance",
      icon: "wallet",
      onSelect: () => openFinance("dashboard"),
    },
  ];

  return (
    <div className="app-shell">
      <TabBar
        tabs={tabs}
        activeId={activeTab.id}
        brandIcon={brandIcon}
        onSelect={setActiveId}
        onClose={closeTab}
        newTabItems={newTabItems}
        onSettings={() => setSettingsOpen(true)}
      />

      <div className="shell-body">
        {activeTab.kind === "home" && (
          <Home
            i18n={i18n}
            brandName={brandName}
            brandIcon={brandIcon}
            refreshKey={refreshKey}
            onOpenFinance={openFinance}
            onNewTransaction={() => setTxKind("expense")}
          />
        )}
        {activeTab.kind === "finance" && (
          <FinanceTab
            i18n={i18n}
            route={financeRoute}
            onRoute={setFinanceRoute}
            refreshKey={refreshKey}
            accountId={accountFilter}
            onClearAccount={() => setAccountFilter(undefined)}
            onOpenAccount={openAccount}
            onNewTransaction={(kind) => setTxKind(kind)}
            onChanged={bump}
            onSettings={() => setSettingsOpen(true)}
          />
        )}
        {activeTab.kind !== "home" && activeTab.kind !== "finance" && (
          <div className="scroll-page page-pad">
            <div className="empty-state">
              <p className="empty-state-title">This tab type is not available yet.</p>
            </div>
          </div>
        )}
      </div>

      {settingsOpen && (
        <SettingsModal
          i18n={i18n}
          settings={settings}
          themeMode={themeMode}
          version={version}
          onChange={changeSetting}
          onThemeChange={changeTheme}
          onClose={() => setSettingsOpen(false)}
        />
      )}

      {txKind && (
        <TransactionForm
          initialKind={txKind}
          i18n={i18n}
          onClose={() => setTxKind(null)}
          onSaved={() => {
            setTxKind(null);
            bump();
          }}
        />
      )}
    </div>
  );
}
