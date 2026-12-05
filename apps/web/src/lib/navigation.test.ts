import { describe, expect, it } from "vitest";
import { roleNavLinks, workspaceNavLinks } from "./navigation";

describe("roleNavLinks", () => {
  it("labels the seller root as Dashboard in the header", () => {
    expect(roleNavLinks.seller[0]).toEqual(["Dashboard", "/seller"]);
  });
});

describe("workspaceNavLinks", () => {
  it("labels the seller root as Home and keeps the other links", () => {
    expect(workspaceNavLinks("seller")).toEqual([
      ["Home", "/seller"],
      ["Store", "/seller/store"],
      ["Products", "/seller/products"],
      ["Orders", "/seller/orders"],
      ["Notifications", "/notifications"],
    ]);
  });

  it("matches the header links for roles without overrides", () => {
    expect(workspaceNavLinks("buyer")).toEqual(roleNavLinks.buyer);
    expect(workspaceNavLinks("admin")).toEqual(roleNavLinks.admin);
  });
});
