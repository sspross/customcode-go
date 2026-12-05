import { useState } from "react";
import { Button } from "@/components/ui/button";
import { useDeleteConfigDirEntry } from "@/queries/use-rucksack";
import { type ConfigEntry, SECTION_LABEL } from "@/workspace/config-section";
import { formatSize } from "@/workspace/config-tree";
import { MarkSpinner } from "@/workspace/mark-spinner";
import { Modal } from "@/workspace/modal";

export interface DeleteTarget extends ConfigEntry {
  kind: "file" | "dir";
  fileCount: number;
  sizeBytes: number;
}

interface DeleteConfigDirModalProps {
  target: DeleteTarget;
  onClose: () => void;
  onDeleted: (target: DeleteTarget) => void;
}

export function DeleteConfigDirModal({
  target,
  onClose,
  onDeleted,
}: DeleteConfigDirModalProps) {
  const { mutateAsync: deleteEntry, isPending } = useDeleteConfigDirEntry();
  const [error, setError] = useState<string | null>(null);

  const isDir = target.kind === "dir";
  const isSkill = isDir && /^skills\/[^/]+$/.test(target.path);

  const confirm = async () => {
    setError(null);
    try {
      await deleteEntry({
        section: target.section,
        path: target.path,
        kind: target.kind,
      });
      onDeleted(target);
      onClose();
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Could not delete that.");
    }
  };

  return (
    <Modal
      title={isSkill ? "Delete skill" : isDir ? "Delete directory" : "Delete file"}
      onClose={onClose}
      widthClass="w-[460px]"
    >
      <p className="text-xs leading-relaxed text-mid">
        Delete <span className="font-mono text-foreground">{target.path}</span>{" "}
        <span className="text-dim" data-testid="config-dir-delete-section">
          from {SECTION_LABEL[target.section]}
        </span>
        {isDir && (
          <>
            {" "}
            <span className="text-dim">
              and everything under it — {target.fileCount}{" "}
              {target.fileCount === 1 ? "file" : "files"},{" "}
              {formatSize(target.sizeBytes)}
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
        <span className="text-[11px] text-danger" data-testid="config-dir-delete-error">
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
          data-testid="config-dir-delete-confirm"
          onClick={confirm}
          disabled={isPending}
        >
          {isPending ? (
            <MarkSpinner />
          ) : isSkill ? (
            "Delete skill"
          ) : isDir ? (
            `Delete ${target.fileCount} files`
          ) : (
            "Delete file"
          )}
        </Button>
      </div>
    </Modal>
  );
}
