// @vitest-environment jsdom
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { MarkSpinner } from "@/workspace/mark-spinner";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

it("turns the mark one step every 200 ms and starts over after four", () => {
  render(<MarkSpinner />);
  const spinner = screen.getByLabelText("Loading");
  const seen = [spinner.textContent];

  for (let step = 0; step < 4; step += 1) {
    act(() => vi.advanceTimersByTime(200));
    seen.push(spinner.textContent);
  }

  expect(seen).toEqual(["◧", "◩", "◨", "◪", "◧"]);
});
