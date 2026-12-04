import { Component, lazy, type ReactNode, Suspense, useState } from "react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { useConfigDirFile, useSaveConfigDirFile } from "@/queries/use-rucksack";
import type { CodeCursor } from "@/workspace/config-dir-code";
import {
  type DraftMap,
  dropDraft,
  isDirty,
  putDraft,
  takeDraft,
} from "@/workspace/config-dir-draft";
import { languageForPath } from "@/workspace/config-dir-language";
import {
  type ConfigEntry,
  type ConfigSection,
  entryKey,
  SECTION_ACCENT_BG,
  SECTION_LABEL,
} from "@/workspace/config-section";
import { MarkSpinner } from "@/workspace/mark-spinner";

export interface InheritedContext {
  band: ConfigSection;
  blockedReason: string | null;
  onOverride: () => void;
}

const ConfigDirCode = lazy(() => import("@/workspace/config-dir-code"));

export function ConfigDirFileEditor({
  entry,
  drafts,
  onDrafts,
  inherited = null,
  wrap = false,
}: {
  entry: ConfigEntry | null;
  drafts: DraftMap;
  onDrafts: (update: (drafts: DraftMap) => DraftMap) => void;
  inherited?: InheritedContext | null;
  wrap?: boolean;
}) {
  const { data, error, isFetching } = useConfigDirFile(entry);
  const { mutateAsync: saveFile, isPending: saving } = useSaveConfigDirFile();
  const path = entry?.path ?? null;
  const key = entry == null ? null : entryKey(entry);

  const [saveFailure, setSaveFailure] = useState<{
    key: string;
    message: string;
  } | null>(null);
  const [caret, setCaret] = useState<{ key: string; cursor: CodeCursor } | null>(null);
  const saveError = saveFailure?.key === key ? saveFailure.message : null;
  const cursor = caret?.key === key ? caret.cursor : null;

  const stored = data?.text ?? "";
  const readOnly = data?.read_only ?? false;
  const text = takeDraft(drafts, key) ?? stored;
  const dirty = data != null && !readOnly && isDirty(drafts, key);
  const language = languageForPath(path);

  const edit = (next: string) => {
    if (key == null || readOnly) return;
    onDrafts((current) => putDraft(current, key, next, stored));
  };

  const save = async () => {
    if (entry == null || key == null || !dirty || saving) return;
    setSaveFailure(null);
    try {
      await saveFile({ ...entry, text });
      onDrafts((current) => dropDraft(current, key));
    } catch (err) {
      setSaveFailure({
        key,
        message: err instanceof Error ? err.message : "Could not save that file.",
      });
    }
  };

  return (
    <div
      data-testid="config-dir-viewer"
      className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden"
    >
      <div className="flex h-[34px] flex-none items-center gap-2 border-b border-border bg-surface px-3">
        <Breadcrumb entry={entry} />
        {dirty && (
          <span
            className="flex-none text-[10px] leading-none text-attention"
            data-testid="config-dir-file-dirty"
            title="Unsaved — this file has changes that are not on any Machine yet."
          >
            ●
          </span>
        )}
        {data && inherited != null && inherited.blockedReason == null && (
          <Button
            variant="secondary"
            data-testid="config-dir-file-override"
            onClick={inherited.onOverride}
          >
            Override for {SECTION_LABEL[inherited.band]}
          </Button>
        )}
        {data &&
          (readOnly ? (
            <Button
              variant="secondary"
              data-testid="config-dir-file-save"
              disabled
              title={data.read_only_reason ?? undefined}
            >
              read only
            </Button>
          ) : (
            <Button
              variant={dirty ? "primary" : "secondary"}
              data-testid="config-dir-file-save"
              disabled={!dirty || saving}
              onClick={save}
              title={
                inherited != null
                  ? `Inherited by ${SECTION_LABEL[inherited.band]} from ${SECTION_LABEL.shared}. Saving changes it for every Harness.`
                  : undefined
              }
            >
              {saving ? <MarkSpinner /> : "Save"}
            </Button>
          ))}
      </div>

      {saveError && (
        <p
          className="flex-none border-b border-border bg-surface px-3 py-1.5 text-[11px] leading-relaxed text-danger"
          data-testid="config-dir-file-save-error"
        >
          {saveError}
        </p>
      )}

      <div className="min-h-0 flex-1 overflow-hidden bg-well">
        {entry == null ? null : error ? (
          <span
            className="block p-3 text-[11px] text-danger"
            data-testid="config-dir-file-error"
          >
            {error.message}
          </span>
        ) : isFetching && !data ? (
          <MarkSpinner className="m-3 text-[13px] text-dim" />
        ) : data == null ? null : (
          <CodeChunkBoundary
            key={entryKey(entry)}
            fallback={plain(entry.path, text, readOnly, wrap, edit, save)}
          >
            <Suspense fallback={plain(entry.path, text, readOnly, wrap, edit, save)}>
              <ConfigDirCode
                path={entry.path}
                value={text}
                readOnly={readOnly}
                wrap={wrap}
                onChange={edit}
                onSave={save}
                onCursor={(next) => setCaret({ key: entryKey(entry), cursor: next })}
              />
            </Suspense>
          </CodeChunkBoundary>
        )}
      </div>

      {data && (
        <div
          className="flex flex-none items-center gap-2 border-t border-border bg-surface px-3 py-1 text-[10px] text-faint"
          data-testid="config-dir-file-status"
        >
          <span className="min-w-0 flex-1" />
          {cursor && (
            <>
              <span className="flex-none tabular-nums">
                Ln {cursor.line}, Col {cursor.col}
              </span>
              <span className="flex-none" aria-hidden="true">
                ·
              </span>
            </>
          )}
          <span className="flex-none">{language}</span>
        </div>
      )}
    </div>
  );
}

function Breadcrumb({ entry }: { entry: ConfigEntry | null }) {
  if (entry == null) {
    return (
      <span className="min-w-0 flex-1 truncate text-[11px] text-faint">
        no file open
      </span>
    );
  }
  const { path, section } = entry;
  const cut = path.lastIndexOf("/") + 1;
  return (
    <span
      className="flex min-w-0 flex-1 items-center gap-2"
      data-testid="config-dir-file-breadcrumb"
    >
      <span
        aria-hidden="true"
        className={cn("h-3 w-[3px] flex-none rounded-full", SECTION_ACCENT_BG[section])}
      />
      <span className="flex-none text-[10px] uppercase tracking-[.08em] text-mid">
        {SECTION_LABEL[section]}
      </span>
      <span aria-hidden="true" className="flex-none text-[11px] text-faint">
        /
      </span>
      <span className="min-w-0 flex-1 truncate text-[11px]" title={path}>
        {cut > 0 && <span className="text-faint">{path.slice(0, cut)}</span>}
        <span className="text-bright">{path.slice(cut)}</span>
      </span>
    </span>
  );
}

function plain(
  path: string,
  value: string,
  readOnly: boolean,
  wrap: boolean,
  onChange: (text: string) => void,
  onSave: () => void,
) {
  return (
    <PlainTextEditor
      path={path}
      value={value}
      readOnly={readOnly}
      wrap={wrap}
      onChange={onChange}
      onSave={onSave}
    />
  );
}

function PlainTextEditor({
  path,
  value,
  readOnly,
  wrap,
  onChange,
  onSave,
}: {
  path: string;
  value: string;
  readOnly: boolean;
  wrap: boolean;
  onChange: (text: string) => void;
  onSave: () => void;
}) {
  if (readOnly) {
    return (
      <pre
        data-testid="config-dir-file-text"
        data-plain="true"
        className={cn(
          "h-full overflow-auto p-3 font-mono text-[11px] leading-relaxed text-mid",
          wrap ? "whitespace-pre-wrap break-words" : "whitespace-pre",
        )}
      >
        {value}
      </pre>
    );
  }
  return (
    <textarea
      data-testid="config-dir-file-text"
      data-plain="true"
      aria-label={`Contents of ${path}`}
      value={value}
      spellCheck={false}
      autoCapitalize="off"
      autoCorrect="off"
      onChange={(event) => onChange(event.target.value)}
      onKeyDown={(event) => {
        if ((event.metaKey || event.ctrlKey) && event.key === "s") {
          event.preventDefault();
          onSave();
        }
      }}
      className={cn(
        "h-full w-full resize-none overflow-auto bg-transparent p-3 font-mono text-[11px] leading-relaxed text-mid outline-none",
        wrap ? "whitespace-pre-wrap break-words" : "whitespace-pre",
      )}
    />
  );
}

class CodeChunkBoundary extends Component<
  { fallback: ReactNode; children: ReactNode },
  { failed: boolean }
> {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  render() {
    return this.state.failed ? this.props.fallback : this.props.children;
  }
}
