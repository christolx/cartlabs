import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { SessionProvider, useSession } from "./session-provider";
import { clearResourceCache, useResource } from "@/lib/use-resource";

const user = { id: "user-1", name: "Buyer", role: "buyer" };

afterEach(() => {
  vi.unstubAllGlobals();
  clearResourceCache();
});

async function cacheCart() {
  const page = renderHook(() =>
    useResource(() => Promise.resolve("empty cart"), "Failed.", undefined, "k"),
  );
  await waitFor(() => expect(page.result.current.loaded).toBe(true));
  page.unmount();
}

function revisitCart() {
  const page = renderHook(() =>
    useResource(() => new Promise(() => {}), "Failed.", undefined, "k"),
  );
  const { data } = page.result.current;
  page.unmount();
  return data;
}

it("drops cached pages after a write but keeps them after a read", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) =>
      Response.json(
        url.endsWith("/auth/refresh") ? { accessToken: "token", user } : {},
      ),
    ),
  );
  const { result } = renderHook(() => useSession(), {
    wrapper: ({ children }) => (
      <SessionProvider demoEnabled={false}>{children}</SessionProvider>
    ),
  });
  await waitFor(() => expect(result.current.status).toBe("authenticated"));
  await cacheCart();

  await act(() => result.current.request("/cart"));
  expect(revisitCart()).toBe("empty cart");

  await act(() => result.current.request("/cart/items/1", { method: "PUT" }));
  expect(revisitCart()).toBeNull();
});
