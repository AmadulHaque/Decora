import { useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../lib/api";
import type { HealthDetail, HealthProcess } from "../lib/types";
import { Icon, Modal, Spinner } from "./ui";

export type HealthKind = "cpu" | "memory" | "swap";

const LABELS: Record<HealthKind, string> = {
  cpu: "CPU",
  memory: "Memory",
  swap: "Swap",
};

function clampPercent(value: number): number {
  if (!Number.isFinite(value)) return 0;
  return Math.max(0, Math.min(100, value));
}

function toneFor(value: number): "ok" | "warn" | "danger" {
  if (value >= 90) return "danger";
  if (value >= 75) return "warn";
  return "ok";
}

function formatTime(value?: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit", second: "2-digit" });
}

function metricValue(detail: HealthDetail, kind: HealthKind): number {
  if (kind === "cpu") return clampPercent(detail.cpuPercent);
  if (kind === "memory") return clampPercent(detail.memoryPercent);
  return clampPercent(detail.swapPercent);
}

function Sparkline(props: { values: number[]; tone: "ok" | "warn" | "danger" }) {
  const width = 520;
  const height = 86;
  const padX = 6;
  const padY = 8;
  const points = useMemo(() => {
    const values = props.values.length > 0 ? props.values : [0];
    return values.map((value, index) => {
      const x =
        padX +
        (index / Math.max(1, values.length - 1)) * (width - padX * 2);
      const y = height - padY - (clampPercent(value) / 100) * (height - padY * 2);
      return [x, y] as const;
    });
  }, [props.values]);
  const line = points.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(" ");
  const area = `${padX},${height - padY} ${line} ${width - padX},${height - padY}`;
  const last = points[points.length - 1];
  return (
    <svg
      className={`health-spark ${props.tone}`}
      viewBox={`0 0 ${width} ${height}`}
      preserveAspectRatio="none"
      role="img"
      aria-label="Live metric trend"
    >
      <line x1={padX} x2={width - padX} y1={padY} y2={padY} className="health-spark-grid" />
      <line x1={padX} x2={width - padX} y1={height / 2} y2={height / 2} className="health-spark-grid" />
      <line x1={padX} x2={width - padX} y1={height - padY} y2={height - padY} className="health-spark-grid" />
      <polygon points={area} className="health-spark-area" />
      <polyline points={line} className="health-spark-line" />
      {last && <circle cx={last[0]} cy={last[1]} r={3.2} className="health-spark-dot" />}
    </svg>
  );
}

function ProcessTable(props: { title: string; processes: HealthProcess[]; mode: "cpu" | "memory" }) {
  return (
    <section className="health-processes">
      <div className="health-section-title">
        <Icon name="activity" size={13} /> {props.title}
      </div>
      {props.processes.length === 0 ? (
        <div className="text-faint text-small">No process data reported.</div>
      ) : (
        <div className="health-process-table">
          <div className="health-process-row head">
            <span>Process</span>
            <span>PID</span>
            <span>User</span>
            <span>CPU</span>
            <span>Mem</span>
            <span>RSS</span>
            <span>Command</span>
          </div>
          {props.processes.map((proc) => (
            <div className="health-process-row" key={`${props.mode}-${proc.pid}-${proc.name}`}>
              <strong>{proc.name}</strong>
              <span className="mono">{proc.pid}</span>
              <span>{proc.user}</span>
              <span className={props.mode === "cpu" && proc.cpu >= 50 ? "warn" : ""}>
                {proc.cpu.toFixed(1)}%
              </span>
              <span>{proc.mem.toFixed(1)}%</span>
              <span>{proc.rss}</span>
              <span className="health-process-command mono" title={proc.command}>
                {proc.command}
              </span>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}

export default function HealthDetailDialog(props: {
  serverId?: string;
  kind: HealthKind;
  onClose: () => void;
}) {
  const [detail, setDetail] = useState<HealthDetail | null>(null);
  const [error, setError] = useState("");
  const [history, setHistory] = useState<number[]>([]);
  const [samples, setSamples] = useState(0);

  useEffect(() => {
    setDetail(null);
    setError("");
    setHistory([]);
    setSamples(0);
  }, [props.serverId, props.kind]);

  useEffect(() => {
    let active = true;
    let timer: number | undefined;
    const sample = async () => {
      try {
        const next = await api.serverHealthDetail(props.serverId);
        if (!active) return;
        setDetail(next);
        setError("");
        setSamples((value) => value + 1);
        setHistory((prev) => [...prev, metricValue(next, props.kind)].slice(-24));
      } catch (e) {
        if (active) setError(errorMessage(e));
      }
      if (active) {
        timer = window.setTimeout(sample, 2000);
      }
    };
    void sample();
    return () => {
      active = false;
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, [props.serverId, props.kind]);

  const current = detail ? metricValue(detail, props.kind) : 0;
  const tone = toneFor(current);
  const label = LABELS[props.kind];
  const alerts = detail?.alerts.filter((alert) => alert.resource === props.kind) ?? [];

  const facts =
    props.kind === "cpu"
      ? [
          ["Cores", detail?.cores || "—"],
          ["Load average", detail?.load || "—"],
          ["Processes", detail ? String(detail.processCount) : "—"],
          ["Uptime", detail?.uptime || "—"],
        ]
      : props.kind === "memory"
        ? [
            ["Used", detail?.memoryUsed || "—"],
            ["Total", detail?.memoryTotal || "—"],
            ["Available", detail?.memoryAvailable || "—"],
            ["Swap", detail ? `${detail.swapUsed} / ${detail.swapTotal}` : "—"],
          ]
        : [
            ["Swap used", detail?.swapUsed || "—"],
            ["Swap total", detail?.swapTotal || "—"],
            ["Swappiness", detail ? String(detail.swappiness) : "—"],
            ["Memory", detail ? `${detail.memoryUsed} / ${detail.memoryTotal}` : "—"],
          ];

  return (
    <Modal
      title={`${label} health — live`}
      onClose={props.onClose}
      wide
      className="health-modal"
      footer={
        <button type="button" className="btn secondary" onClick={props.onClose}>
          Close
        </button>
      }
    >
      <div className="health-dialog">
        <div className="health-live-row">
          <span className="health-live-pill">
            <span className="health-live-dot" /> Live
          </span>
          <span className="text-muted text-small">Refreshes every 2 seconds</span>
          <div className="ws-grow" />
          <span className="text-faint text-small">
            {samples > 0 ? `${samples} sample${samples === 1 ? "" : "s"}` : "Connecting…"}
            {detail?.sampledAt ? ` · ${formatTime(detail.sampledAt)}` : ""}
          </span>
        </div>

        {error && <div className="form-error">{error}</div>}

        {!detail ? (
          <div className="ws-loading">
            <Spinner size={16} /> Reading live system sample…
          </div>
        ) : (
          <>
            <div className={`health-hero ${tone}`}>
              <div className="health-hero-number">
                <strong>{current.toFixed(1)}%</strong>
                <span>{label} usage right now</span>
              </div>
              <div className="health-hero-bar-wrap">
                <div className={`health-hero-bar ${tone}`}>
                  <span style={{ width: `${current}%` }} />
                </div>
                <div className="health-hero-scale">
                  <span>0%</span>
                  <span>75% warn</span>
                  <span>100%</span>
                </div>
                <div className="health-hero-facts">
                  {facts.map(([key, value]) => (
                    <div className="health-fact" key={key}>
                      <span>{key}</span>
                      <strong title={value}>{value}</strong>
                    </div>
                  ))}
                </div>
              </div>
            </div>

            <div className="health-trend-card">
              <div className="health-section-title">
                <Icon name="activity" size={13} /> Live {label.toLowerCase()} trend
                <div className="ws-grow" />
                <span className="text-faint text-small">
                  {Math.min(history.length, 24)} point{history.length === 1 ? "" : "s"} · last 48s
                </span>
              </div>
              <Sparkline values={history} tone={tone} />
              <div className="health-trend-axis">
                <span>0%</span>
                <span>50%</span>
                <span>100%</span>
              </div>
            </div>

            {props.kind === "cpu" && (
              <div className="health-model-line">
                <Icon name="cpu" size={13} /> {detail.cpuModel || "Processor model unavailable"}
              </div>
            )}

            {alerts.length > 0 ? (
              <div className="health-alert-list">
                {alerts.map((alert) => (
                  <div className={`health-alert ${alert.severity}`} key={alert.title}>
                    <span className="health-alert-dot" />
                    <div>
                      <strong>{alert.title}</strong>
                      <span>{alert.detail}</span>
                    </div>
                  </div>
                ))}
              </div>
            ) : (
              <div className="health-ok-note">
                <span className="status-dot" /> {label} is within the normal range right now.
              </div>
            )}

            {props.kind === "cpu" ? (
              <ProcessTable title="Top CPU processes" processes={detail.topCpu} mode="cpu" />
            ) : (
              <ProcessTable title="Top memory processes" processes={detail.topMemory} mode="memory" />
            )}
          </>
        )}
      </div>
    </Modal>
  );
}
