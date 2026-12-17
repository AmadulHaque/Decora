import { useCallback, useEffect, useMemo, useState } from "react";
import { api } from "./lib/api";
import { makeI18n } from "./i18n";
import type {
  DatabaseRecord,
  FinanceRoute,
  NoteMeta,
  ServerRecord,
  SettingsMap,
  ShellTab,
  Transaction,
  TransactionKind,
  TransactionPreset,
} from "./lib/types";
import {
  applyTheme,
  cacheTheme,
  readCachedTheme,
  watchSystemTheme,
  type ThemeMode,
} from "./lib/theme";
import TabBar, { type NewTabItem } from "./components/TabBar";
import SettingsModal, { type SettingsSection } from "./components/SettingsModal";
import TransactionForm from "./components/TransactionForm";
import { Modal } from "./components/ui";
import ToastHost from "./components/ToastHost";
import RecoveryOverlay from "./components/RecoveryOverlay";
import { applyBrand, onConfirmQuit } from "./lib/brand";
import {
  ALL_SERVICES,
  parseEnabledServices,
  serializeEnabledServices,
  serviceForTab,
  tabIsEnabled,
  type ServiceId,
} from "./lib/services";
import { toast } from "./lib/toast";
import { HOME_TAB, normalizeTabs, sameTabs } from "./lib/tabs";
import Home from "./pages/Home";
import FinanceTab from "./pages/FinanceTab";
import ServerTab from "./pages/ServerTab";
import DatabaseTab from "./pages/DatabaseTab";
import DomainsTab from "./pages/DomainsTab";
import BackupsTab from "./pages/BackupsTab";
import NotesTab from "./pages/NotesTab";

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
  const [tabs, setTabs] = useState<ShellTab[]>(() => normalizeTabs([HOME_TAB]));
  const [activeId, setActiveId] = useState("home");
  const [financeRoute, setFinanceRoute] = useState<FinanceRoute>("dashboard");
  const [accountFilter, setAccountFilter] = useState<string | undefined>();
  const [transactionPreset, setTransactionPreset] = useState<TransactionPreset | null>(null);
  const [refreshKey, setRefreshKey] = useState(0);
  const [txKind, setTxKind] = useState<TransactionKind | null>(null);
  const [editingTx, setEditingTx] = useState<Transaction | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [settingsSection, setSettingsSection] = useState<SettingsSection>("general");
  const [confirmQuitOpen, setConfirmQuitOpen] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);

  const [servers, setServers] = useState<ServerRecord[]>([]);
  const [databases, setDatabases] = useState<DatabaseRecord[]>([]);
  const [notes, setNotes] = useState<NoteMeta[]>([]);
  const [notesSelectedId, setNotesSelectedId] = useState<string | undefined>();
  const [domainsSelectedId, setDomainsSelectedId] = useState<string | undefined>();

  const i18n = useMemo(() => makeI18n(settings), [settings]);
  const brandName = settings.brand_name || "Decora";
  const brandIcon = settings.brand_icon || undefined;
  const enabledServices = useMemo(
    () => parseEnabledServices(settings.enabled_services),
    [settings.enabled_services],
  );
  const enabledSet = useMemo(() => new Set(enabledServices), [enabledServices]);

  // Home is a singleton: if any restore path brings duplicates, collapse them.
  useEffect(() => {
    const normalized = normalizeTabs(tabs);
    if (!sameTabs(normalized, tabs)) setTabs(normalized);
  }, [tabs]);

  // If the active tab was a duplicate Home that got collapsed, fall back to
  // the surviving Home rather than whichever tab happens to be first.
  useEffect(() => {
    if (tabs.some((tab) => tab.id === activeId)) return;
    const home = tabs.find((tab) => tab.kind === "home");
    setActiveId((home ?? tabs[0] ?? HOME_TAB).id);
  }, [tabs, activeId]);

  // Disabling a service closes its tabs immediately; re-enabling restores its
  // Home section and entry points without a restart.
  useEffect(() => {
    setTabs((prev) => {
      const next = normalizeTabs(prev.filter((tab) => tabIsEnabled(tab, enabledServices)));
      return sameTabs(next, prev) ? prev : next;
    });
  }, [enabledServices]);

  useEffect(() => {
    const current = tabs.find((tab) => tab.id === activeId);
    const service = current ? serviceForTab(current.kind) : null;
    if (service && !enabledSet.has(service)) setActiveId("home");
  }, [tabs, activeId, enabledSet]);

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

  // Load service lists and prune tabs whose saved object was deleted.
  useEffect(() => {
    Promise.all([api.getServers(), api.getDatabases(), api.getNotes()])
      .then(([serverList, databaseList, noteList]) => {
        setServers(serverList);
        setDatabases(databaseList);
        setNotes(noteList);
        setTabs((prev) =>
          normalizeTabs(
            prev
              .filter((tab) => {
                if (tab.kind === "server") {
                  return tab.refId === "local" || serverList.some((s) => s.id === tab.refId);
                }
                if (tab.kind === "database") {
                  return databaseList.some((d) => d.id === tab.refId);
                }
                return true;
              })
              .map((tab) => {
                if (tab.kind === "server" && tab.refId !== "local") {
                  const server = serverList.find((s) => s.id === tab.refId);
                  return server ? { ...tab, title: server.name } : tab;
                }
                if (tab.kind === "database") {
                  const db = databaseList.find((d) => d.id === tab.refId);
                  return db ? { ...tab, title: db.name } : tab;
                }
                return tab;
              }),
          ),
        );

        const current = tabs.find((t) => t.id === activeId);
        if (current) {
          const missingServer =
            current.kind === "server" &&
            current.refId !== "local" &&
            !serverList.some((s) => s.id === current.refId);
          const missingDatabase =
            current.kind === "database" && !databaseList.some((d) => d.id === current.refId);
          if (missingServer || missingDatabase) setActiveId("home");
        }
      })
      .catch(() => {
        setServers([]);
        setDatabases([]);
        setNotes([]);
      });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [refreshKey]);

  useEffect(() => {
    if (themeMode !== "system") return;
    const stop = watchSystemTheme(() => applyTheme("system"));
    return stop;
  }, [themeMode]);

  useEffect(() => {
    applyBrand(brandName, brandIcon);
  }, [brandName, brandIcon]);

  const closableTabCount = tabs.filter((tab) => tab.kind !== "home").length;

  useEffect(() => {
    api.setOpenTabCount(closableTabCount).catch(() => undefined);
  }, [closableTabCount]);

  useEffect(() => onConfirmQuit(() => setConfirmQuitOpen(true)), []);

  const bump = useCallback(() => setRefreshKey((k) => k + 1), []);

  const openNewTransaction = useCallback((kind: TransactionKind) => {
    setEditingTx(null);
    setTxKind(kind);
  }, []);

  const openEditTransaction = useCallback((tx: Transaction) => {
    setEditingTx(tx);
    setTxKind(tx.kind);
  }, []);

  const closeTransactionForm = useCallback(() => {
    setTxKind(null);
    setEditingTx(null);
  }, []);

  const resetToHome = useCallback(() => {
    setTabs([HOME_TAB]);
    setActiveId("home");
    setFinanceRoute("dashboard");
    setAccountFilter(undefined);
    setTransactionPreset(null);
    setTxKind(null);
    setEditingTx(null);
    setSettingsOpen(false);
    setConfirmQuitOpen(false);
  }, []);

  const changeSetting = useCallback(async (key: string, value: string) => {
    await api.setSetting(key, value);
    setSettings((prev) => ({ ...prev, [key]: value }));
  }, []);

  const changeServices = useCallback(
    async (next: ServiceId[]) => {
      const ordered = ALL_SERVICES.filter((id) => next.includes(id));
      if (ordered.length === 0) {
        toast("At least one service must stay enabled.", { tone: "error" });
        return;
      }
      await changeSetting("enabled_services", serializeEnabledServices(ordered));
    },
    [changeSetting],
  );

  const openSettings = useCallback((section: SettingsSection = "general") => {
    setSettingsSection(section);
    setSettingsOpen(true);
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

  const openServiceTab = useCallback(
    (kind: ShellTab["kind"], refId: string | undefined, title: string) => {
      const service = kind === "server" ? "servers" : kind === "database" ? "databases" : null;
      if (service && !enabledSet.has(service)) return;
      const existing = tabs.find(
        (t) => t.kind === kind && (t.refId ?? "") === (refId ?? ""),
      );
      if (existing) {
        setActiveId(existing.id);
        return;
      }
      const tab: ShellTab = { id: newId(kind), kind, refId, title };
      setTabs((prev) => normalizeTabs([...prev, tab]));
      setActiveId(tab.id);
    },
    [tabs, enabledSet],
  );

  const openFinance = useCallback(
    (route: FinanceRoute = "dashboard") => {
      if (!enabledSet.has("finance")) return;
      setFinanceRoute(route);
      const existing = tabs.find((t) => t.kind === "finance");
      if (existing) {
        setActiveId(existing.id);
        return;
      }
      const tab: ShellTab = { id: newId("finance"), kind: "finance", title: "Finance" };
      setTabs((prev) => normalizeTabs([...prev, tab]));
      setActiveId(tab.id);
    },
    [tabs, enabledSet],
  );

  const openNotes = useCallback(
    (noteId?: string) => {
      if (!enabledSet.has("notes")) return;
      const existing = tabs.find((t) => t.kind === "notes");
      if (existing) {
        if (noteId) setNotesSelectedId(noteId);
        setActiveId(existing.id);
        return;
      }
      setNotesSelectedId(noteId);
      const tab: ShellTab = { id: newId("notes"), kind: "notes", title: "Notes" };
      setTabs((prev) => normalizeTabs([...prev, tab]));
      setActiveId(tab.id);
    },
    [tabs, enabledSet],
  );

  const openDomains = useCallback(
    (domainId?: string) => {
      if (!enabledSet.has("domains")) return;
      setDomainsSelectedId(domainId);
      const existing = tabs.find((t) => t.kind === "domains");
      if (existing) {
        setActiveId(existing.id);
        return;
      }
      const tab: ShellTab = { id: newId("domains"), kind: "domains", title: "Domains" };
      setTabs((prev) => normalizeTabs([...prev, tab]));
      setActiveId(tab.id);
    },
    [tabs, enabledSet],
  );

  const openBackups = useCallback(() => {
    if (!enabledSet.has("backups")) return;
    const existing = tabs.find((t) => t.kind === "backups");
    if (existing) {
      setActiveId(existing.id);
      return;
    }
    const tab: ShellTab = { id: newId("backups"), kind: "backups", title: "Backups" };
    setTabs((prev) => normalizeTabs([...prev, tab]));
    setActiveId(tab.id);
  }, [tabs, enabledSet]);

  const closeTab = useCallback(
    (id: string) => {
      const tab = tabs.find((t) => t.id === id);
      if (!tab || tab.kind === "home") return;
      const idx = tabs.findIndex((t) => t.id === id);
      const next = normalizeTabs(tabs.filter((t) => t.id !== id));
      setTabs(next);
      if (activeId === id) {
        setActiveId((next[idx] ?? next[idx - 1] ?? HOME_TAB).id);
      }
    },
    [tabs, activeId],
  );

  const openAccount = useCallback(
    (id: string) => {
      setAccountFilter(id);
      openFinance("transactions");
    },
    [openFinance],
  );

  const openTransactions = useCallback(
    (preset: Omit<TransactionPreset, "nonce">) => {
      setTransactionPreset({ ...preset, nonce: Date.now() });
      setAccountFilter(preset.accountId);
      openFinance("transactions");
    },
    [openFinance],
  );

  const focusHome = useCallback(() => {
    const normalized = normalizeTabs(tabs);
    const home = normalized.find((tab) => tab.kind === "home") ?? HOME_TAB;
    if (!sameTabs(normalized, tabs)) setTabs(normalized);
    setActiveId(home.id);
  }, [tabs]);

  const newTabItems: NewTabItem[] = [
    { key: "home", label: "Home", icon: "home", onSelect: focusHome },
  ];
  if (enabledSet.has("finance")) {
    newTabItems.push({
      key: "finance",
      label: "Finance",
      icon: "wallet",
      onSelect: () => openFinance("dashboard"),
    });
  }
  if (enabledSet.has("notes")) {
    newTabItems.push({
      key: "notes",
      label: "Notes",
      icon: "notes",
      onSelect: () => openNotes(),
    });
  }
  if (enabledSet.has("domains")) {
    newTabItems.push({
      key: "domains",
      label: "Domains",
      icon: "globe",
      onSelect: () => openDomains(),
    });
  }
  if (enabledSet.has("backups")) {
    newTabItems.push({
      key: "backups",
      label: "Backups",
      icon: "shield",
      onSelect: () => openBackups(),
    });
  }
  if (enabledSet.has("servers")) {
    newTabItems.push({
      key: "local",
      label: "Local terminal",
      icon: "terminal",
      onSelect: () => openServiceTab("server", "local", "Local terminal"),
    });
    for (const server of servers) {
      newTabItems.push({
        key: `server-${server.id}`,
        label: server.name,
        icon: "server",
        hint: server.host,
        onSelect: () => openServiceTab("server", server.id, server.name),
      });
    }
  }
  if (enabledSet.has("databases")) {
    for (const database of databases) {
      newTabItems.push({
        key: `database-${database.id}`,
        label: database.name,
        icon: "database",
        hint: database.engine,
        onSelect: () => openServiceTab("database", database.id, database.name),
      });
    }
  }

  const activeTab = tabs.find((t) => t.id === activeId) ?? tabs[0] ?? HOME_TAB;
  const activeDatabase =
    activeTab.kind === "database" ? databases.find((d) => d.id === activeTab.refId) : undefined;

  return (
    <div className="app-shell">
      <TabBar
        tabs={tabs}
        activeId={activeTab.id}
        onSelect={setActiveId}
        onClose={closeTab}
        newTabItems={newTabItems}
        onHome={focusHome}
        onSettings={() => openSettings("general")}
        onUpdates={() => openSettings("updates")}
        sidebarCollapsed={sidebarCollapsed}
        onToggleSidebar={() => setSidebarCollapsed((value) => !value)}
      />

      <div className="shell-body">
        {activeTab.kind === "home" && (
          <Home
            i18n={i18n}
            brandName={brandName}
            brandIcon={brandIcon}
            refreshKey={refreshKey}
            servers={servers}
            databases={databases}
            notes={notes}
            onOpenFinance={openFinance}
            onNewTransaction={() => openNewTransaction("expense")}
            onOpenServer={(server) => openServiceTab("server", server.id, server.name)}
            onOpenLocal={() => openServiceTab("server", "local", "Local terminal")}
            onOpenDatabase={(db) => openServiceTab("database", db.id, db.name)}
            onOpenNotes={openNotes}
            onOpenDomains={openDomains}
            onOpenBackups={openBackups}
            onDataChanged={bump}
            enabledServices={enabledServices}
            onOpenSettings={() => openSettings("services")}
          />
        )}
        {activeTab.kind === "finance" && (
          <FinanceTab
            i18n={i18n}
            route={financeRoute}
            onRoute={setFinanceRoute}
            refreshKey={refreshKey}
            accountId={accountFilter}
            transactionPreset={transactionPreset}
            onTransactionPresetConsumed={() => setTransactionPreset(null)}
            onClearAccount={() => setAccountFilter(undefined)}
            onOpenAccount={openAccount}
            onOpenTransactions={openTransactions}
            onNewTransaction={(kind) => openNewTransaction(kind)}
            onEditTransaction={openEditTransaction}
            onChanged={bump}
            onSettings={() => openSettings("general")}
          />
        )}
        {tabs
          .filter((tab) => tab.kind === "server")
          .map((tab) => {
            const server =
              tab.refId !== "local" ? servers.find((s) => s.id === tab.refId) : undefined;
            return (
              <div
                key={tab.id}
                className={`tab-host ${tab.id === activeTab.id ? "" : "is-hidden"}`}
              >
                <ServerTab server={server} sidebarCollapsed={sidebarCollapsed} />
              </div>
            );
          })}
        {activeTab.kind === "database" && activeDatabase && (
          <DatabaseTab database={activeDatabase} />
        )}
        {activeTab.kind === "notes" && (
          <NotesTab
            i18n={i18n}
            refreshKey={refreshKey}
            notes={notes}
            selectedId={notesSelectedId}
            onSelect={setNotesSelectedId}
            onDataChanged={bump}
          />
        )}
        {activeTab.kind === "domains" && (
          <DomainsTab
            refreshKey={refreshKey}
            servers={servers}
            selectedId={domainsSelectedId}
            onSelect={setDomainsSelectedId}
            onDataChanged={bump}
          />
        )}
        {activeTab.kind === "backups" && (
          <BackupsTab
            refreshKey={refreshKey}
            settings={settings}
            servers={servers}
            databases={databases}
            onDataChanged={bump}
          />
        )}
      </div>

      {settingsOpen && (
        <SettingsModal
          i18n={i18n}
          settings={settings}
          themeMode={themeMode}
          version={version}
          initialSection={settingsSection}
          enabledServices={enabledServices}
          onServicesChange={changeServices}
          onChange={changeSetting}
          onThemeChange={changeTheme}
          onClose={() => setSettingsOpen(false)}
        />
      )}

      {(txKind || editingTx) && (
        <TransactionForm
          initialKind={txKind ?? editingTx?.kind ?? "expense"}
          initial={editingTx ?? undefined}
          i18n={i18n}
          onClose={closeTransactionForm}
          onSaved={() => {
            closeTransactionForm();
            bump();
          }}
        />
      )}

      {confirmQuitOpen && (
        <Modal
          title={`Quit ${brandName}?`}
          onClose={() => setConfirmQuitOpen(false)}
          footer={
            <>
              <button className="btn secondary" onClick={() => setConfirmQuitOpen(false)}>
                Keep working
              </button>
              <button
                className="btn primary"
                onClick={() => {
                  api.quitApp().catch(() => undefined);
                }}
              >
                Quit anyway
              </button>
            </>
          }
        >
          <p className="text-muted">
            You have {closableTabCount} open {closableTabCount === 1 ? "tab" : "tabs"}. Quitting
            now closes them; your saved data is unaffected.
          </p>
        </Modal>
      )}

      <ToastHost />
      <RecoveryOverlay onGoHome={resetToHome} />
    </div>
  );
}
