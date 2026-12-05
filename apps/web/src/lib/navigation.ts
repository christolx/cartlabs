import type { components } from "@/lib/api/schema";

type Role = components["schemas"]["Role"];

export type NavLink = readonly [label: string, href: string];

/** Workspace links per role, as labelled in the site header. */
export const roleNavLinks: Record<Role, readonly NavLink[]> = {
  buyer: [
    ["Cart", "/cart"],
    ["Purchases", "/purchases"],
    ["Notifications", "/notifications"],
  ],
  seller: [
    ["Dashboard", "/seller"],
    ["Store", "/seller/store"],
    ["Products", "/seller/products"],
    ["Orders", "/seller/orders"],
    ["Notifications", "/notifications"],
  ],
  admin: [
    ["Overview", "/admin"],
    ["Stores", "/admin/stores"],
    ["Products", "/admin/products"],
    ["Users", "/admin/users"],
    ["Audit", "/admin/audit"],
  ],
};

/** Labels the in-page workspace nav shows instead of the header label. */
const workspaceLabelOverrides: Readonly<Record<string, string>> = {
  "/seller": "Home",
};

/** Workspace links per role, as labelled in the in-page workspace nav. */
export function workspaceNavLinks(role: Role): readonly NavLink[] {
  return roleNavLinks[role].map(
    ([label, href]) => [workspaceLabelOverrides[href] ?? label, href] as const,
  );
}
