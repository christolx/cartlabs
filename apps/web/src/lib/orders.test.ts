import { describe, expect, it } from "vitest";
import { needsSellerAction } from "./orders";

describe("needsSellerAction", () => {
  it("flags paid, processing, and shipped orders", () => {
    expect(needsSellerAction({ status: "paid" })).toBe(true);
    expect(needsSellerAction({ status: "processing" })).toBe(true);
    expect(needsSellerAction({ status: "shipped" })).toBe(true);
  });

  it("ignores settled and unpaid orders", () => {
    expect(needsSellerAction({ status: "delivered" })).toBe(false);
    expect(needsSellerAction({ status: "cancelled" })).toBe(false);
    expect(needsSellerAction({ status: "pending_payment" })).toBe(false);
  });
});
