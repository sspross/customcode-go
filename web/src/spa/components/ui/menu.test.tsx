// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { Menu } from "@/components/ui/menu";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function stubMenuSize(width: number, height: number): void {
  vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(width);
  vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(height);
}

it("closes on Escape and keeps the key from the view behind it", () => {
  const onClose = vi.fn();
  render(<Menu x={10} y={10} items={[]} onClose={onClose} />);

  const unclaimed = fireEvent.keyDown(document.body, { key: "Escape" });

  expect(onClose).toHaveBeenCalledOnce();
  expect(unclaimed).toBe(false);
});

it("runs the picked item", () => {
  const onPick = vi.fn();
  render(
    <Menu x={10} y={10} items={[{ label: "Rename", onPick }]} onClose={vi.fn()} />,
  );

  fireEvent.click(screen.getByRole("menuitem", { name: "Rename" }));

  expect(onPick).toHaveBeenCalledOnce();
});

it("pulls a menu opened at the viewport corner back inside by its measured size", () => {
  stubMenuSize(200, 120);

  render(
    <Menu
      x={window.innerWidth}
      y={window.innerHeight}
      items={[]}
      onClose={vi.fn()}
      testId="menu"
    />,
  );

  const menu = screen.getByTestId("menu");
  expect(Number.parseFloat(menu.style.left)).toBeLessThanOrEqual(
    window.innerWidth - 200,
  );
  expect(Number.parseFloat(menu.style.top)).toBeLessThanOrEqual(
    window.innerHeight - 120,
  );
});
