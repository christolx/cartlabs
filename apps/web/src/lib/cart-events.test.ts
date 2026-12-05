import { describe, expect, it, vi } from "vitest";
import { announceCartQuantity, subscribeCartQuantity } from "./cart-events";

describe("cart events", () => {
  it("delivers announced quantities to subscribers", () => {
    const listener = vi.fn();
    const unsubscribe = subscribeCartQuantity(listener);
    announceCartQuantity(3);
    announceCartQuantity(0);
    unsubscribe();
    expect(listener.mock.calls).toEqual([[3], [0]]);
  });

  it("stops delivering after unsubscribe", () => {
    const listener = vi.fn();
    subscribeCartQuantity(listener)();
    announceCartQuantity(2);
    expect(listener).not.toHaveBeenCalled();
  });

  it("ignores cart events without a numeric quantity", () => {
    const listener = vi.fn();
    const unsubscribe = subscribeCartQuantity(listener);
    window.dispatchEvent(new CustomEvent("cart:updated"));
    window.dispatchEvent(
      new CustomEvent("cart:updated", { detail: { quantity: "2" } }),
    );
    unsubscribe();
    expect(listener).not.toHaveBeenCalled();
  });
});
