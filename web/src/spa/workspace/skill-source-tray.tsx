import type { SkillSource } from "@/api/types";
import { IconButton } from "@/components/ui/icon-button";
import { SkillSourceRow } from "@/workspace/skill-source-row";

const BODY_ID = "config-dir-sources-body";

export function SkillSourceTray({
  sources,
  open,
  onToggle,
  importNote,
  removalNote,
  onImport,
  onUpdate,
  onRemove,
}: {
  sources: SkillSource[];
  open: boolean;
  onToggle: () => void;
  onImport: () => void;
  importNote: string | null;
  removalNote: string | null;
  onUpdate: (source: SkillSource) => void;
  onRemove: (source: SkillSource) => void;
}) {
  return (
    <section
      data-testid="config-dir-skill-sources"
      className="flex max-h-[45%] flex-none flex-col overflow-hidden border-t border-border"
    >
      {importNote && (
        <p
          className="flex-none px-3 py-1.5 text-[11px] leading-relaxed text-dim"
          data-testid="rucksack-import-result"
        >
          {importNote} Every connected Machine has it already.
        </p>
      )}

      {removalNote && (
        <p
          className="flex-none px-3 py-1.5 text-[11px] leading-relaxed text-dim"
          data-testid="rucksack-removal-result"
        >
          {removalNote}
        </p>
      )}

      <div className="flex flex-none items-center gap-1">
        <button
          type="button"
          data-testid="config-dir-sources-toggle"
          aria-expanded={open}
          aria-controls={BODY_ID}
          onClick={onToggle}
          className="flex min-w-0 flex-1 items-center gap-1.5 px-3 py-1.5 text-left outline-none hover:bg-hover focus-visible:ring-1 focus-visible:ring-primary-edge focus-visible:ring-inset"
        >
          <span className="w-2 flex-none text-[9px] leading-none text-faint">
            {open ? "▾" : "▸"}
          </span>
          <span className="min-w-0 flex-1 truncate text-[10px] uppercase tracking-[.08em] text-faint">
            sources
          </span>
        </button>
        <IconButton
          title="Import skills from a GitHub repository"
          testId="rucksack-import-skills"
          onClick={onImport}
          className="mr-2 text-[14px]"
        >
          +
        </IconButton>
      </div>

      {open && sources.length > 0 && (
        <div id={BODY_ID} className="min-h-0 overflow-y-auto pb-1">
          {sources.map((source) => (
            <SkillSourceRow
              key={source.id}
              source={source}
              onUpdate={() => onUpdate(source)}
              onRemove={() => onRemove(source)}
            />
          ))}
        </div>
      )}
    </section>
  );
}
