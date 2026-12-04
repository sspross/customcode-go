// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { ConfigDirEditorSheet } from "@/workspace/config-dir-sheet";

afterEach(cleanup);

function renderSheet(onBack: () => void) {
  render(
    <ConfigDirEditorSheet path="skills/demo/SKILL.md" onBack={onBack}>
      <input data-testid="field" />
      <p data-testid="prose">body</p>
    </ConfigDirEditorSheet>,
  );
}

it("goes back on Escape and claims the key ahead of the view below", () => {
  const onBack = vi.fn();
  const bubbled = vi.fn((event: KeyboardEvent) => event.defaultPrevented);
  window.addEventListener("keydown", bubbled);
  renderSheet(onBack);

  fireEvent.keyDown(screen.getByTestId("prose"), { key: "Escape" });
  window.removeEventListener("keydown", bubbled);

  expect(onBack).toHaveBeenCalledOnce();
  expect(bubbled).toHaveReturnedWith(true);
});

it("leaves Escape to a form field", () => {
  const onBack = vi.fn();
  renderSheet(onBack);

  const unclaimed = fireEvent.keyDown(screen.getByTestId("field"), { key: "Escape" });

  expect(onBack).not.toHaveBeenCalled();
  expect(unclaimed).toBe(true);
});

it("ignores other keys", () => {
  const onBack = vi.fn();
  renderSheet(onBack);

  fireEvent.keyDown(screen.getByTestId("prose"), { key: "Enter" });

  expect(onBack).not.toHaveBeenCalled();
});

it("stops listening once it is closed", () => {
  const onBack = vi.fn();
  renderSheet(onBack);
  cleanup();

  fireEvent.keyDown(document.body, { key: "Escape" });

  expect(onBack).not.toHaveBeenCalled();
});

it("goes back from the button and names the file", () => {
  const onBack = vi.fn();
  renderSheet(onBack);

  fireEvent.click(screen.getByTestId("config-dir-sheet-back"));

  expect(onBack).toHaveBeenCalledOnce();
  expect(screen.getByTitle("skills/demo/SKILL.md").textContent).toBe("SKILL.md");
});
