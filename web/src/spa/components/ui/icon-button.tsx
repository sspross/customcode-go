import type { MouseEvent, ReactNode } from "react";
import { cn } from "@/lib/utils";

export function IconButton({
  title,
  testId,
  disabled,
  onClick,
  className,
  children,
}: {
  title: string;
  testId: string;
  disabled?: boolean;
  onClick: (event: MouseEvent<HTMLButtonElement>) => void;
  className?: string;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      title={title}
      data-testid={testId}
      disabled={disabled}
      onClick={onClick}
      className={cn(
        "flex h-[18px] w-[18px] flex-none items-center justify-center rounded-md text-[11px] leading-none text-dim",
        disabled ? "cursor-default opacity-70" : "hover:bg-hover hover:text-bright",
        className,
      )}
    >
      {children}
    </button>
  );
}
