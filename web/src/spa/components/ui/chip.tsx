import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export function Chip({
  title,
  testId,
  className,
  children,
}: {
  title?: string;
  testId?: string;
  className?: string;
  children: ReactNode;
}) {
  return (
    <span
      title={title}
      data-testid={testId}
      className={cn(
        "flex-none rounded-full border border-border px-1.5 text-[9px] uppercase tracking-[.06em] text-faint",
        className,
      )}
    >
      {children}
    </span>
  );
}
