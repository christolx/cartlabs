import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { ReasonForm } from "./reason-form";

describe("ReasonForm", () => {
  it("renders the field constraints and danger action", () => {
    render(
      <ReasonForm
        summary="Suspend"
        description="Sessions end."
        label="Reason"
        name="reason"
        minLength={2}
        danger
        busy={false}
        submitLabel="Confirm suspended"
        onSubmit={() => {}}
      />,
    );
    const field = screen.getByLabelText("Reason");
    expect(field.getAttribute("name")).toBe("reason");
    expect(field.getAttribute("minlength")).toBe("2");
    expect(field.getAttribute("maxlength")).toBe("500");
    expect((field as HTMLTextAreaElement).required).toBe(true);
    const button = screen.getByRole("button", { name: "Confirm suspended" });
    expect(button.className).toBe("button button-danger");
    expect((button as HTMLButtonElement).disabled).toBe(false);
  });

  it("supports optional notes, primary style, busy state and submit", () => {
    const onSubmit = vi.fn((event) => event.preventDefault());
    render(
      <ReasonForm
        summary="Verify"
        description="Updates availability."
        label="Verification note"
        name="note"
        minLength={2}
        required={false}
        danger={false}
        busy
        submitLabel="Confirm verification"
        onSubmit={onSubmit}
      />,
    );
    expect(
      (screen.getByLabelText("Verification note") as HTMLTextAreaElement)
        .required,
    ).toBe(false);
    const button = screen.getByRole("button", { name: "Confirm verification" });
    expect(button.className).toBe("button button-primary");
    expect((button as HTMLButtonElement).disabled).toBe(true);
    fireEvent.submit(button.closest("form")!);
    expect(onSubmit).toHaveBeenCalledOnce();
  });
});
