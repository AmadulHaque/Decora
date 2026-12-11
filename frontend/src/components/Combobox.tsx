import { useEffect, useMemo, useRef, useState } from "react";
import type { KeyboardEvent } from "react";
import { Icon, Spinner } from "./ui";

export interface ComboOption {
  id: string;
  label: string;
  hint?: string;
}

export default function Combobox(props: {
  value: string;
  options: ComboOption[];
  placeholder?: string;
  onChange: (id: string) => void;
  onCreate?: (query: string) => Promise<ComboOption | null>;
  createLabel?: (query: string) => string;
  emptyLabel?: string;
  ariaLabel?: string;
  disabled?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [cursor, setCursor] = useState(0);
  const [creating, setCreating] = useState(false);
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const selected = props.options.find((option) => option.id === props.value);
  const q = query.trim().toLowerCase();
  const filtered = useMemo(
    () => props.options.filter((option) => !q || option.label.toLowerCase().includes(q)),
    [props.options, q],
  );
  const exact = props.options.some((option) => option.label.toLowerCase() === q);
  const canCreate = Boolean(props.onCreate) && query.trim().length > 0 && !exact;
  const total = filtered.length + (canCreate ? 1 : 0);

  useEffect(() => {
    if (!open) return;
    function onDocDown(event: MouseEvent) {
      if (!wrapRef.current?.contains(event.target as Node)) {
        setOpen(false);
      }
    }
    document.addEventListener("mousedown", onDocDown);
    return () => document.removeEventListener("mousedown", onDocDown);
  }, [open]);

  useEffect(() => setCursor(0), [query, open]);

  function choose(option: ComboOption) {
    props.onChange(option.id);
    setOpen(false);
    setQuery("");
  }

  async function create() {
    if (!props.onCreate || creating) return;
    setCreating(true);
    try {
      const option = await props.onCreate(query.trim());
      if (option) choose(option);
    } finally {
      setCreating(false);
    }
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      setOpen(true);
      setCursor((c) => (total === 0 ? 0 : Math.min(total - 1, c + 1)));
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      setCursor((c) => Math.max(0, c - 1));
    } else if (event.key === "Enter") {
      if (!open) return;
      event.preventDefault();
      if (cursor < filtered.length) choose(filtered[cursor]);
      else if (canCreate) void create();
    } else if (event.key === "Escape") {
      if (open) {
        event.preventDefault();
        event.stopPropagation();
        setOpen(false);
      }
    } else if (event.key === "Tab") {
      setOpen(false);
    }
  }

  return (
    <div className={`combobox ${open ? "open" : ""}`} ref={wrapRef}>
      <div className="combobox-input">
        <Icon name="search" size={13} />
        <input
          ref={inputRef}
          role="combobox"
          aria-expanded={open}
          aria-controls="combobox-list"
          aria-autocomplete="list"
          aria-label={props.ariaLabel}
          disabled={props.disabled}
          value={open ? query : selected?.label ?? ""}
          placeholder={props.placeholder ?? "Search…"}
          onFocus={() => {
            setOpen(true);
            setQuery("");
          }}
          onChange={(e) => {
            setQuery(e.target.value);
            setOpen(true);
          }}
          onKeyDown={onKeyDown}
        />
        {selected && !open && (
          <span className="combobox-check" aria-hidden="true">
            <Icon name="check" size={12} />
          </span>
        )}
        {creating && <Spinner size={12} />}
      </div>

      {open && (
        <div className="combobox-pop" id="combobox-list" role="listbox">
          {filtered.length === 0 && !canCreate ? (
            <div className="combobox-empty">{props.emptyLabel ?? "No matches"}</div>
          ) : (
            <>
              {filtered.map((option, index) => (
                <button
                  key={option.id}
                  type="button"
                  role="option"
                  aria-selected={option.id === props.value}
                  className={`combobox-option ${index === cursor ? "cursor" : ""}`}
                  onMouseEnter={() => setCursor(index)}
                  onClick={() => choose(option)}
                >
                  <span className="combobox-label">{option.label}</span>
                  {option.hint && <span className="combobox-hint">{option.hint}</span>}
                  {option.id === props.value && <Icon name="check" size={12} />}
                </button>
              ))}
              {canCreate && (
                <button
                  type="button"
                  role="option"
                  aria-selected={false}
                  className={`combobox-option create ${cursor === filtered.length ? "cursor" : ""}`}
                  onMouseEnter={() => setCursor(filtered.length)}
                  onClick={() => void create()}
                >
                  <Icon name="plus" size={12} />
                  <span className="combobox-label">
                    {props.createLabel?.(query.trim()) ?? `Create “${query.trim()}”`}
                  </span>
                </button>
              )}
            </>
          )}
        </div>
      )}
    </div>
  );
}
