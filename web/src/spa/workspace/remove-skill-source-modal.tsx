import { useState } from "react";
import type { SkillSource } from "@/api/types";
import { Button } from "@/components/ui/button";
import { useRemoveSkillSource } from "@/queries/use-rucksack";
import { MarkSpinner } from "@/workspace/mark-spinner";
import { Modal } from "@/workspace/modal";
import { type RemovalFacts, removalSummary } from "@/workspace/skill-sources";

export interface RemovalTarget {
  source: SkillSource;
  facts: RemovalFacts;
}

interface RemoveSkillSourceModalProps {
  target: RemovalTarget;
  onClose: () => void;
  onRemoved: (note: string) => void;
}

export function RemoveSkillSourceModal({
  target,
  onClose,
  onRemoved,
}: RemoveSkillSourceModalProps) {
  const { source, facts } = target;
  const { mutateAsync: remove, isPending } = useRemoveSkillSource();
  const [error, setError] = useState<string | null>(null);

  const confirm = async () => {
    setError(null);
    try {
      await remove(source.id);
      onRemoved(removalSummary(source, facts));
      onClose();
    } catch (failure) {
      setError(
        failure instanceof Error ? failure.message : "Could not remove that source.",
      );
    }
  };

  return (
    <Modal title="Remove skill source" onClose={onClose} widthClass="w-[460px]">
      <p className="text-xs leading-relaxed text-mid">
        Remove <span className="font-mono text-foreground">{source.owner_repo}</span>
        {facts.going.length > 0 ? (
          <>
            {" "}
            <span className="text-dim">
              and the {facts.going.length}{" "}
              {facts.going.length === 1 ? "skill" : "skills"} it still owns —{" "}
              <span className="font-mono">{facts.going.join(", ")}</span>,{" "}
              {facts.fileCount} {facts.fileCount === 1 ? "file" : "files"}
            </span>
          </>
        ) : (
          <>
            {" "}
            <span className="text-dim">
              — it owns no files any more, so this removes the record and frees{" "}
              <span className="font-mono">{source.owner_repo}</span> for a fresh import
            </span>
          </>
        )}
        ?
      </p>

      <p className="text-[11px] leading-relaxed text-dim">
        <span className="text-danger">This cannot be undone</span> — the Config Dir
        keeps no history. It goes from every connected Machine on the next reconcile,
        and from the rest when they next connect.
      </p>

      {error && (
        <span
          className="text-[11px] text-danger"
          data-testid="skill-source-remove-error"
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
          variant="danger"
          data-testid="skill-source-remove-confirm"
          onClick={confirm}
          disabled={isPending}
        >
          {isPending ? (
            <MarkSpinner />
          ) : facts.going.length > 0 ? (
            `Remove ${facts.going.length} ${
              facts.going.length === 1 ? "skill" : "skills"
            }`
          ) : (
            "Remove source"
          )}
        </Button>
      </div>
    </Modal>
  );
}
