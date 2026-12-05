import { closeBrackets, closeBracketsKeymap } from "@codemirror/autocomplete";
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import { json } from "@codemirror/lang-json";
import { markdown } from "@codemirror/lang-markdown";
import { python } from "@codemirror/lang-python";
import { bracketMatching } from "@codemirror/language";
import { search, searchKeymap } from "@codemirror/search";
import { EditorState, type Extension } from "@codemirror/state";
import {
  drawSelection,
  dropCursor,
  EditorView,
  highlightActiveLine,
  highlightActiveLineGutter,
  highlightSpecialChars,
  keymap,
  lineNumbers,
} from "@codemirror/view";
import { useMemo } from "react";
import { type CodeMirrorCursor, useCodeMirror } from "@/hooks/use-code-mirror";
import { configDirCodeLook } from "@/workspace/config-dir-code-theme";
import {
  type LanguageName,
  languageForPath,
  wrapsLines,
} from "@/workspace/config-dir-language";

export type CodeCursor = CodeMirrorCursor;

export interface ConfigDirCodeProps {
  path: string;
  value: string;
  readOnly: boolean;
  onChange: (text: string) => void;
  onSave: () => void;
  onCursor: (cursor: CodeCursor) => void;
  wrap?: boolean;
}

function languageExtensions(language: LanguageName, wrap: boolean): Extension[] {
  const wrapping = wrapsLines(language, wrap) ? [EditorView.lineWrapping] : [];
  switch (language) {
    case "markdown":
      return [markdown(), ...wrapping];
    case "json":
      return [json(), closeBrackets(), keymap.of(closeBracketsKeymap), ...wrapping];
    case "python":
      return [python(), ...wrapping];
    default:
      return wrapping;
  }
}

export default function ConfigDirCode({
  path,
  value,
  readOnly,
  onChange,
  onSave,
  onCursor,
  wrap = false,
}: ConfigDirCodeProps) {
  const language = languageForPath(path);

  const extensions = useMemo(
    () => [
      lineNumbers(),
      highlightActiveLineGutter(),
      highlightActiveLine(),
      highlightSpecialChars(),
      history(),
      drawSelection(),
      dropCursor(),
      bracketMatching(),
      search({ top: true }),
      keymap.of([...defaultKeymap, ...historyKeymap, ...searchKeymap]),
      ...languageExtensions(language, wrap),
      ...configDirCodeLook,
      EditorState.readOnly.of(readOnly),
      EditorView.editable.of(!readOnly),
      EditorView.contentAttributes.of({ "aria-label": `Contents of ${path}` }),
    ],
    [path, language, readOnly, wrap],
  );

  const host = useCodeMirror({
    doc: value,
    extensions,
    onDocChange: onChange,
    onCursor,
    onSave,
  });

  return (
    <div
      ref={host}
      data-testid="config-dir-file-text"
      data-language={language}
      className="h-full min-h-0 w-full overflow-hidden"
    />
  );
}
