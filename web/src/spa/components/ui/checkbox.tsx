// The native input covers the whole label at opacity 0, never `sr-only`: an
// sr-only input is a 1px clip, so a pointer (Playwright's `check()` included)
// lands on the painted `aria-hidden` box and is refused as an interception.
// The label's padding is the hit area; `className` must never shrink it.

import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export function Checkbox({
  checked,
  onChange,
  label,
  title,
  testId,
  disabled,
  pending,
  className,
  children,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  label: string;
  title?: string;
  testId?: string;
  disabled?: boolean;
  pending?: boolean;
  className?: string;
  children?: ReactNode;
}) {
  return (
    <label
      title={title}
      className={cn(
        "group/checkbox relative inline-flex items-center gap-2 p-1",
        disabled ? "cursor-default" : "cursor-pointer",
        className,
      )}
    >
      <input
        type="checkbox"
        className="peer absolute inset-0 m-0 h-full w-full cursor-[inherit] appearance-none opacity-0"
        checked={checked}
        disabled={disabled}
        aria-label={label}
        data-testid={testId}
        onChange={(event) => onChange(event.target.checked)}
      />
      <span
        aria-hidden="true"
        className={cn(
          "pointer-events-none flex h-4 w-4 flex-none items-center justify-center rounded-md border text-[10px] leading-none transition-colors outline-primary-edge outline-offset-2 peer-focus-visible:outline-2 pointer-coarse:h-5 pointer-coarse:w-5",
          checked
            ? "border-primary-edge bg-primary text-primary-foreground"
            : "border-edge bg-well",
          !disabled &&
            (checked
              ? "group-hover/checkbox:bg-primary-hover"
              : "group-hover/checkbox:border-edge-hover group-hover/checkbox:bg-hover"),
          disabled && "opacity-60",
          pending && !disabled && "opacity-70",
        )}
      >
        {checked ? "✓" : ""}
      </span>
      {children}
    </label>
  );
}
