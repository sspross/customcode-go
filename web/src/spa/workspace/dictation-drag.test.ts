import { expect, it } from "vitest";
import { draggedOffset } from "./dictation-drag";

it("moves the panel by the drag distance from where the drag started", () => {
  expect(draggedOffset({ x: 10, y: 40 }, { x: -25, y: 100 })).toEqual({
    x: -15,
    y: 140,
  });
});

it("never lets the panel's header leave through the top edge", () => {
  expect(draggedOffset({ x: 0, y: 30 }, { x: 0, y: -200 })).toEqual({ x: 0, y: 0 });
});
