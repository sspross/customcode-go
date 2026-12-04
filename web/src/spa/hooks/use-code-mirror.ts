import { EditorState, type Extension } from "@codemirror/state";
import { EditorView, keymap } from "@codemirror/view";
import { type RefObject, useEffect, useRef } from "react";

export interface CodeMirrorCursor {
  line: number;
  col: number;
}

export interface CodeMirrorOptions {
  doc: string;
  extensions: readonly Extension[];
  onDocChange: (doc: string) => void;
  onCursor: (cursor: CodeMirrorCursor) => void;
  onSave: () => void;
}

function cursorOf(state: EditorState): CodeMirrorCursor {
  const head = state.selection.main.head;
  const line = state.doc.lineAt(head);
  return { line: line.number, col: head - line.from + 1 };
}

export function useCodeMirror({
  doc,
  extensions,
  onDocChange,
  onCursor,
  onSave,
}: CodeMirrorOptions): RefObject<HTMLDivElement | null> {
  const host = useRef<HTMLDivElement | null>(null);
  const view = useRef<EditorView | null>(null);
  const latest = useRef({ doc, onDocChange, onCursor, onSave });
  latest.current = { doc, onDocChange, onCursor, onSave };

  useEffect(() => {
    const parent = host.current;
    if (parent == null) return;

    const saveBindingAheadOfTheCallersKeymaps = keymap.of([
      {
        key: "Mod-s",
        preventDefault: true,
        run: () => {
          latest.current.onSave();
          return true;
        },
      },
    ]);

    const editor = new EditorView({
      state: EditorState.create({
        doc: latest.current.doc,
        extensions: [
          saveBindingAheadOfTheCallersKeymaps,
          ...extensions,
          EditorView.updateListener.of((update) => {
            if (update.docChanged)
              latest.current.onDocChange(update.state.doc.toString());
            if (update.docChanged || update.selectionSet)
              latest.current.onCursor(cursorOf(update.state));
          }),
        ],
      }),
      parent,
    });
    view.current = editor;
    latest.current.onCursor(cursorOf(editor.state));

    return () => {
      editor.destroy();
      view.current = null;
    };
  }, [extensions]);

  useEffect(() => {
    const editor = view.current;
    if (editor == null) return;
    if (editor.state.doc.toString() === doc) return;
    editor.dispatch({
      changes: { from: 0, to: editor.state.doc.length, insert: doc },
      selection: {
        anchor: Math.min(editor.state.selection.main.anchor, doc.length),
      },
    });
  }, [doc]);

  return host;
}
