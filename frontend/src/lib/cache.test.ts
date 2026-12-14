import { beforeEach, describe, expect, it } from "vitest";
import { clearCache, fetchCached, readCache, writeCache } from "./cache";

describe("cache store", () => {
  beforeEach(() => clearCache());

  it("stores and reads cached values", () => {
    writeCache("page:one", { value: 1 });
    expect(readCache<{ value: number }>("page:one")).toEqual({ value: 1 });
    expect(readCache("page:missing")).toBeUndefined();
  });

  it("clears a single key or the whole cache", () => {
    writeCache("a", 1);
    writeCache("b", 2);
    clearCache("a");
    expect(readCache("a")).toBeUndefined();
    expect(readCache("b")).toBe(2);
    clearCache();
    expect(readCache("b")).toBeUndefined();
  });

  it("shares one in-flight request between callers", async () => {
    let calls = 0;
    let release: (value: string) => void = () => undefined;
    const load = () => {
      calls += 1;
      return new Promise<string>((resolve) => {
        release = resolve;
      });
    };

    const first = fetchCached("shared", load);
    const second = fetchCached("shared", load);
    expect(calls).toBe(1);
    release("fresh");
    await expect(first).resolves.toBe("fresh");
    await expect(second).resolves.toBe("fresh");
    expect(readCache("shared")).toBe("fresh");
  });

  it("always loads once callers are not sharing an in-flight request", async () => {
    let calls = 0;
    const load = () => Promise.resolve((calls += 1));

    await expect(fetchCached("count", load)).resolves.toBe(1);
    await expect(fetchCached("count", load)).resolves.toBe(2);
    expect(calls).toBe(2);
  });

  it("bypasses an in-flight request when forced", async () => {
    let calls = 0;
    let release: (value: string) => void = () => undefined;
    const slow = () => {
      calls += 1;
      return new Promise<string>((resolve) => {
        release = resolve;
      });
    };

    const pending = fetchCached("forced", slow);
    void fetchCached("forced", slow);
    expect(calls).toBe(1);
    await expect(fetchCached("forced", () => Promise.resolve("fresh"), true)).resolves.toBe(
      "fresh",
    );
    expect(calls).toBe(1);
    release("settled");
    await expect(pending).resolves.toBe("settled");
  });

  it("does not cache failed loads", async () => {
    await expect(
      fetchCached("broken", () => Promise.reject(new Error("backend_unavailable"))),
    ).rejects.toThrow("backend_unavailable");
    expect(readCache("broken")).toBeUndefined();

    await expect(fetchCached("broken", () => Promise.resolve("ok"))).resolves.toBe("ok");
    expect(readCache("broken")).toBe("ok");
  });
});
