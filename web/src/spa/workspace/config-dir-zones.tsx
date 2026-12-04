import { useMemo, useRef, useState } from "react";
import { flushSync } from "react-dom";
import type { ConfigDir, SkillSource } from "@/api/types";
import { usePanelWidth } from "@/hooks/use-panel-width";
import { ConfigDirColumn } from "@/workspace/config-dir-column";
import {
  type DraftMap,
  dirtyKeys,
  dropDraftsUnder,
  NO_DRAFTS,
} from "@/workspace/config-dir-draft";
import {
  ConfigDirFileEditor,
  type InheritedContext,
} from "@/workspace/config-dir-editor";
import {
  ancestorKeys,
  type ColumnKind,
  type ColumnRow,
  columnRowKey,
  columnView,
  initialColumnExpanded,
} from "@/workspace/config-dir-nav";
import {
  overrideFileCount,
  overrideOffersByRow,
} from "@/workspace/config-dir-override";
import { ConfigDirEditorSheet } from "@/workspace/config-dir-sheet";
import {
  type ConfigEntry,
  type ConfigSection,
  entryKey,
  HARNESS_SECTIONS,
  type HarnessSection,
  isHarnessSection,
  isUnderKey,
  SHARED_SECTION,
} from "@/workspace/config-section";
import { toggleExpanded } from "@/workspace/config-tree";
import {
  DeleteConfigDirModal,
  type DeleteTarget,
} from "@/workspace/delete-config-dir-modal";
import { ImportSkillsModal } from "@/workspace/import-skills-modal";
import {
  NewConfigDirFileModal,
  type NewFileMode,
} from "@/workspace/new-config-dir-file-modal";
import {
  OverrideConfigDirModal,
  type OverrideTarget,
} from "@/workspace/override-config-dir-modal";
import { PanelResizeHandle } from "@/workspace/panel-resize";
import { RemoveSkillSourceModal } from "@/workspace/remove-skill-source-modal";
import {
  configDirColumns,
  RUCKSACK_HARNESS_PANEL,
  RUCKSACK_RESULT_PANEL,
  RUCKSACK_SHARED_PANEL,
  type WorkbenchMode,
} from "@/workspace/rucksack-layout";
import { SkillSourceTray } from "@/workspace/skill-source-tray";
import { importedSkillRepos, removalFacts } from "@/workspace/skill-sources";

interface Selection {
  key: string;
  column: ColumnKind;
  entry: ConfigEntry;
}

type AddAction =
  | { kind: "create"; mode: NewFileMode; section: ConfigSection }
  | { kind: "import" };

export function ConfigDirZones({
  configDir,
  skillSources,
  mode,
  filter,
}: {
  configDir: ConfigDir;
  skillSources: SkillSource[];
  mode: WorkbenchMode;
  filter: string;
}) {
  const mobile = mode === "mobile";
  const [harness, setHarness] = useState<HarnessSection>(HARNESS_SECTIONS[0]);
  const [section, setSection] = useState<ConfigSection>(SHARED_SECTION);
  const [resultOpen, setResultOpen] = useState(false);
  const columns = configDirColumns(mode);
  const resultPushed = resultOpen && isHarnessSection(section);

  const showResultRef = useRef<HTMLButtonElement>(null);
  const backRef = useRef<HTMLButtonElement>(null);
  const pushResult = () => {
    flushSync(() => setResultOpen(true));
    backRef.current?.focus();
  };
  const popResult = () => {
    flushSync(() => setResultOpen(false));
    showResultRef.current?.focus();
  };

  const [sourcesOpen, setSourcesOpen] = useState(() => !mobile);
  const [addAction, setAddAction] = useState<AddAction | null>(null);
  const [importNote, setImportNote] = useState<string | null>(null);
  const [deleting, setDeleting] = useState<DeleteTarget | null>(null);
  const [removing, setRemoving] = useState<SkillSource | null>(null);
  const [removalNote, setRemovalNote] = useState<string | null>(null);
  const [updating, setUpdating] = useState<SkillSource | null>(null);

  const sharedView = useMemo(
    () => columnView(configDir, "shared", harness),
    [configDir, harness],
  );
  const harnessView = useMemo(
    () => columnView(configDir, "harness", harness),
    [configDir, harness],
  );
  const resultView = useMemo(
    () => columnView(configDir, "result", harness),
    [configDir, harness],
  );

  const [expandedKeys, setExpandedKeys] = useState<ReadonlySet<string>>(() =>
    initialColumnExpanded([sharedView, harnessView, resultView]),
  );
  const [selected, setSelected] = useState<Selection | null>(null);
  const [overriding, setOverriding] = useState<OverrideTarget | null>(null);
  const [drafts, setDrafts] = useState<DraftMap>(NO_DRAFTS);

  const sharedPanel = usePanelWidth({ ...RUCKSACK_SHARED_PANEL, edge: "end" });
  const harnessPanel = usePanelWidth({ ...RUCKSACK_HARNESS_PANEL, edge: "end" });
  const resultPanel = usePanelWidth({ ...RUCKSACK_RESULT_PANEL, edge: "end" });

  const imported = useMemo(() => importedSkillRepos(skillSources), [skillSources]);
  const dirty = useMemo(() => dirtyKeys(drafts), [drafts]);
  const removalTarget = useMemo(
    () =>
      removing == null
        ? null
        : { source: removing, facts: removalFacts(removing, configDir.files) },
    [removing, configDir.files],
  );

  const offers = useMemo(() => overrideOffersByRow(configDir.files), [configDir.files]);

  const startAdd = (action: AddAction | null) => {
    if (action != null) setImportNote(null);
    setAddAction(action);
  };

  const pickHarness = (next: HarnessSection) => {
    setHarness(next);
    setExpandedKeys((prev) => {
      const union = new Set(prev);
      for (const key of initialColumnExpanded([
        columnView(configDir, "harness", next),
        columnView(configDir, "result", next),
      ])) {
        union.add(key);
      }
      return union;
    });
  };

  const pickSection = (next: ConfigSection) => {
    setSection(next);
    if (isHarnessSection(next) && next !== harness) pickHarness(next);
  };

  const ownColumn = (entry: ConfigEntry): ColumnKind =>
    entry.section === SHARED_SECTION ? "shared" : "harness";

  const revealCreated = (entry: ConfigEntry) => {
    if (isHarnessSection(entry.section)) {
      pickSection(entry.section);
    }
    const column = ownColumn(entry);
    const keyHarness = isHarnessSection(entry.section) ? entry.section : harness;
    setExpandedKeys((prev) => {
      const next = new Set(prev);
      for (const key of ancestorKeys(column, keyHarness, entry.path)) {
        next.add(key);
      }
      return next;
    });
    setSelected({
      key: columnRowKey(column, keyHarness, entry.path),
      column,
      entry,
    });
  };

  const overrideTargetFor = (path: string): OverrideTarget | null => {
    const offer = offers.get(path);
    if (offer?.unit == null) return null;
    return {
      section: harness,
      path,
      unit: offer.unit,
      fileCount: overrideFileCount(configDir.files, path, offer.unit),
    };
  };

  const startOverride = (row: ColumnRow) => {
    const target = overrideTargetFor(row.node.path);
    if (target != null) setOverriding(target);
  };

  const inheritedContext = (): InheritedContext | null => {
    if (selected == null || selected.entry.section !== SHARED_SECTION) return null;
    if (selected.column !== "result" && !mobile) return null;
    const { path } = selected.entry;
    const stored = configDir.files.find(
      (file) => file.section === SHARED_SECTION && file.path === path,
    );
    const target = overrideTargetFor(path);
    return {
      band: harness,
      blockedReason: target == null ? (stored?.override.reason ?? null) : null,
      onOverride: () => {
        if (target != null) setOverriding(target);
      },
    };
  };

  const forgetUnder = (entry: ConfigEntry) => {
    const key = entryKey(entry);
    setDrafts((current) => dropDraftsUnder(current, key));
    setSelected((current) =>
      current != null && isUnderKey(entryKey(current.entry), key) ? null : current,
    );
  };

  const activate = (row: ColumnRow) => {
    if (row.node.kind === "dir") {
      setExpandedKeys((prev) => toggleExpanded(prev, row.key));
    } else {
      setSelected({ key: row.key, column: row.column, entry: row.entry });
    }
  };

  const startDelete = (row: ColumnRow) => {
    setDeleting({
      kind: row.node.kind === "dir" ? "dir" : "file",
      section: row.entry.section,
      path: row.node.path,
      fileCount: row.node.kind === "dir" ? row.node.fileCount : 1,
      sizeBytes: row.node.sizeBytes,
    });
  };

  const columnProps = {
    filter,
    expandedKeys,
    importedRepos: imported,
    overrideOffers: offers,
    dirtyKeys: dirty,
    selectedKey: selected?.key ?? null,
    onActivate: activate,
    onSetExpanded: (key: string, expanded: boolean) =>
      setExpandedKeys((prev) => {
        if (prev.has(key) === expanded) return prev;
        return toggleExpanded(prev, key);
      }),
    onDelete: startDelete,
    onOverride: startOverride,
  };

  const sourcesFoot = (
    <SkillSourceTray
      sources={skillSources}
      open={sourcesOpen}
      onToggle={() => setSourcesOpen((open) => !open)}
      importNote={importNote}
      removalNote={removalNote}
      onImport={() => startAdd({ kind: "import" })}
      onUpdate={setUpdating}
      onRemove={setRemoving}
    />
  );

  const mobileColumn = (
    <aside
      data-testid="config-dir-mobile-pane"
      className="relative flex min-w-0 flex-1 flex-col overflow-hidden bg-panel"
    >
      <div
        data-testid="config-dir-mobile-tree"
        className="flex min-h-0 flex-1 flex-col"
        inert={resultPushed}
      >
        <ConfigDirColumn
          view={section === SHARED_SECTION ? sharedView : harnessView}
          {...columnProps}
          onPickSection={pickSection}
          onShowResult={isHarnessSection(section) ? pushResult : undefined}
          showResultRef={showResultRef}
          onAdd={(newMode) => startAdd({ kind: "create", mode: newMode, section })}
        />
        {section === SHARED_SECTION && sourcesFoot}
      </div>
      {resultPushed && (
        <div
          data-testid="config-dir-result-push"
          className="absolute inset-0 flex flex-col bg-panel"
        >
          <ConfigDirColumn
            view={resultView}
            {...columnProps}
            targetPath={configDir.harness_targets[harness]}
            onBack={popResult}
            backRef={backRef}
          />
        </div>
      )}
    </aside>
  );

  return (
    <>
      {mobile ? (
        mobileColumn
      ) : (
        <aside
          data-testid="config-dir-shared-pane"
          className="relative flex flex-none flex-col overflow-hidden border-r border-border bg-panel"
          style={{ width: sharedPanel.width }}
        >
          <ConfigDirColumn
            view={sharedView}
            {...columnProps}
            onAdd={(newMode) =>
              startAdd({ kind: "create", mode: newMode, section: SHARED_SECTION })
            }
          />

          {sourcesFoot}

          <PanelResizeHandle
            edge="end"
            dragging={sharedPanel.dragging}
            onPointerDown={sharedPanel.startDrag}
            onReset={sharedPanel.reset}
            testId="rucksack-shared-resize"
          />
        </aside>
      )}

      {columns.includes("harness") && (
        <aside
          data-testid="config-dir-harness-pane"
          className="relative flex flex-none flex-col overflow-hidden border-r border-border bg-panel"
          style={{ width: harnessPanel.width }}
        >
          <ConfigDirColumn
            view={harnessView}
            {...columnProps}
            onPickHarness={pickHarness}
            onAdd={(newMode) =>
              startAdd({ kind: "create", mode: newMode, section: harness })
            }
          />
          <PanelResizeHandle
            edge="end"
            dragging={harnessPanel.dragging}
            onPointerDown={harnessPanel.startDrag}
            onReset={harnessPanel.reset}
            testId="rucksack-harness-resize"
          />
        </aside>
      )}

      {columns.includes("result") && (
        <aside
          data-testid="config-dir-result-pane"
          className="relative flex flex-none flex-col overflow-hidden border-r border-border bg-panel"
          style={{ width: resultPanel.width }}
        >
          <ConfigDirColumn
            view={resultView}
            {...columnProps}
            targetPath={configDir.harness_targets[harness]}
          />
          <PanelResizeHandle
            edge="end"
            dragging={resultPanel.dragging}
            onPointerDown={resultPanel.startDrag}
            onReset={resultPanel.reset}
            testId="rucksack-result-resize"
          />
        </aside>
      )}

      {mobile ? (
        selected != null && (
          <ConfigDirEditorSheet
            path={selected.entry.path}
            onBack={() => setSelected(null)}
          >
            <ConfigDirFileEditor
              entry={selected.entry}
              drafts={drafts}
              onDrafts={setDrafts}
              inherited={inheritedContext()}
              wrap
            />
          </ConfigDirEditorSheet>
        )
      ) : (
        <ConfigDirFileEditor
          entry={selected?.entry ?? null}
          drafts={drafts}
          onDrafts={setDrafts}
          inherited={inheritedContext()}
        />
      )}

      {(addAction?.kind === "import" || updating != null) && (
        <ImportSkillsModal
          source={updating ?? undefined}
          sources={skillSources}
          onClose={() => {
            setUpdating(null);
            startAdd(null);
          }}
          onImported={(note, deletedDirectories) => {
            setSourcesOpen(true);
            setImportNote(note);
            for (const directory of deletedDirectories ?? []) {
              forgetUnder({ section: SHARED_SECTION, path: directory });
            }
          }}
        />
      )}

      {addAction?.kind === "create" && (
        <NewConfigDirFileModal
          mode={addAction.mode}
          section={addAction.section}
          files={configDir.files}
          machineLocal={configDir.machine_local}
          onClose={() => startAdd(null)}
          onCreated={revealCreated}
        />
      )}

      {removalTarget && (
        <RemoveSkillSourceModal
          target={removalTarget}
          onClose={() => setRemoving(null)}
          onRemoved={(note) => {
            setRemovalNote(note);
            for (const directory of removalTarget.facts.goingDirectories) {
              forgetUnder({ section: SHARED_SECTION, path: directory });
            }
          }}
        />
      )}

      {overriding && (
        <OverrideConfigDirModal
          target={overriding}
          onClose={() => setOverriding(null)}
          onOverridden={revealCreated}
        />
      )}

      {deleting && (
        <DeleteConfigDirModal
          target={deleting}
          onClose={() => setDeleting(null)}
          onDeleted={(target) => {
            forgetUnder(target);
          }}
        />
      )}
    </>
  );
}
