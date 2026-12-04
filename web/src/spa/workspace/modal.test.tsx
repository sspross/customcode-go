// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { Modal } from "@/workspace/modal";

afterEach(cleanup);

it("closes on Escape and keeps the key from the view behind it", () => {
  const onClose = vi.fn();
  render(
    <Modal title="Link a Machine" onClose={onClose}>
      <input data-testid="field" />
    </Modal>,
  );

  const unclaimed = fireEvent.keyDown(screen.getByTestId("field"), { key: "Escape" });

  expect(onClose).toHaveBeenCalledOnce();
  expect(unclaimed).toBe(false);
});

it("stays open on any other key", () => {
  const onClose = vi.fn();
  render(
    <Modal title="Link a Machine" onClose={onClose}>
      body
    </Modal>,
  );

  fireEvent.keyDown(document.body, { key: "Enter" });

  expect(onClose).not.toHaveBeenCalled();
});
