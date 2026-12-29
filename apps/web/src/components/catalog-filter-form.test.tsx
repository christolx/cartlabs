import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { CatalogFilterForm } from "./catalog-filter-form";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push }) }));

beforeEach(() => push.mockClear());

function renderForm(search: string) {
  render(
    <CatalogFilterForm action="/stores/demo">
      <input name="q" defaultValue={search} />
      <input name="maxPrice" defaultValue="" />
      <button>Apply</button>
    </CatalogFilterForm>,
  );
  fireEvent.click(screen.getByRole("button", { name: "Apply" }));
}

it("navigates with filled filters only and keeps scroll", () => {
  renderForm(" lamp ");
  expect(push).toHaveBeenCalledWith("/stores/demo?q=lamp", { scroll: false });
});

it("drops the query string when every filter is empty", () => {
  renderForm("  ");
  expect(push).toHaveBeenCalledWith("/stores/demo", { scroll: false });
});
