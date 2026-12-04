// @vitest-environment jsdom
import { EditorState, type Extension } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { type CodeMirrorOptions, useCodeMirror } from "@/hooks/use-code-mirror";

afterEach(cleanup);

const NO_EXTENSIONS: Extension[] = [];

function Host(options: CodeMirrorOptions) {
  const host = useCodeMirror(options);
  return <div ref={host} data-testid="host" />;
}

function options(over: Partial<CodeMirrorOptions> = {}): CodeMirrorOptions {
  return {
    doc: "one\ntwo",
    extensions: NO_EXTENSIONS,
    onDocChange: vi.fn(),
    onCursor: vi.fn(),
    onSave: vi.fn(),
    ...over,
  };
}

function view(): EditorView {
  const found = EditorView.findFromDOM(screen.getByTestId("host"));
  if (found == null) throw new Error("no editor is mounted in the host");
  return found;
}

it("mounts an editor holding the document and reports the caret", () => {
  const onCursor = vi.fn();
  render(<Host {...options({ onCursor })} />);

  expect(view().state.doc.toString()).toBe("one\ntwo");
  expect(onCursor).toHaveBeenCalledExactlyOnceWith({ line: 1, col: 1 });
});

it("reports a change to the document and the caret after it", () => {
  const onDocChange = vi.fn();
  const onCursor = vi.fn();
  render(<Host {...options({ onDocChange, onCursor })} />);

  act(() =>
    view().dispatch({ changes: { from: 7, insert: "!" }, selection: { anchor: 8 } }),
  );

  expect(onDocChange).toHaveBeenCalledExactlyOnceWith("one\ntwo!");
  expect(onCursor).toHaveBeenLastCalledWith({ line: 2, col: 5 });
});

it("reports a caret move without reporting a change", () => {
  const onDocChange = vi.fn();
  const onCursor = vi.fn();
  render(<Host {...options({ onDocChange, onCursor })} />);

  act(() => view().dispatch({ selection: { anchor: 5 } }));

  expect(onDocChange).not.toHaveBeenCalled();
  expect(onCursor).toHaveBeenLastCalledWith({ line: 2, col: 2 });
});

it("replaces the document from outside in the same editor, clamping the caret", () => {
  const { rerender } = render(<Host {...options()} />);
  const before = view();
  act(() => before.dispatch({ selection: { anchor: 7 } }));

  rerender(<Host {...options({ doc: "abc" })} />);

  expect(view()).toBe(before);
  expect(view().state.doc.toString()).toBe("abc");
  expect(view().state.selection.main.anchor).toBe(3);
});

it("dispatches nothing when the outside document is what the editor holds", () => {
  const onDocChange = vi.fn();
  const { rerender } = render(<Host {...options({ onDocChange })} />);
  act(() => view().dispatch({ changes: { from: 0, insert: "x" } }));
  onDocChange.mockClear();

  rerender(<Host {...options({ onDocChange, doc: "xone\ntwo" })} />);

  expect(onDocChange).not.toHaveBeenCalled();
});

it("calls the handlers of the latest render", () => {
  const stale = vi.fn();
  const fresh = vi.fn();
  const { rerender } = render(<Host {...options({ onDocChange: stale })} />);

  rerender(<Host {...options({ onDocChange: fresh })} />);
  act(() => view().dispatch({ changes: { from: 0, insert: "x" } }));

  expect(stale).not.toHaveBeenCalled();
  expect(fresh).toHaveBeenCalledOnce();
});

it("saves on Mod-s and prevents the browser's own save", () => {
  const onSave = vi.fn();
  render(<Host {...options({ onSave })} />);
  const event = new KeyboardEvent("keydown", {
    key: "s",
    code: "KeyS",
    ctrlKey: true,
    bubbles: true,
    cancelable: true,
  });

  view().contentDOM.dispatchEvent(event);

  expect(onSave).toHaveBeenCalledOnce();
  expect(event.defaultPrevented).toBe(true);
});

it("rebuilds the editor from the current document when the extensions change", () => {
  const { rerender } = render(<Host {...options()} />);
  const before = view();
  const readOnly = [EditorState.readOnly.of(true)];

  rerender(<Host {...options({ doc: "next", extensions: readOnly })} />);

  expect(view()).not.toBe(before);
  expect(view().state.readOnly).toBe(true);
  expect(view().state.doc.toString()).toBe("next");
  expect(screen.getByTestId("host").children).toHaveLength(1);
});

it("destroys the editor on unmount", () => {
  const { unmount } = render(<Host {...options()} />);
  const host = screen.getByTestId("host");

  unmount();

  expect(host.children).toHaveLength(0);
});
