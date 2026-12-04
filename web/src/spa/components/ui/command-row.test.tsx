// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { CommandRow } from "@/components/ui/command-row";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("copies the command and shows the check mark for a moment", async () => {
  const writeText = vi.fn().mockResolvedValue(undefined);
  vi.stubGlobal("navigator", { clipboard: { writeText } });
  render(<CommandRow command="uv run outpost" />);
  const button = screen.getByTestId("copy-uv");
  expect(button.textContent).toBe("⧉");

  fireEvent.click(button);
  await act(async () => {});

  expect(writeText).toHaveBeenCalledExactlyOnceWith("uv run outpost");
  expect(button.textContent).toBe("✓");

  act(() => vi.advanceTimersByTime(1500));

  expect(button.textContent).toBe("⧉");
});

it("drops the check mark when the first copy's moment ends, though a second copy landed within it", async () => {
  const writeText = vi.fn().mockResolvedValue(undefined);
  vi.stubGlobal("navigator", { clipboard: { writeText } });
  render(<CommandRow command="uv run outpost" />);
  const button = screen.getByTestId("copy-uv");

  fireEvent.click(button);
  await act(async () => {});
  act(() => vi.advanceTimersByTime(1000));
  fireEvent.click(button);
  await act(async () => {});

  expect(writeText).toHaveBeenCalledTimes(2);
  expect(button.textContent).toBe("✓");

  act(() => vi.advanceTimersByTime(499));
  expect(button.textContent).toBe("✓");

  act(() => vi.advanceTimersByTime(1));
  expect(button.textContent).toBe("⧉");
});
