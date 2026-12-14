import { useCallback, useEffect, useRef, useState } from "react";
import { api, errorMessage } from "../lib/api";
import type { VoiceResult, VoiceStatus } from "../lib/types";
import {
  bytesToBase64,
  downsampleTo16k,
  encodeWavPCM16,
  formatClock,
  micErrorMessage,
} from "../lib/voice";
import { Icon, Spinner } from "./ui";
import { toast } from "../lib/toast";

type Stage = "intro" | "requesting" | "recording" | "transcribing" | "result" | "error";

const MAX_SECONDS = 60;

interface AudioHandle {
  stream: MediaStream;
  context: AudioContext;
  source: MediaStreamAudioSourceNode;
  processor: ScriptProcessorNode;
  gain: GainNode;
  chunks: Float32Array[];
  sampleRate: number;
}

export default function VoicePanel(props: {
  onClose: () => void;
  onOpenSettings: () => void;
}) {
  const [stage, setStage] = useState<Stage>("intro");
  const [status, setStatus] = useState<VoiceStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [elapsed, setElapsed] = useState(0);
  const [level, setLevel] = useState(0);
  const [error, setError] = useState("");
  const [result, setResult] = useState<VoiceResult | null>(null);
  const [copied, setCopied] = useState(false);

  const audioRef = useRef<AudioHandle | null>(null);
  const timerRef = useRef<number | null>(null);
  const autoStopRef = useRef<number | null>(null);
  const startedRef = useRef(0);
  const stopRef = useRef<() => void>(() => undefined);
  const stopGuard = useRef(false);

  useEffect(() => {
    api
      .getVoiceStatus()
      .then(setStatus)
      .catch((e) => setError(errorMessage(e)))
      .finally(() => setLoading(false));
  }, []);

  const teardown = useCallback(() => {
    if (timerRef.current !== null) {
      window.clearInterval(timerRef.current);
      timerRef.current = null;
    }
    if (autoStopRef.current !== null) {
      window.clearTimeout(autoStopRef.current);
      autoStopRef.current = null;
    }
    const handle = audioRef.current;
    audioRef.current = null;
    if (!handle) return;
    try {
      handle.processor.onaudioprocess = null;
    } catch {
      // Ignore detached nodes.
    }
    try {
      handle.processor.disconnect();
      handle.source.disconnect();
      handle.gain.disconnect();
    } catch {
      // Ignore detached nodes.
    }
    handle.stream.getTracks().forEach((track) => track.stop());
    void handle.context.close().catch(() => undefined);
  }, []);

  useEffect(() => {
    return () => teardown();
  }, [teardown]);

  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      if (event.key === "Escape") {
        teardown();
        props.onClose();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [props, teardown]);

  const stop = useCallback(() => {
    if (stopGuard.current) return;
    stopGuard.current = true;
    setStage((current) => (current === "recording" ? "transcribing" : current));
    const handle = audioRef.current;
    teardown();
    if (!handle || handle.chunks.length === 0) {
      setError("Nothing was recorded. Try again and speak after the red dot appears.");
      setStage("error");
      return;
    }
    let total = 0;
    for (const chunk of handle.chunks) total += chunk.length;
    const seconds = total / handle.sampleRate;
    if (seconds < 0.3) {
      setError("That was too short. Press record, speak, then stop.");
      setStage("error");
      return;
    }
    const merged = new Float32Array(total);
    let offset = 0;
    for (const chunk of handle.chunks) {
      merged.set(chunk, offset);
      offset += chunk.length;
    }
    const pcm = downsampleTo16k(merged, handle.sampleRate);
    const wav = encodeWavPCM16(pcm);
    const audio = bytesToBase64(wav);
    api
      .transcribeVoice(audio, status?.language || "auto")
      .then((transcript) => {
        setResult(transcript);
        setStage("result");
      })
      .catch((e) => {
        setError(errorMessage(e));
        setStage("error");
      });
  }, [teardown, status?.language]);

  stopRef.current = stop;

  async function start() {
    setError("");
    setResult(null);
    setCopied(false);
    stopGuard.current = false;
    setStage("requesting");
    try {
      if (!navigator.mediaDevices?.getUserMedia) {
        throw new DOMException("Microphone capture is unavailable", "NotSupportedError");
      }
      const stream = await navigator.mediaDevices.getUserMedia({
        audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true },
      });
      const Ctx =
        window.AudioContext ||
        (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
      if (!Ctx) {
        stream.getTracks().forEach((track) => track.stop());
        throw new Error("Audio processing is unavailable in this webview");
      }
      const context = new Ctx();
      if (context.state === "suspended") await context.resume();
      const source = context.createMediaStreamSource(stream);
      const processor = context.createScriptProcessor(4096, 1, 1);
      const gain = context.createGain();
      gain.gain.value = 0;
      const chunks: Float32Array[] = [];
      let lastLevel = 0;
      processor.onaudioprocess = (event) => {
        const channel = event.inputBuffer.getChannelData(0);
        chunks.push(new Float32Array(channel));
        const now = performance.now();
        if (now - lastLevel > 90) {
          lastLevel = now;
          let sum = 0;
          for (let i = 0; i < channel.length; i += 1) sum += channel[i] * channel[i];
          setLevel(Math.min(1, Math.sqrt(sum / channel.length) * 6));
        }
      };
      source.connect(processor);
      processor.connect(gain);
      gain.connect(context.destination);
      audioRef.current = {
        stream,
        context,
        source,
        processor,
        gain,
        chunks,
        sampleRate: context.sampleRate,
      };
      startedRef.current = performance.now();
      setElapsed(0);
      setLevel(0);
      setStage("recording");
      timerRef.current = window.setInterval(() => {
        setElapsed((performance.now() - startedRef.current) / 1000);
      }, 200);
      autoStopRef.current = window.setTimeout(() => stopRef.current(), MAX_SECONDS * 1000);
    } catch (e) {
      setError(micErrorMessage(e));
      setStage("error");
    }
  }

  function cancel() {
    teardown();
    props.onClose();
  }

  async function copyTranscript() {
    if (!result) return;
    try {
      await navigator.clipboard.writeText(result.text);
      setCopied(true);
      toast("Transcript copied");
    } catch {
      toast("Could not access the clipboard", { tone: "error" });
    }
  }

  const languageLabel =
    status?.language === "bn" ? "Bengali" : status?.language === "en" ? "English" : "Auto";

  return (
    <div
      className="voice-overlay"
      role="presentation"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) cancel();
      }}
    >
      <div className="voice-card" role="dialog" aria-modal="true" aria-label="Voice command">
        <header className="voice-head">
          <span className="voice-title">
            <Icon name="mic" size={16} /> Voice command
          </span>
          <button
            type="button"
            className="icon-button"
            title="Close"
            aria-label="Close voice command"
            onClick={cancel}
          >
            <Icon name="close" size={15} />
          </button>
        </header>

        {stage === "intro" && (
          <div className="voice-body">
            <div className="voice-orb">
              <Icon name="mic" size={30} />
            </div>
            <h3 className="voice-heading">Push to talk</h3>
            <p className="voice-copy">
              Press record, speak in Bengali or English, then stop. Daystack transcribes on
              this device with whisper.cpp.
            </p>

            <div className="voice-status-row">
              <span className={`status-dot ${status?.ready ? "" : "off"}`} />
              <span className="voice-status-text">
                {loading
                  ? "Checking the speech engine…"
                  : status?.ready
                    ? `Local whisper.cpp · ${languageLabel}`
                    : status?.message || "Speech engine is not ready."}
              </span>
              {loading && <Spinner size={12} />}
            </div>

            <div className="voice-permission">
              <Icon name="shield" size={13} />
              <span>
                Microphone access is requested only when you press record. Audio stays on this
                device, is never uploaded, and is deleted right after transcription.
              </span>
            </div>

            <div className="voice-actions">
              <button
                type="button"
                className="btn primary"
                onClick={() => void start()}
                disabled={loading || !status?.ready}
                autoFocus
              >
                <Icon name="mic" size={14} /> Allow microphone &amp; start
              </button>
              <button type="button" className="btn secondary" onClick={cancel}>
                Cancel
              </button>
              <div className="ws-grow" />
              <button type="button" className="btn ghost small" onClick={props.onOpenSettings}>
                Voice settings
              </button>
            </div>
          </div>
        )}

        {stage === "requesting" && (
          <div className="voice-body voice-centered">
            <Spinner size={22} />
            <p className="voice-copy">Waiting for microphone permission…</p>
            <button type="button" className="btn secondary" onClick={cancel}>
              Cancel
            </button>
          </div>
        )}

        {stage === "recording" && (
          <div className="voice-body">
            <div className="voice-recording">
              <span className="voice-rec-dot" />
              <span className="voice-rec-label">Recording</span>
              <span className="voice-rec-time">{formatClock(elapsed)}</span>
            </div>
            <div className="voice-level" aria-hidden="true">
              {[0.35, 0.6, 1, 0.75, 0.45].map((factor, index) => (
                <span
                  key={index}
                  style={{ height: `${8 + Math.round(level * factor * 34)}px` }}
                />
              ))}
            </div>
            <p className="voice-copy voice-centered">
              Speak now. Recording stops automatically at {MAX_SECONDS} seconds.
            </p>
            <div className="voice-actions">
              <button type="button" className="btn primary" onClick={stop}>
                <Icon name="check" size={14} /> Stop &amp; transcribe
              </button>
              <button type="button" className="btn secondary" onClick={cancel}>
                Cancel
              </button>
              <div className="ws-grow" />
              <span className="voice-meta">
                {status?.language === "auto" ? "Auto language" : languageLabel}
              </span>
            </div>
          </div>
        )}

        {stage === "transcribing" && (
          <div className="voice-body voice-centered">
            <Spinner size={22} />
            <p className="voice-copy">Transcribing locally…</p>
            <span className="voice-meta">This happens on your Mac; nothing is uploaded.</span>
          </div>
        )}

        {stage === "result" && result && (
          <div className="voice-body">
            <div className="voice-result-head">
              <span className="badge income">Transcript</span>
              <span className="voice-meta">
                {result.language === "bn"
                  ? "Bengali"
                  : result.language === "en"
                    ? "English"
                    : "Auto"}{" "}
                · {(result.durationMs / 1000).toFixed(1)}s
              </span>
            </div>
            <div className="voice-transcript">{result.text}</div>
            <p className="voice-meta">
              Nothing was saved automatically. Voice actions arrive in the next phase.
            </p>
            <div className="voice-actions">
              <button type="button" className="btn primary" onClick={() => void copyTranscript()}>
                <Icon name="copy" size={14} /> {copied ? "Copied" : "Copy transcript"}
              </button>
              <button
                type="button"
                className="btn secondary"
                onClick={() => {
                  setResult(null);
                  setStage("intro");
                }}
              >
                Try again
              </button>
              <div className="ws-grow" />
              <button type="button" className="btn ghost small" onClick={cancel}>
                Close
              </button>
            </div>
          </div>
        )}

        {stage === "error" && (
          <div className="voice-body">
            <div className="form-error">{error}</div>
            <div className="voice-actions">
              <button type="button" className="btn primary" onClick={() => void start()}>
                Try again
              </button>
              <button type="button" className="btn secondary" onClick={props.onOpenSettings}>
                Voice settings
              </button>
              <div className="ws-grow" />
              <button type="button" className="btn ghost small" onClick={cancel}>
                Close
              </button>
            </div>
          </div>
        )}

        <footer className="voice-foot">
          Push-to-talk only · no always-listening · audio deleted after transcription
        </footer>
      </div>
    </div>
  );
}
