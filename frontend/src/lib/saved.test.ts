import { describe, expect, it } from "vitest";
import { formatSavedTime, getSavedAt, noteSaved, subscribeSaved } from "./saved";

describe("saved store", () => {
  it("records a successful write and notifies subscribers", () => {
    let calls = 0;
    const off = subscribeSaved(() => {
      calls += 1;
    });
    noteSaved(1000);
    expect(getSavedAt()).toBe(1000);
    expect(calls).toBe(1);
    off();
  });

  it("formats the last-saved time", () => {
    expect(formatSavedTime(new Date(2026, 11, 11, 14, 5, 9).getTime())).toMatch(
      /14:05:09/,
    );
  });
});
