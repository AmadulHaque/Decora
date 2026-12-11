import { useState } from "react";
import type { ReactNode } from "react";
import { errorMessage } from "../lib/api";
import { Modal, Spinner, useAnimatedClose } from "./ui";

export default function ConfirmDialog(props: {
  title: string;
  message: ReactNode;
  warning?: ReactNode;
  confirmLabel?: string;
  cancelLabel?: string;
  danger?: boolean;
  onConfirm: () => void | Promise<void>;
  onClose: () => void;
}) {
  const { closing, close } = useAnimatedClose(props.onClose);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function confirm() {
    setBusy(true);
    setError("");
    try {
      await props.onConfirm();
      close();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <Modal
      title={props.title}
      onClose={close}
      closing={closing}
      danger={props.danger}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={() => close()} disabled={busy}>
            {props.cancelLabel ?? "Cancel"}
          </button>
          <button
            type="button"
            className={`btn ${props.danger ? "danger-solid" : "primary"}`}
            onClick={() => void confirm()}
            disabled={busy}
          >
            {busy && <Spinner size={13} />}
            {props.confirmLabel ?? "Confirm"}
          </button>
        </>
      }
    >
      <div className="confirm-body">
        {typeof props.message === "string" ? <p>{props.message}</p> : props.message}
        {props.warning && <div className="confirm-warning">{props.warning}</div>}
        {error && <div className="form-error">{error}</div>}
      </div>
    </Modal>
  );
}
