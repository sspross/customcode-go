import { useState } from "react";
import { Button } from "@/components/ui/button";
import { useOverrideForHarness } from "@/queries/use-rucksack";
import type { OverrideUnit } from "@/workspace/config-dir-override";
import {
  type ConfigEntry,
  type ConfigSection,
  SECTION_LABEL,
} from "@/workspace/config-section";
import { MarkSpinner } from "@/workspace/mark-spinner";
import { Modal } from "@/workspace/modal";

export interface OverrideTarget {
  section: ConfigSection;
  path: string;
  unit: OverrideUnit;
  fileCount: number;
}

export function OverrideConfigDirModal({
  target,
  onClose,
  onOverridden,
}: {
  target: OverrideTarget;
  onClose: () => void;
  onOverridden: (entry: ConfigEntry) => void;
}) {
  const { mutateAsync: override, isPending } = useOverrideForHarness();
  const [error, setError] = useState<string | null>(null);

  const isSkill = target.unit === "skill";
  const label = SECTION_LABEL[target.section];
  const fileCount = target.fileCount;

  const confirm = async () => {
    setError(null);
    try {
      const created = await override({
        section: target.section,
        path: target.path,
        unit: target.unit,
      });
      onOverridden(created);
      onClose();
    } catch (failure) {
      setError(
        failure instanceof Error ? failure.message : "Could not create that override.",
      );
    }
  };

  return (
    <Modal
      title={isSkill ? "Override skill" : "Override file"}
      onClose={onClose}
      widthClass="w-[480px]"
    >
      <p className="text-xs leading-relaxed text-mid">
        Copy <span className="font-mono text-foreground">{target.path}</span> from{" "}
        {SECTION_LABEL.shared} into{" "}
        <span className="text-foreground" data-testid="config-dir-override-section">
          {label}
        </span>
        ?
      </p>
      <p className="text-[11px] leading-relaxed text-dim">
        {label} then receives your copy and stops receiving the {SECTION_LABEL.shared}{" "}
        one. The {SECTION_LABEL.shared} file itself is not touched, and every other
        Harness keeps carrying it.
      </p>
      {isSkill && (
        <p
          className="text-[11px] leading-relaxed text-dim"
          data-testid="config-dir-override-whole-skill"
        >
          A skill is overridden whole, never merged: all {fileCount}{" "}
          {fileCount === 1 ? "file" : "files"} under it are copied, and no file of the{" "}
          {SECTION_LABEL.shared} skill reaches {label} afterwards.
        </p>
      )}
      {error && (
        <span
          className="text-[11px] text-danger"
          data-testid="config-dir-override-error"
        >
          {error}
        </span>
      )}
      <div className="flex items-center gap-2.5 pt-1">
        <div className="flex-1" />
        <Button variant="quiet" onClick={onClose}>
          Cancel
        </Button>
        <Button
          variant="primary"
          data-testid="config-dir-override-confirm"
          onClick={confirm}
          disabled={isPending}
        >
          {isPending ? (
            <MarkSpinner />
          ) : isSkill ? (
            `Copy ${fileCount} ${fileCount === 1 ? "file" : "files"}`
          ) : (
            "Copy file"
          )}
        </Button>
      </div>
    </Modal>
  );
}
