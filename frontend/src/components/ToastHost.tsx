import { useEffect, useState } from "react";
import { dismissToast, getToasts, subscribeToasts } from "../lib/toast";
import type { ToastRecord } from "../lib/toast";
import { Icon } from "./ui";

const TONE_ICON: Record<ToastRecord["tone"], string> = {
  success: "check",
  error: "warning",
  info: "info",
};

export default function ToastHost() {
  const [items, setItems] = useState<ToastRecord[]>(() => getToasts());

  useEffect(() => {
    return subscribeToasts(() => setItems([...getToasts()]));
  }, []);

  return (
    <div className="toast-region" aria-live="polite" aria-atomic="false">
      {items.map((item) => (
        <div
          key={item.id}
          className={`toast toast-${item.tone} ${item.leaving ? "leaving" : ""}`}
          role="status"
        >
          <span className="toast-icon" aria-hidden="true">
            <Icon name={TONE_ICON[item.tone]} size={14} />
          </span>
          <span className="toast-message">{item.message}</span>
          {item.action && (
            <button
              type="button"
              className="toast-action"
              onClick={() => {
                item.action?.onClick();
                dismissToast(item.id);
              }}
            >
              {item.action.label}
            </button>
          )}
          <button
            type="button"
            className="toast-close"
            aria-label="Dismiss notification"
            onClick={() => dismissToast(item.id)}
          >
            <Icon name="close" size={12} />
          </button>
        </div>
      ))}
    </div>
  );
}
