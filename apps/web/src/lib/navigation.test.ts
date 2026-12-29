import { describe, expect, it } from "vitest";
import { roleNavLinks } from "./navigation";

describe("roleNavLinks", () => {
  it("labels the seller root as Dashboard in the header", () => {
    expect(roleNavLinks.seller[0]).toEqual(["Dashboard", "/seller"]);
  });
});
