import { beforeEach, describe, expect, it } from "vitest";
import {
  clearError,
  getAppError,
  reportError,
  subscribeAppErrors,
} from "./errorStore";

describe("errorStore", () => {
  beforeEach(() => clearError());

  it("records an error and notifies subscribers", () => {
    let calls = 0;
    const off = subscribeAppErrors(() => {
      calls += 1;
    });
    const error = reportError(new Error("boom"), "render");
    expect(error.message).toBe("boom");
    expect(error.source).toBe("render");
    expect(getAppError()).toBe(error);
    expect(calls).toBe(1);
    clearError();
    expect(getAppError()).toBeNull();
    expect(calls).toBe(2);
    off();
  });

  it("handles string and unknown rejections", () => {
    expect(reportError("plain failure", "promise").message).toBe("plain failure");
    expect(reportError({ reason: "x" }, "promise").message).toBe("Unknown error");
  });
});
