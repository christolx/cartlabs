import { fireEvent, render, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { ProductGallery } from "./product-gallery";

const images = ["Front", "Back"].map((altText, position) => ({
  id: `image-${position}`,
  url: `/images/${position}.webp`,
  altText,
  position,
}));

it("switches the main image from the thumbnail rail", () => {
  render(<ProductGallery images={images} />);
  expect(screen.getByAltText("Front")).toBeTruthy();

  const second = screen.getByRole("button", { name: "Show image 2 of 2" });
  fireEvent.click(second);

  expect(screen.getByAltText("Back")).toBeTruthy();
  expect(screen.queryByAltText("Front")).toBeNull();
  expect(second.getAttribute("aria-pressed")).toBe("true");
});

it("omits the rail for a single image", () => {
  render(<ProductGallery images={images.slice(0, 1)} />);
  expect(screen.queryByRole("button")).toBeNull();
});
