import { describe, expect, it } from "vitest";
import {
  ALL_SERVICES,
  parseEnabledServices,
  serializeEnabledServices,
  serviceForTab,
  servicesForEdition,
  serviceMetaForEdition,
  tabIsEnabled,
} from "./services";

describe("services", () => {
  it("parses a valid enabled list in canonical order", () => {
    expect(parseEnabledServices('["notes","finance"]')).toEqual(["finance", "notes"]);
  });

  it("falls back to every service when settings are missing or invalid", () => {
    expect(parseEnabledServices()).toEqual(ALL_SERVICES);
    expect(parseEnabledServices("not-json")).toEqual(ALL_SERVICES);
    expect(parseEnabledServices('{"finance":true}')).toEqual(ALL_SERVICES);
  });

  it("filters unknown ids and de-duplicates", () => {
    expect(parseEnabledServices('["finance","bogus","finance","notes"]')).toEqual([
      "finance",
      "notes",
    ]);
  });

  it("allows an explicit empty list", () => {
    expect(parseEnabledServices("[]")).toEqual([]);
  });

  it("serializes in canonical order", () => {
    expect(serializeEnabledServices(["notes", "servers"])).toBe('["servers","notes"]');
  });

  it("maps tab kinds to services and respects disabled tabs", () => {
    expect(serviceForTab("home")).toBeNull();
    expect(serviceForTab("server")).toBe("servers");
    expect(serviceForTab("database")).toBe("databases");
    expect(serviceForTab("domains")).toBe("domains");
    expect(serviceForTab("backups")).toBe("backups");
    expect(serviceForTab("finance")).toBe("finance");
    expect(serviceForTab("notes")).toBe("notes");
    expect(tabIsEnabled({ id: "h", kind: "home", title: "Home" }, [])).toBe(true);
    expect(tabIsEnabled({ id: "f", kind: "finance", title: "Finance" }, ["servers"])).toBe(
      false,
    );
  });

  it("excludes Finance from the public edition while personal keeps it", () => {
    expect(servicesForEdition("personal")).toEqual([
      "finance",
      "servers",
      "databases",
      "domains",
      "backups",
      "notes",
    ]);
    expect(servicesForEdition("public")).toEqual([
      "servers",
      "databases",
      "domains",
      "backups",
      "notes",
    ]);
    expect(serviceMetaForEdition("public").some((meta) => meta.id === "domains")).toBe(true);
    expect(serviceMetaForEdition("public").some((meta) => meta.id === "backups")).toBe(true);
    expect(serviceMetaForEdition("public").some((meta) => meta.id === "finance")).toBe(false);
    expect(serviceMetaForEdition("personal").some((meta) => meta.id === "finance")).toBe(true);
  });
});
