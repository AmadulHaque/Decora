import { describe, expect, it } from "vitest";
import {
  bytesToBase64,
  downsampleTo16k,
  encodeWavPCM16,
  formatClock,
  micErrorMessage,
} from "./voice";

describe("voice audio helpers", () => {
  it("downsamples 48 kHz audio to 16 kHz", () => {
    const input = new Float32Array(48000).fill(0.5);
    const output = downsampleTo16k(input, 48000);
    expect(output.length).toBe(16000);
    expect(output[0]).toBeGreaterThan(16000);
    expect(output[0]).toBeLessThanOrEqual(16384);
  });

  it("keeps the sample rate when already at 16 kHz", () => {
    const input = new Float32Array([0, 1, -1]);
    const output = downsampleTo16k(input, 16000);
    expect(Array.from(output)).toEqual([0, 32767, -32768]);
  });

  it("writes a valid mono 16-bit WAV header", () => {
    const pcm = new Int16Array([1, 2, 3]);
    const wav = encodeWavPCM16(pcm);
    const view = new DataView(wav.buffer, wav.byteOffset, wav.byteLength);
    const text = (offset: number, length: number) =>
      String.fromCharCode(...wav.subarray(offset, offset + length));
    expect(wav.length).toBe(44 + pcm.length * 2);
    expect(text(0, 4)).toBe("RIFF");
    expect(text(8, 4)).toBe("WAVE");
    expect(text(12, 4)).toBe("fmt ");
    expect(view.getUint16(20, true)).toBe(1);
    expect(view.getUint16(22, true)).toBe(1);
    expect(view.getUint32(24, true)).toBe(16000);
    expect(view.getUint16(34, true)).toBe(16);
    expect(text(36, 4)).toBe("data");
    expect(view.getUint32(40, true)).toBe(pcm.length * 2);
  });

  it("base64-encodes bytes without losing data", () => {
    const bytes = new Uint8Array([0, 1, 2, 250, 255]);
    const encoded = bytesToBase64(bytes);
    const decoded = atob(encoded);
    expect(decoded.length).toBe(bytes.length);
    expect(Array.from(decoded, (char) => char.charCodeAt(0))).toEqual(Array.from(bytes));
  });

  it("maps microphone permission and device errors to human messages", () => {
    expect(micErrorMessage({ name: "NotAllowedError" })).toContain("denied");
    expect(micErrorMessage({ name: "NotFoundError" })).toContain("No microphone");
    expect(micErrorMessage({ name: "NotReadableError" })).toContain("another app");
    expect(micErrorMessage(new Error("x"))).toContain("Could not start");
  });

  it("formats recording time", () => {
    expect(formatClock(0)).toBe("0:00");
    expect(formatClock(65)).toBe("1:05");
  });
});
