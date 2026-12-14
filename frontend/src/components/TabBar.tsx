import { useEffect, useRef, useState } from "react";
import type { ShellTab } from "../lib/types";
import { Icon } from "./ui";

export interface NewTabItem {
  key: string;
  label: string;
  icon?: string;
  hint?: string;
  onSelect: () => void;
}

type Menu = "services" | "newtab" | null;

export default function TabBar(props: {
  tabs: ShellTab[];
  activeId: string;
  onSelect: (id: string) => void;
  onClose: (id: string) => void;
  newTabItems: NewTabItem[];
  onSettings: () => void;
  onUpdates: () => void;
  onUpgrade: () => void;
  onVoice: () => void;
  sidebarCollapsed: boolean;
  onToggleSidebar: () => void;
}) {
  const [menu, setMenu] = useState<Menu>(null);
  const [anchor, setAnchor] = useState<{ top: number; left: number } | null>(null);
  const actionsRef = useRef<HTMLDivElement | null>(null);
  const gridRef = useRef<HTMLButtonElement | null>(null);
  const plusRef = useRef<HTMLButtonElement | null>(null);
  const popoverRef = useRef<HTMLDivElement | null>(null);

  const isMac = /Mac|iPhone|iPad/.test(navigator.userAgent);
  const activeTab = props.tabs.find((tab) => tab.id === props.activeId);
  const homeActive = activeTab?.kind === "home";
  const activeIsServer = activeTab?.kind === "server";
  const serviceTabs = props.tabs.filter((tab) => tab.kind !== "home");

  useEffect(() => {
    if (!menu) return;
    function onDown(e: MouseEvent) {
      const target = e.target as Node;
      if (actionsRef.current?.contains(target)) return;
      if (gridRef.current?.contains(target)) return;
      if (plusRef.current?.contains(target)) return;
      if (popoverRef.current?.contains(target)) return;
      setMenu(null);
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setMenu(null);
    }
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [menu]);

  useEffect(() => {
    if (!menu) return;
    function close() {
      setMenu(null);
    }
    window.addEventListener("resize", close);
    window.addEventListener("scroll", close, true);
    return () => {
      window.removeEventListener("resize", close);
      window.removeEventListener("scroll", close, true);
    };
  }, [menu]);

  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      if (event.defaultPrevented || event.altKey || event.shiftKey) return;
      const isMacCombo = /Mac|iPhone|iPad/.test(navigator.userAgent);
      const combo = isMacCombo
        ? event.metaKey && !event.ctrlKey
        : event.ctrlKey && !event.metaKey;
      if (!combo || event.key.toLowerCase() !== "t") return;
      if ((document.activeElement as HTMLElement | null)?.closest(".terminal")) return;
      event.preventDefault();
      const rect = plusRef.current?.getBoundingClientRect();
      if (!rect) return;
      setAnchor({
        top: rect.bottom + 6,
        left: Math.max(8, Math.min(rect.left, window.innerWidth - 296)),
      });
      setMenu("newtab");
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  function toggleMenu(kind: Exclude<Menu, null>, el: HTMLElement | null) {
    if (menu === kind) {
      setMenu(null);
      return;
    }
    const rect = el?.getBoundingClientRect();
    if (!rect) return;
    setAnchor({
      top: rect.bottom + 6,
      left: Math.max(8, Math.min(rect.left, window.innerWidth - 296)),
    });
    setMenu(kind);
  }

  function selectItem(item: NewTabItem) {
    setMenu(null);
    item.onSelect();
  }

  return (
    <header className={`topbar ${isMac ? "is-macos" : ""}`}>
      <button
        ref={gridRef}
        className={`topbar-grid ${homeActive ? "active" : ""} ${menu === "services" ? "open" : ""}`}
        type="button"
        title="All services"
        aria-label="All services"
        aria-haspopup="menu"
        aria-expanded={menu === "services"}
        onClick={() => toggleMenu("services", gridRef.current)}
      >
        <Icon name="grid" size={17} />
      </button>

      <div className="tab-strip">
        <div className="tab-list" role="tablist" aria-label="Open tabs">
          {serviceTabs.map((tab) => (
            <button
              key={tab.id}
              className={`tab ${tab.id === props.activeId ? "active" : ""}`}
              role="tab"
              aria-selected={tab.id === props.activeId}
              title={tab.title}
              data-kind={tab.kind}
              data-local={tab.kind === "server" && tab.refId === "local" ? "true" : undefined}
              onClick={() => props.onSelect(tab.id)}
              onAuxClick={(e) => {
                if (e.button === 1) props.onClose(tab.id);
              }}
            >
              <Icon name={iconFor(tab)} size={14} />
              <span className="tab-label">{tab.title}</span>
              <span
                className="tab-close"
                role="button"
                tabIndex={-1}
                aria-label={`Close ${tab.title}`}
                title={`Close ${tab.title}`}
                onClick={(e) => {
                  e.stopPropagation();
                  props.onClose(tab.id);
                }}
              >
                <Icon name="close" size={12} />
              </span>
            </button>
          ))}
        </div>
        <button
          ref={plusRef}
          className={`tab-new ${menu === "newtab" ? "open" : ""}`}
          type="button"
          title="New tab"
          aria-label="New tab"
          aria-haspopup="menu"
          aria-expanded={menu === "newtab"}
          onClick={() => toggleMenu("newtab", plusRef.current)}
        >
          <Icon name="plus" size={16} />
        </button>
      </div>

      <div className="topbar-actions" ref={actionsRef}>
        <button
          className="topbar-icon-button"
          type="button"
          title={activeIsServer ? "Toggle sidebar" : "Open a server tab to toggle its sidebar"}
          aria-label="Toggle sidebar"
          aria-pressed={props.sidebarCollapsed}
          disabled={!activeIsServer}
          onClick={() => {
            setMenu(null);
            props.onToggleSidebar();
          }}
        >
          <Icon name="panel" size={17} />
        </button>
        <button
          className="topbar-icon-button"
          type="button"
          aria-label="Voice command"
          title="Voice command (⌘⇧V)"
          onClick={() => {
            setMenu(null);
            props.onVoice();
          }}
        >
          <Icon name="mic" size={17} />
        </button>
        <button
          className="topbar-icon-button"
          type="button"
          aria-label="Settings"
          title="Settings"
          onClick={() => {
            setMenu(null);
            props.onSettings();
          }}
        >
          <Icon name="gear" size={17} />
        </button>
        <button
          className="topbar-update"
          type="button"
          title="Open updates"
          onClick={() => {
            setMenu(null);
            props.onUpdates();
          }}
        >
          <Icon name="download" size={14} />
          <span>Update</span>
        </button>
        <button
          className="topbar-upgrade"
          type="button"
          title="Add more services"
          onClick={() => {
            setMenu(null);
            props.onUpgrade();
          }}
        >
          <Icon name="sparkle" size={14} />
          <span>Upgrade</span>
        </button>
      </div>

      {menu && anchor && (
        <div
          ref={popoverRef}
          className="popover topbar-popover"
          style={{ top: anchor.top, left: anchor.left }}
          role="menu"
        >
          <div className="popover-title">
            {menu === "services" ? "All services" : "New tab"}
          </div>
          {props.newTabItems.map((item) => (
            <button
              key={item.key}
              className="popover-item"
              type="button"
              role="menuitem"
              onClick={() => selectItem(item)}
            >
              <Icon name={item.icon ?? "layers"} size={14} />
              <span>{item.label}</span>
              {item.hint && <span className="palette-meta">{item.hint}</span>}
            </button>
          ))}
        </div>
      )}
    </header>
  );
}

function iconFor(tab: ShellTab): string {
  switch (tab.kind) {
    case "finance":
      return "wallet";
    case "server":
      return tab.refId === "local" ? "terminal" : "server";
    case "database":
      return "database";
    case "notes":
      return "notes";
    default:
      return "layers";
  }
}
