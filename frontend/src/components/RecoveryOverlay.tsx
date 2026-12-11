import { useEffect, useState } from "react";
import {
  clearError,
  getAppError,
  subscribeAppErrors,
  type AppError,
} from "../lib/errorStore";
import { Icon } from "./ui";

export default function RecoveryOverlay(props: { onGoHome: () => void }) {
  const [error, setError] = useState<AppError | null>(() => getAppError());

  useEffect(() => subscribeAppErrors(() => setError(getAppError())), []);

  if (!error) return null;

  return (
    <div className="recovery-toast" role="alert">
      <span className="recovery-toast-icon">
        <Icon name="warning" size={15} />
      </span>
      <div className="recovery-toast-main">
        <div className="recovery-toast-title">Something went wrong</div>
        <div className="recovery-toast-message">{error.message}</div>
      </div>
      <button
        type="button"
        className="btn secondary small"
        onClick={() => {
          clearError();
          props.onGoHome();
        }}
      >
        Go home
      </button>
      <button
        type="button"
        className="btn primary small"
        onClick={() => window.location.reload()}
      >
        Reload
      </button>
      <button
        type="button"
        className="icon-button small"
        aria-label="Dismiss"
        title="Dismiss"
        onClick={clearError}
      >
        <Icon name="close" size={13} />
      </button>
    </div>
  );
}
