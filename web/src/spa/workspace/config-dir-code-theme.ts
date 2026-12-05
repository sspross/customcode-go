import { HighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { EditorView } from "@codemirror/view";
import { type Tag, tags as t } from "@lezer/highlight";

const CODE_FONT_SIZE = "12px";
const CODE_LINE_HEIGHT = "1.6";

export const CODE_THEME_SPEC: Record<string, Record<string, string>> = {
  "&": {
    color: "var(--mid)",
    backgroundColor: "var(--well)",
    height: "100%",
    fontSize: CODE_FONT_SIZE,
  },
  "&.cm-focused": { outline: "none" },
  ".cm-scroller": {
    fontFamily: "var(--font-mono)",
    lineHeight: CODE_LINE_HEIGHT,
  },
  ".cm-content": {
    caretColor: "var(--bright)",
    padding: "8px 0",
  },
  ".cm-cursor, .cm-dropCursor": { borderLeftColor: "var(--bright)" },
  "&.cm-focused .cm-cursor": { borderLeftColor: "var(--bright)" },
  "&.cm-focused .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection":
    { backgroundColor: "var(--selection)" },
  ".cm-activeLine": { backgroundColor: "var(--selected)" },
  ".cm-gutters": {
    backgroundColor: "var(--well)",
    color: "var(--faint)",
    borderRight: "1px solid var(--border)",
  },
  ".cm-lineNumbers .cm-gutterElement": { padding: "0 8px 0 12px" },
  ".cm-activeLineGutter": {
    backgroundColor: "var(--selected)",
    color: "var(--dim)",
  },
  ".cm-foldPlaceholder": {
    backgroundColor: "var(--raised)",
    border: "1px solid var(--edge)",
    color: "var(--dim)",
  },
  "&.cm-focused .cm-matchingBracket, .cm-matchingBracket": {
    backgroundColor: "transparent",
    color: "var(--bright)",
    borderBottom: "1px solid var(--primary-edge)",
  },
  "&.cm-focused .cm-nonmatchingBracket, .cm-nonmatchingBracket": {
    color: "var(--danger)",
  },
  ".cm-searchMatch": {
    backgroundColor: "var(--selection)",
    outline: "1px solid var(--primary-edge)",
  },
  ".cm-searchMatch.cm-searchMatch-selected": {
    backgroundColor: "var(--primary)",
    color: "var(--primary-foreground)",
  },
  ".cm-selectionMatch": { backgroundColor: "var(--hover)" },
  ".cm-panels": {
    backgroundColor: "var(--surface)",
    color: "var(--mid)",
    fontSize: "11px",
  },
  ".cm-panels.cm-panels-top": { borderBottom: "1px solid var(--border)" },
  ".cm-panels.cm-panels-bottom": { borderTop: "1px solid var(--border)" },
  ".cm-panel.cm-search": { padding: "6px 8px" },
  ".cm-panel.cm-search label": { color: "var(--faint)" },
  ".cm-panel input, .cm-panel input[type=text]": {
    backgroundColor: "var(--well)",
    color: "var(--bright)",
    border: "1px solid var(--edge)",
    borderRadius: "6px",
    padding: "2px 6px",
    fontFamily: "var(--font-mono)",
  },
  ".cm-panel input:focus": {
    outline: "none",
    borderColor: "var(--primary-edge)",
  },
  ".cm-panel button, .cm-panel.cm-search button[name=close]": {
    backgroundColor: "var(--raised)",
    backgroundImage: "none",
    color: "var(--mid)",
    border: "1px solid var(--edge)",
    borderRadius: "6px",
    padding: "2px 8px",
    cursor: "pointer",
  },
  ".cm-panel button:hover": {
    backgroundColor: "var(--hover)",
    color: "var(--bright)",
  },
  ".cm-tooltip": {
    backgroundColor: "var(--surface)",
    color: "var(--mid)",
    border: "1px solid var(--edge)",
    borderRadius: "8px",
  },
  ".cm-placeholder": { color: "var(--faint)" },
};

interface CodeTagStyle {
  readonly tag: Tag | readonly Tag[];
  readonly color?: string;
  readonly fontWeight?: string;
  readonly fontStyle?: string;
  readonly textDecoration?: string;
}

export const CODE_HIGHLIGHT_SPEC: readonly CodeTagStyle[] = [
  { tag: [t.heading, t.strong], color: "var(--bright)", fontWeight: "600" },
  {
    tag: [
      t.propertyName,
      t.typeName,
      t.className,
      t.namespace,
      t.definition(t.variableName),
      t.function(t.definition(t.variableName)),
    ],
    color: "var(--bright)",
  },
  { tag: t.emphasis, fontStyle: "italic" },
  { tag: t.strikethrough, textDecoration: "line-through" },
  {
    tag: [
      t.keyword,
      t.controlKeyword,
      t.definitionKeyword,
      t.moduleKeyword,
      t.operatorKeyword,
      t.self,
      t.atom,
      t.bool,
      t.null,
      t.standard(t.name),
    ],
    color: "var(--working)",
  },
  { tag: [t.link, t.url], color: "var(--working)", textDecoration: "underline" },
  {
    tag: [t.string, t.special(t.string), t.regexp, t.monospace],
    color: "var(--ok)",
  },
  {
    tag: [t.number, t.integer, t.float, t.unit, t.escape, t.character],
    color: "var(--attention)",
  },
  {
    tag: [t.comment, t.lineComment, t.blockComment, t.docComment, t.meta],
    color: "var(--faint)",
    fontStyle: "italic",
  },
  { tag: [t.processingInstruction, t.contentSeparator], color: "var(--faint)" },
  { tag: [t.quote, t.list], color: "var(--muted)" },
  {
    tag: [t.punctuation, t.separator, t.bracket, t.operator, t.derefOperator],
    color: "var(--dim)",
  },
  { tag: t.invalid, color: "var(--danger)" },
];

export const configDirCodeTheme = EditorView.theme(CODE_THEME_SPEC);

export const configDirHighlightStyle = HighlightStyle.define([...CODE_HIGHLIGHT_SPEC]);

export const configDirCodeLook = [
  configDirCodeTheme,
  syntaxHighlighting(configDirHighlightStyle),
];
