// @vitest-environment jsdom
import { EditorView } from "@codemirror/view";
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import ConfigDirCode, { type ConfigDirCodeProps } from "@/workspace/config-dir-code";

afterEach(cleanup);

function props(over: Partial<ConfigDirCodeProps> = {}): ConfigDirCodeProps {
  return {
    path: "CLAUDE.md",
    value: "first line\nsecond",
    readOnly: false,
    onChange: vi.fn(),
    onSave: vi.fn(),
    onCursor: vi.fn(),
    ...over,
  };
}

function editor(): EditorView {
  const view = EditorView.findFromDOM(screen.getByTestId("config-dir-file-text"));
  if (view == null) throw new Error("no editor is mounted in the host");
  return view;
}

function pressSave(view: EditorView): KeyboardEvent {
  const event = new KeyboardEvent("keydown", {
    key: "s",
    code: "KeyS",
    ctrlKey: true,
    bubbles: true,
    cancelable: true,
  });
  view.contentDOM.dispatchEvent(event);
  return event;
}

it("shows the file's text and reports the caret on mount", () => {
  const onCursor = vi.fn();
  render(<ConfigDirCode {...props({ onCursor })} />);

  expect(editor().state.doc.toString()).toBe("first line\nsecond");
  expect(onCursor).toHaveBeenLastCalledWith({ line: 1, col: 1 });
  expect(screen.getByTestId("config-dir-file-text").dataset.language).toBe("markdown");
  expect(screen.getByLabelText("Contents of CLAUDE.md")).toBeTruthy();
});

it("reports an edit and the caret behind it", () => {
  const onChange = vi.fn();
  const onCursor = vi.fn();
  render(<ConfigDirCode {...props({ onChange, onCursor })} />);

  act(() =>
    editor().dispatch({
      changes: { from: 17, insert: "!" },
      selection: { anchor: 18 },
    }),
  );

  expect(onChange).toHaveBeenCalledExactlyOnceWith("first line\nsecond!");
  expect(onCursor).toHaveBeenLastCalledWith({ line: 2, col: 8 });
});

it("takes a new value from outside without rebuilding the editor", () => {
  const onChange = vi.fn();
  const { rerender } = render(<ConfigDirCode {...props({ onChange })} />);
  const before = editor();

  rerender(<ConfigDirCode {...props({ onChange, value: "reverted" })} />);

  expect(editor()).toBe(before);
  expect(editor().state.doc.toString()).toBe("reverted");
});

it("calls the latest handlers, not the ones it was built with", () => {
  const stale = vi.fn();
  const fresh = vi.fn();
  const { rerender } = render(<ConfigDirCode {...props({ onChange: stale })} />);

  rerender(<ConfigDirCode {...props({ onChange: fresh })} />);
  act(() => editor().dispatch({ changes: { from: 0, insert: "x" } }));

  expect(stale).not.toHaveBeenCalled();
  expect(fresh).toHaveBeenCalledExactlyOnceWith("xfirst line\nsecond");
});

it("saves on the save chord and keeps the key from the browser", () => {
  const onSave = vi.fn();
  render(<ConfigDirCode {...props({ onSave })} />);

  const event = pressSave(editor());

  expect(onSave).toHaveBeenCalledOnce();
  expect(event.defaultPrevented).toBe(true);
});

it("rebuilds the editor for another file, so undo cannot reach the previous text", () => {
  const { rerender } = render(<ConfigDirCode {...props()} />);
  const before = editor();

  rerender(<ConfigDirCode {...props({ path: "settings.json", value: "{}" })} />);

  expect(editor()).not.toBe(before);
  expect(editor().state.doc.toString()).toBe("{}");
  expect(screen.getByTestId("config-dir-file-text").children).toHaveLength(1);
});

it("refuses edits to a read-only file", () => {
  render(<ConfigDirCode {...props({ readOnly: true })} />);

  expect(editor().state.readOnly).toBe(true);
  expect(editor().contentDOM.getAttribute("contenteditable")).toBe("false");
});

it("tears the editor down with the component", () => {
  const { unmount } = render(<ConfigDirCode {...props()} />);
  const host = screen.getByTestId("config-dir-file-text");

  unmount();

  expect(host.children).toHaveLength(0);
});
