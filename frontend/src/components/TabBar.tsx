import { useEffect, useRef, useState } from "react";
import type { ShellTab } from "../lib/types";
import { Icon } from "./ui";
import SavedIndicator from "./SavedIndicator";

export interface NewTabItem {
  key: string;
  label: string;
  icon?: string;
  hint?: string;
  onSelect: () => void;
}

export default function TabBar(props: {
  tabs: ShellTab[];
  activeId: string;
  brandIcon?: string;
  onSelect: (id: string) => void;
  onClose: (id: string) => void;
  newTabItems: NewTabItem[];
  onSettings: () => void;
}) {
  const [menuOpen, setMenuOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!menuOpen) return;
    function onDown(e: MouseEvent) {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setMenuOpen(false);
      }
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setMenuOpen(false);
    }
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [menuOpen]);

  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      if (event.defaultPrevented || event.altKey || event.shiftKey) return;
      const isMac = /Mac|iPhone|iPad/.test(navigator.userAgent);
      const combo = isMac
        ? event.metaKey && !event.ctrlKey
        : event.ctrlKey && !event.metaKey;
      if (!combo || event.key.toLowerCase() !== "t") return;
      if ((document.activeElement as HTMLElement | null)?.closest(".terminal")) return;
      event.preventDefault();
      setMenuOpen(true);
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  return (
    <header className="topbar">
      <div className="topbar-brand" aria-hidden="true">
        <span className="brand-mark">
          {props.brandIcon ? <img src={props.brandIcon} alt="" /> : <Icon name="layers" size={13} />}
        </span>
      </div>

      <div className="tab-strip" role="tablist" aria-label="Open tabs">
        {props.tabs.map((tab) => (
          <button
            key={tab.id}
            className={`tab ${tab.id === props.activeId ? "active" : ""}`}
            role="tab"
            aria-selected={tab.id === props.activeId}
            title={tab.title}
            onClick={() => props.onSelect(tab.id)}
            onAuxClick={(e) => {
              if (e.button === 1 && tab.kind !== "home") props.onClose(tab.id);
            }}
          >
            <Icon name={iconFor(tab.kind)} size={13} />
            <span className="tab-label">{tab.title}</span>
            {tab.kind !== "home" && (
              <span
                className="tab-close"
                role="button"
                tabIndex={-1}
                aria-label={`Close ${tab.title}`}
                onClick={(e) => {
                  e.stopPropagation();
                  props.onClose(tab.id);
                }}
              >
                <Icon name="close" size={11} />
              </span>
            )}
          </button>
        ))}
      </div>

      <div className="topbar-actions" ref={menuRef} style={{ position: "relative" }}>
        <SavedIndicator />
        <button
          className="topbar-button"
          type="button"
          aria-label="New tab"
          title="New tab"
          onClick={() => setMenuOpen((v) => !v)}
        >
          <Icon name="plus" size={16} />
        </button>
        <button
          className="topbar-button"
          type="button"
          aria-label="Settings"
          title="Settings"
          onClick={props.onSettings}
        >
          <Icon name="gear" size={16} />
        </button>

        {menuOpen && (
          <div className="popover" style={{ top: 36, right: 0 }} role="menu">
            <div className="popover-title">New tab</div>
            {props.newTabItems.map((item) => (
              <button
                key={item.key}
                className="popover-item"
                type="button"
                role="menuitem"
                onClick={() => {
                  setMenuOpen(false);
                  item.onSelect();
                }}
              >
                <Icon name={item.icon ?? "layers"} size={14} />
                <span>{item.label}</span>
                {item.hint && <span className="palette-meta">{item.hint}</span>}
              </button>
            ))}
          </div>
        )}
      </div>
    </header>
  );
}

function iconFor(kind: ShellTab["kind"]): string {
  switch (kind) {
    case "home":
      return "home";
    case "finance":
      return "wallet";
    case "server":
      return "server";
    case "database":
      return "database";
    case "notes":
      return "notes";
    default:
      return "layers";
  }
}
