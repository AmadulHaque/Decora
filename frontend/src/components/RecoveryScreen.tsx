import { Icon } from "./ui";

export default function RecoveryScreen(props: {
  error: Error;
  onGoHome: () => void;
}) {
  return (
    <div className="recovery-screen" role="alert">
      <div className="recovery-card">
        <span className="recovery-icon">
          <Icon name="warning" size={22} />
        </span>
        <h1 className="recovery-title">Something went wrong</h1>
        <p className="recovery-message">
          Daystack hit an unexpected error. Your saved data is safe. Go back to Home or
          reload the app.
        </p>
        <div className="recovery-error-message">{props.error.message}</div>
        <div className="recovery-actions">
          <button type="button" className="btn primary" onClick={props.onGoHome}>
            Go to Home
          </button>
          <button
            type="button"
            className="btn secondary"
            onClick={() => window.location.reload()}
          >
            Reload app
          </button>
        </div>
        <details className="recovery-details">
          <summary>Technical details</summary>
          <pre>{props.error.stack || props.error.message}</pre>
        </details>
        <p className="text-faint text-small">
          The error was also written to <span className="mono">client-errors.log</span> in
          your data folder.
        </p>
      </div>
    </div>
  );
}
