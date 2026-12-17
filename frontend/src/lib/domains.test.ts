import { describe, expect, it } from "vitest";
import {
  autoRenewLabel,
  autoRenewShort,
  expiryDaysText,
  expiryStatusForDays,
  expiryStatusLabel,
  expiryTone,
  formatCheckedDate,
  formatDateOnly,
  progressPercent,
  validateDomainName,
} from "./domains";

describe("domains helpers", () => {
  it("normalizes and validates domain names", () => {
    expect(validateDomainName("  Example.COM. ")).toEqual({
      normalized: "example.com",
      valid: true,
      error: "",
    });
    expect(validateDomainName("sub.example.co.uk").valid).toBe(true);
    expect(validateDomainName("বাংলা.com").valid).toBe(true);
    expect(validateDomainName("বাংলা.com").normalized).toMatch(/^xn--/);
    for (const bad of ["", "example", "not a domain", "http://example.com", "-bad.com", "bad-.com"]) {
      const result = validateDomainName(bad);
      expect(result.valid, bad).toBe(false);
      expect(result.error, bad).not.toBe("");
    }
  });

  it("maps days to expiry statuses at the settled boundaries", () => {
    expect(expiryStatusForDays(31)).toBe("safe");
    expect(expiryStatusForDays(30)).toBe("soon");
    expect(expiryStatusForDays(8)).toBe("soon");
    expect(expiryStatusForDays(7)).toBe("critical");
    expect(expiryStatusForDays(1)).toBe("critical");
    expect(expiryStatusForDays(0)).toBe("critical");
    expect(expiryStatusForDays(-3)).toBe("expired");
    expect(expiryStatusForDays(undefined)).toBe("unknown");
  });

  it("writes plain days-left text", () => {
    expect(expiryDaysText(12)).toBe("Expires in 12 days");
    expect(expiryDaysText(1)).toBe("Expires tomorrow");
    expect(expiryDaysText(0)).toBe("Expires today");
    expect(expiryDaysText(-3)).toBe("Expired 3 days ago");
    expect(expiryDaysText(-1)).toBe("Expired 1 day ago");
    expect(expiryDaysText(undefined)).toBe("No expiry date");
    expect(expiryDaysText(12, "SSL expires")).toBe("SSL expires in 12 days");
  });

  it("maps tones, labels and auto-renew wording", () => {
    expect(expiryTone("safe")).toBe("ok");
    expect(expiryTone("soon")).toBe("warn");
    expect(expiryTone("critical")).toBe("danger");
    expect(expiryTone("expired")).toBe("danger");
    expect(expiryTone("problem")).toBe("danger");
    expect(expiryTone("unknown")).toBe("muted");
    expect(expiryStatusLabel("soon")).toBe("Expiring soon");
    expect(autoRenewLabel("on")).toBe("Auto-renew on");
    expect(autoRenewLabel("off")).toBe("Auto-renew off");
    expect(autoRenewLabel("unknown")).toBe("Auto-renew unknown");
    expect(autoRenewShort("on")).toBe("On");
    expect(autoRenewShort("off")).toBe("Off");
    expect(autoRenewShort("unknown")).toBe("Unknown");
  });

  it("formats dates without shifting the day and computes progress", () => {
    expect(formatDateOnly("2027-01-16")).toBe("16 Jan 2027");
    expect(formatDateOnly("2027-01-16T23:59:00Z")).toBe("16 Jan 2027");
    expect(formatDateOnly("")).toBe("—");
    expect(formatCheckedDate("2026-12-17T09:20:00Z")).toMatch(/2026/);
    expect(formatCheckedDate("")).toBe("—");
    expect(progressPercent(50, 100)).toBe(50);
    expect(progressPercent(0, 0)).toBe(0);
    expect(progressPercent(200, 100)).toBe(100);
  });
});
