import { describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@/test-render.tsx";
import { useLoadOnce } from "./use-load-once.ts";

function deferred<T>() {
  let resolve: (v: T) => void = () => {};
  let reject: (e: unknown) => void = () => {};
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

describe("useLoadOnce", () => {
  it("loads once and holds the value", async () => {
    const d = deferred<string>();
    const load = vi.fn(() => d.promise);
    const { result, rerender } = renderHook(() => useLoadOnce(load));
    expect(result.current[0]).toBeUndefined();
    await act(async () => {
      d.resolve("loaded");
    });
    expect(result.current[0]).toBe("loaded");
    rerender();
    expect(load).toHaveBeenCalledTimes(1);
  });

  it("keeps a value set before the load answers", async () => {
    const d = deferred<string>();
    const { result } = renderHook(() => useLoadOnce(() => d.promise));
    act(() => {
      result.current[1]("saved");
    });
    await act(async () => {
      d.resolve("stale");
    });
    expect(result.current[0]).toBe("saved");
  });

  it("ignores a failed load", async () => {
    const d = deferred<string>();
    const { result } = renderHook(() => useLoadOnce(() => d.promise));
    await act(async () => {
      d.reject(new Error("no"));
    });
    expect(result.current[0]).toBeUndefined();
  });

  it("reports a failed load to onError", async () => {
    const d = deferred<string>();
    const onError = vi.fn();
    renderHook(() => useLoadOnce(() => d.promise, onError));
    const failure = new Error("no");
    await act(async () => {
      d.reject(failure);
    });
    expect(onError).toHaveBeenCalledExactlyOnceWith(failure);
  });

  it("does not report a failure after unmount", async () => {
    const d = deferred<string>();
    const onError = vi.fn();
    const { unmount } = renderHook(() => useLoadOnce(() => d.promise, onError));
    unmount();
    await act(async () => {
      d.reject(new Error("late"));
    });
    expect(onError).not.toHaveBeenCalled();
  });

  it("renders nothing more when the answer comes after unmount", async () => {
    const d = deferred<string>();
    let renders = 0;
    const { result, unmount } = renderHook(() => {
      renders++;
      return useLoadOnce(() => d.promise);
    });
    const before = renders;
    unmount();
    await act(async () => {
      d.resolve("late");
    });
    expect(renders).toBe(before);
    expect(result.current[0]).toBeUndefined();
  });
});
