import type { ReactNode } from "react";
import { IconButton } from "@/components/ui/icon-button";
import { useFlagLoweredAfterEachRaise } from "@/hooks/use-flag-lowered-after-each-raise";

const COPY_FLASH_MS = 1500;

export function CommandRow({
  command,
  label,
  note,
}: {
  command: string;
  label?: string;
  note?: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-center gap-1.5">
        {label && (
          <span className="w-24 flex-none text-[10px] uppercase tracking-[.08em] text-faint">
            {label}
          </span>
        )}
        <code className="min-w-0 flex-1 truncate rounded-md border border-border bg-well px-2 py-[5px] text-[11px] text-mid">
          {command}
        </code>
        <CopyButton text={command} testId={`copy-${command.split(" ")[0]}`} />
      </div>
      {note}
    </div>
  );
}

export function CopyButton({ text, testId }: { text: string; testId: string }) {
  const [copied, flashCopied] = useFlagLoweredAfterEachRaise(COPY_FLASH_MS);
  return (
    <IconButton
      title="Copy"
      testId={testId}
      onClick={() => {
        navigator.clipboard?.writeText(text).then(flashCopied);
      }}
    >
      {copied ? "✓" : "⧉"}
    </IconButton>
  );
}
