import { describe, expect, it } from "vitest";
import { HOME_TAB, normalizeTabs } from "./tabs";
import type { ShellTab } from "./types";

const finance: ShellTab = { id: "finance-1", kind: "finance", title: "Finance" };
const server: ShellTab = { id: "server-1", kind: "server", refId: "srv-1", title: "Rongomonch" };
const notes: ShellTab = { id: "notes-1", kind: "notes", title: "Notes" };

describe("normalizeTabs", () => {
  it("keeps exactly one Home tab and drops duplicates", () => {
    const restored: ShellTab[] = [
      { id: "home", kind: "home", title: "Home" },
      finance,
      { id: "home-2", kind: "home", title: "Home" },
      server,
      { id: "home-3", kind: "home", title: "Home" },
      notes,
    ];
    const result = normalizeTabs(restored);
    expect(result.map((tab) => tab.id)).toEqual(["home", "finance-1", "server-1", "notes-1"]);
    expect(result[0]).toBe(restored[0]);
    expect(result.filter((tab) => tab.kind === "home")).toHaveLength(1);
  });

  it("preserves the first Home position and all non-home tabs", () => {
    const restored: ShellTab[] = [finance, { id: "home", kind: "home", title: "Home" }, server];
    const result = normalizeTabs(restored);
    expect(result.map((tab) => tab.id)).toEqual(["finance-1", "home", "server-1"]);
    expect(result[2]).toBe(server);
  });

  it("adds Home when a restored set has none", () => {
    const result = normalizeTabs([finance, server]);
    expect(result.map((tab) => tab.id)).toEqual(["home", "finance-1", "server-1"]);
    expect(result[0]).toEqual(HOME_TAB);
  });

  it("returns a single Home tab for an empty set", () => {
    expect(normalizeTabs([])).toEqual([HOME_TAB]);
  });
});
