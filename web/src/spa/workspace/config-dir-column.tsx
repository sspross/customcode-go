import { useMemo, useRef, useState } from "react";
import type { ConfigDirOverride } from "@/api/types";
import { Chip } from "@/components/ui/chip";
import { IconButton } from "@/components/ui/icon-button";
import { Menu, type MenuItem, menuAnchorOf } from "@/components/ui/menu";
import { cn } from "@/lib/utils";
import {
  type ColumnRow,
  type ColumnView,
  columnRows,
  filterColumnRows,
  treeKeyAction,
} from "@/workspace/config-dir-nav";
import {
  CONFIG_SECTIONS,
  type ConfigSection,
  HARNESS_LABEL,
  HARNESS_SECTIONS,
  type HarnessSection,
  SECTION_ACCENT_BG,
  SECTION_ACCENT_BORDER,
  SECTION_ACCENT_TEXT,
  SECTION_LABEL,
  SHARED_SECTION,
} from "@/workspace/config-section";
import { FileIcon, FolderIcon } from "@/workspace/icons";
import type { NewFileMode } from "@/workspace/new-config-dir-file-modal";
import { noMatchMessage } from "@/workspace/rucksack-layout";
import { importedRepoFor } from "@/workspace/skill-sources";

const IMPORTED_TITLE =
  "Imported from a GitHub repository: it belongs to its source and is mirrored from upstream.";

const DEPLOY_OWNED_TITLE =
  "customcode's own: it ships with the server and is rewritten when the server starts.";

const OVERRIDE_TITLE = `This Harness receives this file instead of the ${SECTION_LABEL[SHARED_SECTION]} one of the same path. Every other Harness still receives the ${SECTION_LABEL[SHARED_SECTION]} one.`;

const OVERRIDE_SKILL_TITLE = `This Harness receives this skill instead of the ${SECTION_LABEL[SHARED_SECTION]} skill of the same name. A skill is replaced whole, never merged.`;

export function ConfigDirColumn({
  view,
  filter,
  expandedKeys,
  importedRepos,
  overrideOffers,
  dirtyKeys,
  selectedKey,
  targetPath,
  onPickHarness,
  onPickSection,
  onShowResult,
  showResultRef,
  onBack,
  backRef,
  onAdd,
  onActivate,
  onSetExpanded,
  onDelete,
  onOverride,
}: {
  view: ColumnView;
  filter: string;
  expandedKeys: ReadonlySet<string>;
  importedRepos: ReadonlyMap<string, string>;
  overrideOffers: ReadonlyMap<string, ConfigDirOverride>;
  dirtyKeys: ReadonlySet<string>;
  selectedKey: string | null;
  targetPath?: string;
  onPickHarness?: (harness: HarnessSection) => void;
  onPickSection?: (section: ConfigSection) => void;
  onShowResult?: () => void;
  showResultRef?: React.Ref<HTMLButtonElement>;
  onBack?: () => void;
  backRef?: React.Ref<HTMLButtonElement>;
  onAdd?: (mode: NewFileMode) => void;
  onActivate: (row: ColumnRow) => void;
  onSetExpanded: (key: string, expanded: boolean) => void;
  onDelete: (row: ColumnRow) => void;
  onOverride: (row: ColumnRow) => void;
}) {
  const [focusKey, setFocusKey] = useState<string | null>(null);
  const rowRefs = useRef(new Map<string, HTMLDivElement>());

  const filtering = filter.trim() !== "";
  const rows = useMemo(
    () => (filtering ? filterColumnRows(view, filter) : columnRows(view, expandedKeys)),
    [view, expandedKeys, filter, filtering],
  );

  const activeIndex = useMemo(() => {
    const focused = rows.findIndex((row) => row.key === focusKey);
    if (focused >= 0) return focused;
    const open = rows.findIndex((row) => row.key === selectedKey);
    return open >= 0 ? open : 0;
  }, [rows, focusKey, selectedKey]);

  const focusRow = (row: ColumnRow | undefined) => {
    if (!row) return;
    setFocusKey(row.key);
    rowRefs.current.get(row.key)?.focus();
  };

  const onRowKeyDown = (event: React.KeyboardEvent, index: number) => {
    const action = treeKeyAction(event.key, rows, index);
    if (action == null) return;
    event.preventDefault();
    switch (action.kind) {
      case "focus":
        focusRow(rows[action.index]);
        break;
      case "expand":
      case "collapse":
        if (!filtering) onSetExpanded(action.key, action.kind === "expand");
        break;
      case "activate":
        setFocusKey(rows[action.index].key);
        onActivate(rows[action.index]);
        break;
    }
  };

  return (
    <>
      <ColumnHead
        view={view}
        targetPath={targetPath}
        onPickHarness={onPickHarness}
        onPickSection={onPickSection}
        onShowResult={onShowResult}
        showResultRef={showResultRef}
        onBack={onBack}
        backRef={backRef}
        onAdd={onAdd}
      />
      <div
        data-testid={`config-dir-column-${view.column}`}
        role="tree"
        aria-label={`Config Dir ${view.column} column`}
        className="min-h-0 flex-1 overflow-auto py-1"
      >
        {rows.length === 0 && (
          <span
            className="block px-3 py-2 text-[11px] text-faint"
            data-testid={`config-dir-column-${view.column}-empty`}
          >
            {filtering ? noMatchMessage(filter) : "Nothing here yet."}
          </span>
        )}
        {rows.map((row, index) => (
          <ColumnRowLine
            key={row.key}
            row={row}
            harness={view.harness}
            active={index === activeIndex}
            selected={row.node.kind === "file" && row.key === selectedKey}
            importedRepo={importedRepoFor(row.node.path, importedRepos)}
            offers={overrideOffers}
            dirty={dirtyKeys.has(row.fileKey)}
            registerRef={rowRefs.current}
            onActivate={() => {
              setFocusKey(row.key);
              onActivate(row);
            }}
            onKeyDown={(event) => onRowKeyDown(event, index)}
            onDelete={() => onDelete(row)}
            onOverride={() => onOverride(row)}
          />
        ))}
      </div>
    </>
  );
}

function ColumnHead({
  view,
  targetPath,
  onPickHarness,
  onPickSection,
  onShowResult,
  showResultRef,
  onBack,
  backRef,
  onAdd,
}: {
  view: ColumnView;
  targetPath?: string;
  onPickHarness?: (harness: HarnessSection) => void;
  onPickSection?: (section: ConfigSection) => void;
  onShowResult?: () => void;
  showResultRef?: React.Ref<HTMLButtonElement>;
  onBack?: () => void;
  backRef?: React.Ref<HTMLButtonElement>;
  onAdd?: (mode: NewFileMode) => void;
}) {
  const { column, harness } = view;
  return (
    <div className="flex h-[34px] flex-none items-center gap-2 border-b border-border bg-surface px-3">
      {onBack != null && (
        <button
          type="button"
          ref={backRef}
          data-testid="config-dir-result-back"
          onClick={onBack}
          className="flex flex-none items-center gap-1 rounded-md border border-border bg-panel py-0.5 pr-2 pl-1.5 text-[10px] uppercase tracking-[.08em] text-bright outline-none hover:bg-hover focus-visible:ring-1 focus-visible:ring-primary-edge"
        >
          <span aria-hidden="true" className="text-[9px] leading-none text-faint">
            ◂
          </span>
          back
        </button>
      )}
      <span
        aria-hidden="true"
        className={cn(
          "h-3 w-[3px] flex-none rounded-full",
          column === "result" ? "bg-ok" : SECTION_ACCENT_BG[originOf(view)],
        )}
      />
      {onPickSection != null && column !== "result" ? (
        <SectionPicker
          sections={CONFIG_SECTIONS}
          value={originOf(view)}
          title="Which section of the Config Dir this column shows"
          onPick={onPickSection}
        />
      ) : column === "harness" && onPickHarness ? (
        <SectionPicker
          sections={HARNESS_SECTIONS}
          value={harness}
          title="Which Harness this column and the result show"
          onPick={onPickHarness}
        />
      ) : (
        <span className="flex-none text-[10px] uppercase tracking-[.08em] text-bright">
          {column === "shared" ? SECTION_LABEL[SHARED_SECTION] : "result"}
        </span>
      )}
      {onShowResult != null && (
        <button
          type="button"
          ref={showResultRef}
          data-testid="config-dir-show-result"
          title={`The tree ${HARNESS_LABEL[harness]}'s Machine actually receives`}
          onClick={onShowResult}
          className="flex flex-none items-center gap-1 rounded-md border border-border bg-panel py-0.5 pr-1.5 pl-2 text-[10px] uppercase tracking-[.08em] text-bright outline-none hover:bg-hover focus-visible:ring-1 focus-visible:ring-primary-edge"
        >
          result
          <span aria-hidden="true" className="text-[9px] leading-none text-faint">
            ▸
          </span>
        </button>
      )}
      {column === "result" && targetPath != null && (
        <span
          className="min-w-0 truncate text-[10px] text-dim"
          data-testid="config-dir-result-target"
          title={`Where this tree lands on a Machine for ${HARNESS_LABEL[harness]}.`}
        >
          {targetPath}
        </span>
      )}
      <div className="flex-1" />
      {onAdd != null && <AddMenuButton column={column} onAdd={onAdd} />}
    </div>
  );
}

function originOf(view: ColumnView) {
  return view.column === "shared" ? SHARED_SECTION : view.harness;
}

function pickerLabel(section: ConfigSection): string {
  return section === SHARED_SECTION
    ? SECTION_LABEL[SHARED_SECTION]
    : HARNESS_LABEL[section];
}

function SectionPicker<S extends ConfigSection>({
  sections,
  value,
  title,
  onPick,
}: {
  sections: readonly S[];
  value: ConfigSection;
  title: string;
  onPick: (section: S) => void;
}) {
  const [anchor, setAnchor] = useState<{ x: number; y: number } | null>(null);
  const items: MenuItem[] = sections.map((section) => ({
    label: pickerLabel(section),
    testId: `config-dir-section-option-${section}`,
    onPick: () => {
      setAnchor(null);
      onPick(section);
    },
  }));
  return (
    <>
      <button
        type="button"
        data-testid="config-dir-section-picker"
        aria-haspopup="menu"
        aria-expanded={anchor != null}
        title={title}
        onClick={(event) =>
          setAnchor(menuAnchorOf(event.currentTarget.getBoundingClientRect()))
        }
        className="flex flex-none items-center gap-1.5 rounded-md border border-border bg-panel py-0.5 pr-1.5 pl-2 text-[10px] uppercase tracking-[.08em] text-bright outline-none hover:bg-hover focus-visible:ring-1 focus-visible:ring-primary-edge"
      >
        {pickerLabel(value)}
        <span aria-hidden="true" className="text-[9px] leading-none text-faint">
          ▾
        </span>
      </button>
      {anchor && (
        <Menu
          x={anchor.x}
          y={anchor.y}
          items={items}
          testId="config-dir-section-menu"
          onClose={() => setAnchor(null)}
        />
      )}
    </>
  );
}

function AddMenuButton({
  column,
  onAdd,
}: {
  column: string;
  onAdd: (mode: NewFileMode) => void;
}) {
  const [anchor, setAnchor] = useState<{ x: number; y: number } | null>(null);
  const pick = (mode: NewFileMode) => {
    setAnchor(null);
    onAdd(mode);
  };
  const items: MenuItem[] = [
    {
      label: "New folder",
      testId: `config-dir-add-folder-${column}`,
      onPick: () => pick("folder"),
    },
    {
      label: "New file",
      testId: `config-dir-add-file-${column}`,
      onPick: () => pick("file"),
    },
  ];
  return (
    <>
      <IconButton
        title="Add to this column"
        testId={`config-dir-add-${column}`}
        onClick={(event) =>
          setAnchor(menuAnchorOf(event.currentTarget.getBoundingClientRect()))
        }
        className="text-[14px]"
      >
        +
      </IconButton>
      {anchor && (
        <Menu
          x={anchor.x}
          y={anchor.y}
          items={items}
          testId={`config-dir-add-menu-${column}`}
          onClose={() => setAnchor(null)}
        />
      )}
    </>
  );
}

function ColumnRowLine({
  row,
  harness,
  active,
  selected,
  importedRepo,
  offers,
  dirty,
  registerRef,
  onActivate,
  onKeyDown,
  onDelete,
  onOverride,
}: {
  row: ColumnRow;
  harness: HarnessSection;
  active: boolean;
  selected: boolean;
  importedRepo: string | null;
  offers: ReadonlyMap<string, ConfigDirOverride>;
  dirty: boolean;
  registerRef: Map<string, HTMLDivElement>;
  onActivate: () => void;
  onKeyDown: (event: React.KeyboardEvent) => void;
  onDelete: () => void;
  onOverride: () => void;
}) {
  const { node, depth, expanded, key, column, origin } = row;
  const isDir = node.kind === "dir";
  const imported = importedRepo !== null;
  const overridable = column === "result" && origin === SHARED_SECTION;
  const addressed = overridable ? (offers.get(node.path) ?? null) : null;
  const offered = addressed?.unit != null ? addressed : null;
  return (
    <div
      ref={(element) => {
        if (element) registerRef.set(key, element);
        else registerRef.delete(key);
      }}
      role="treeitem"
      aria-level={depth + 1}
      aria-expanded={isDir ? expanded : undefined}
      aria-selected={selected}
      tabIndex={active ? 0 : -1}
      title={node.path}
      data-testid={`config-dir-entry-${key}`}
      data-origin={origin}
      onClick={onActivate}
      onKeyDown={onKeyDown}
      className={cn(
        "group/entry flex h-6 w-full cursor-pointer items-center gap-1.5 border-l-2 pr-1 outline-none focus-visible:bg-hover focus-visible:ring-1 focus-visible:ring-primary-edge focus-visible:ring-inset",
        selected
          ? cn(SECTION_ACCENT_BORDER[origin], "bg-selected")
          : "border-transparent hover:bg-hover",
      )}
      style={{ paddingLeft: 8 + depth * 14 }}
    >
      <span className="w-2 flex-none text-[9px] leading-none text-faint">
        {isDir ? (expanded ? "▾" : "▸") : ""}
      </span>

      {isDir ? (
        <FolderIcon className={cn("flex-none", SECTION_ACCENT_TEXT[origin])} />
      ) : (
        <FileIcon className={cn("flex-none", SECTION_ACCENT_TEXT[origin])} />
      )}

      <span
        className={cn(
          "min-w-0 flex-1 truncate text-[11px] leading-tight",
          selected ? "text-bright" : isDir ? "text-mid" : "text-dim",
        )}
      >
        {node.name}
        {isDir && "/"}
      </span>

      {dirty && (
        <span
          className="flex-none text-[10px] leading-none text-attention"
          data-testid={`config-dir-dirty-${key}`}
          title="Unsaved changes — open it and Save to ship them."
        >
          ●
        </span>
      )}
      {row.override && (
        <Chip
          testId={`config-dir-override-marker-${key}`}
          title={isDir ? OVERRIDE_SKILL_TITLE : OVERRIDE_TITLE}
        >
          override
        </Chip>
      )}
      {imported && (
        <Chip testId={`config-dir-imported-${key}`} title={IMPORTED_TITLE}>
          imported
        </Chip>
      )}
      {node.deployOwned && (
        <Chip testId={`config-dir-deploy-owned-${key}`} title={DEPLOY_OWNED_TITLE}>
          deploy
        </Chip>
      )}

      <span className="flex w-6 flex-none items-center justify-center">
        {column === "result" ? (
          offered != null ? (
            <IconButton
              title={`Override ${node.path} for ${HARNESS_LABEL[harness]}`}
              testId={`config-dir-override-${key}`}
              onClick={(event) => {
                event.stopPropagation();
                onOverride();
              }}
              className="opacity-0 focus-visible:opacity-100 group-hover/entry:opacity-100"
            >
              +
            </IconButton>
          ) : null
        ) : (
          !node.readOnly && (
            <IconButton
              title={
                isDir
                  ? `Delete ${node.path} and everything under it`
                  : `Delete ${node.path}`
              }
              testId={`config-dir-delete-${key}`}
              onClick={(event) => {
                event.stopPropagation();
                onDelete();
              }}
              className="opacity-0 hover:bg-danger-hover hover:text-danger focus-visible:opacity-100 group-hover/entry:opacity-100"
            >
              ✕
            </IconButton>
          )
        )}
      </span>
    </div>
  );
}
