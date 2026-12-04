// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { Toast, useToast } from "@/workspace/toast";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

function Harness({ message }: { message: string }) {
  const { toast, showToast } = useToast();
  return (
    <>
      <button type="button" onClick={() => showToast(message)}>
        show
      </button>
      <Toast message={toast} />
    </>
  );
}

it("shows a toast and takes it away after 2.2 seconds", () => {
  render(<Harness message="Copied" />);
  expect(screen.queryByRole("status")).toBeNull();

  fireEvent.click(screen.getByText("show"));
  expect(screen.getByRole("status").textContent).toBe("Copied");

  act(() => vi.advanceTimersByTime(2199));
  expect(screen.getByRole("status").textContent).toBe("Copied");

  act(() => vi.advanceTimersByTime(1));
  expect(screen.queryByRole("status")).toBeNull();
});

it("gives a toast shown over another the full time", () => {
  const { rerender } = render(<Harness message="First" />);
  fireEvent.click(screen.getByText("show"));
  act(() => vi.advanceTimersByTime(2000));

  rerender(<Harness message="Second" />);
  fireEvent.click(screen.getByText("show"));
  act(() => vi.advanceTimersByTime(2000));

  expect(screen.getByRole("status").textContent).toBe("Second");
});
