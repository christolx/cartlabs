import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { clearResourceCache, useResource } from "./use-resource";

describe("useResource", () => {
  it("defers the first load until after mount", async () => {
    vi.useFakeTimers();
    try {
      const fetcher = vi.fn().mockResolvedValue("value");
      const { result } = renderHook(() => useResource(fetcher, "Failed."));
      expect(fetcher).not.toHaveBeenCalled();
      expect(result.current).toMatchObject({
        data: null,
        error: "",
        loaded: false,
      });
      await act(async () => {
        await vi.runAllTimersAsync();
      });
      expect(fetcher).toHaveBeenCalledTimes(1);
      expect(result.current).toMatchObject({ data: "value", loaded: true });
    } finally {
      vi.useRealTimers();
    }
  });

  it("does not load when unmounted before the deferred start", () => {
    vi.useFakeTimers();
    try {
      const fetcher = vi.fn().mockResolvedValue("value");
      const { unmount } = renderHook(() => useResource(fetcher, "Failed."));
      unmount();
      vi.runAllTimers();
      expect(fetcher).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });

  it("marks a null result as loaded", async () => {
    const fetcher = vi.fn().mockResolvedValue(null);
    const { result } = renderHook(() => useResource(fetcher, "Failed."));
    await waitFor(() => expect(result.current.loaded).toBe(true));
    expect(result.current.data).toBeNull();
  });

  it("reports error messages and clears them on reload", async () => {
    const fetcher = vi
      .fn()
      .mockRejectedValueOnce(new Error("Server down."))
      .mockRejectedValueOnce("not an error")
      .mockResolvedValueOnce(3);
    const { result } = renderHook(() => useResource(fetcher, "Failed."));
    await waitFor(() => expect(result.current.error).toBe("Server down."));
    expect(result.current.loaded).toBe(false);

    await act(() => result.current.reload());
    expect(result.current.error).toBe("Failed.");

    await act(() => result.current.reload());
    expect(result.current).toMatchObject({ data: 3, error: "", loaded: true });
  });

  it("keeps the previous data when a reload fails", async () => {
    const fetcher = vi
      .fn()
      .mockResolvedValueOnce("first")
      .mockRejectedValueOnce(new Error("Gone."));
    const { result } = renderHook(() => useResource(fetcher, "Failed."));
    await waitFor(() => expect(result.current.data).toBe("first"));
    await act(() => result.current.reload());
    expect(result.current).toMatchObject({
      data: "first",
      error: "Gone.",
      loaded: true,
    });
  });

  it("calls onSuccess with each loaded value", async () => {
    const fetcher = vi.fn().mockResolvedValue({ total: 2 });
    const onSuccess = vi.fn();
    const { result } = renderHook(() =>
      useResource(fetcher, "Failed.", onSuccess),
    );
    await waitFor(() => expect(onSuccess).toHaveBeenCalledWith({ total: 2 }));
    await act(() => result.current.reload());
    expect(onSuccess).toHaveBeenCalledTimes(2);
  });

  it("does not call onSuccess when loading fails", async () => {
    const onSuccess = vi.fn();
    const { result } = renderHook(() =>
      useResource(() => Promise.reject(new Error("x")), "Failed.", onSuccess),
    );
    await waitFor(() => expect(result.current.error).toBe("x"));
    expect(onSuccess).not.toHaveBeenCalled();
  });

  it("supports local updates through setData", async () => {
    const fetcher = vi.fn<() => Promise<number[]>>().mockResolvedValue([1, 2]);
    const { result } = renderHook(() => useResource(fetcher, "Failed."));
    await waitFor(() => expect(result.current.data).toEqual([1, 2]));
    act(() => result.current.setData((current) => [...(current ?? []), 3]));
    expect(result.current.data).toEqual([1, 2, 3]);
  });

  it("reloads when the fetcher identity changes", async () => {
    const first = vi.fn().mockResolvedValue("a");
    const second = vi.fn().mockResolvedValue("b");
    const { result, rerender } = renderHook(
      ({ fetcher }) => useResource(fetcher, "Failed."),
      { initialProps: { fetcher: first } },
    );
    await waitFor(() => expect(result.current.data).toBe("a"));
    rerender({ fetcher: second });
    await waitFor(() => expect(result.current.data).toBe("b"));
    expect(first).toHaveBeenCalledTimes(1);
  });
});

describe("useResource cache", () => {
  afterEach(clearResourceCache);

  it("shows the previous value at once, then refreshes it", async () => {
    const first = renderHook(() =>
      useResource(() => Promise.resolve("old"), "Failed.", undefined, "key"),
    );
    await waitFor(() => expect(first.result.current.data).toBe("old"));
    first.unmount();

    const fetcher = vi.fn().mockResolvedValue("new");
    const { result } = renderHook(() =>
      useResource(fetcher, "Failed.", undefined, "key"),
    );
    expect(result.current).toMatchObject({ data: "old", loaded: true });
    await waitFor(() => expect(result.current.data).toBe("new"));
  });

  it("forgets every value when cleared", async () => {
    const first = renderHook(() =>
      useResource(() => Promise.resolve("old"), "Failed.", undefined, "key"),
    );
    await waitFor(() => expect(first.result.current.data).toBe("old"));
    first.unmount();
    clearResourceCache();

    const { result } = renderHook(() =>
      useResource(() => new Promise(() => {}), "Failed.", undefined, "key"),
    );
    expect(result.current).toMatchObject({ data: null, loaded: false });
  });

  it("keeps a local update made while a reload is running", async () => {
    let finish: (value: string) => void = () => {};
    const fetcher = vi
      .fn()
      .mockResolvedValueOnce("first")
      .mockImplementationOnce(
        () => new Promise((resolve) => (finish = resolve)),
      );
    const { result } = renderHook(() => useResource(fetcher, "Failed."));
    await waitFor(() => expect(result.current.data).toBe("first"));

    let reload = Promise.resolve();
    act(() => {
      reload = result.current.reload();
    });
    act(() => result.current.setData("edited"));
    await act(async () => {
      finish("stale");
      await reload;
    });
    expect(result.current.data).toBe("edited");
  });
});
