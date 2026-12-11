import { useEffect, useState } from "react";
import { formatSavedTime, getSavedAt, subscribeSaved } from "../lib/saved";
import { Icon } from "./ui";

export default function SavedIndicator() {
  const [at, setAt] = useState<number | null>(() => getSavedAt());

  useEffect(() => subscribeSaved(() => setAt(getSavedAt())), []);

  return (
    <span
      className="saved-indicator"
      title={
        at
          ? `Last saved ${new Date(at).toLocaleString()}`
          : "Every action writes immediately. Notes autosave after 700 ms."
      }
    >
      <Icon name="check" size={12} />
      {at ? `Saved ${formatSavedTime(at)}` : "All changes saved"}
    </span>
  );
}
