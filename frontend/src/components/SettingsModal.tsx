import type { I18n } from "../i18n";
import type { SettingsMap } from "../lib/types";
import type { ThemeMode } from "../lib/theme";
import { Icon, Modal } from "./ui";

export default function SettingsModal(props: {
  i18n: I18n;
  settings: SettingsMap;
  themeMode: ThemeMode;
  version: string;
  onChange: (key: string, value: string) => Promise<void>;
  onThemeChange: (mode: ThemeMode) => void;
  onClose: () => void;
}) {
  const { t } = props.i18n;
  const settings = props.settings;

  return (
    <Modal
      title={t("settings.title")}
      onClose={props.onClose}
      className="settings-modal"
    >
      <div className="settings-content" style={{ width: "100%" }}>
        <h3 className="settings-section-title">Appearance</h3>
        <p className="settings-section-hint">
          Choose how daystack looks. Match system follows your operating system.
        </p>
        <div className="theme-cards">
          <button
            type="button"
            className={`theme-card ${props.themeMode === "light" ? "active" : ""}`}
            onClick={() => props.onThemeChange("light")}
          >
            <span className="theme-swatch light">
              <span className="swatch-bar" />
            </span>
            <span>
              <Icon name="sun" size={13} /> Light
            </span>
          </button>
          <button
            type="button"
            className={`theme-card ${props.themeMode === "dark" ? "active" : ""}`}
            onClick={() => props.onThemeChange("dark")}
          >
            <span className="theme-swatch dark">
              <span className="swatch-bar" />
            </span>
            <span>
              <Icon name="moon" size={13} /> Dark
            </span>
          </button>
          <button
            type="button"
            className={`theme-card ${props.themeMode === "system" ? "active" : ""}`}
            onClick={() => props.onThemeChange("system")}
          >
            <span className="theme-swatch auto">
              <span className="swatch-bar" />
            </span>
            <span>
              <Icon name="monitor" size={13} /> Match system
            </span>
          </button>
        </div>

        <div className="divider" />

        <div className="setting-row">
          <div>
            <div className="setting-label">Number format</div>
            <div className="setting-hint">How amounts are displayed. Currency stays ৳ BDT.</div>
          </div>
          <div className="segmented">
            <button
              className={settings.numerals !== "bn" ? "active" : ""}
              onClick={() => props.onChange("numerals", "latin")}
            >
              123
            </button>
            <button
              className={settings.numerals === "bn" ? "active" : ""}
              onClick={() => props.onChange("numerals", "bn")}
            >
              ১২৩
            </button>
          </div>
        </div>

        <div className="setting-row">
          <div>
            <div className="setting-label">{t("settings.about")}</div>
            <div className="setting-hint">
              {t("settings.version")} {props.version || "—"} · SQLite · offline
            </div>
          </div>
        </div>

        <div className="setting-row">
          <div className="setting-hint">{t("settings.dataNote")}</div>
        </div>
      </div>
    </Modal>
  );
}
