import { type ReactNode, useRef } from "react";
import { cn } from "@/lib/utils";

export interface SegmentedOption<T extends string> {
  value: T;
  label: string;
  icon?: ReactNode;
  title?: string;
  testId?: string;
}

export type SegmentedVariant = "pill" | "underline";

const CONTAINER: Record<SegmentedVariant, string> = {
  pill: "gap-[2px] rounded-md border border-edge bg-raised p-[2px]",
  underline: "gap-5",
};

const TAB: Record<SegmentedVariant, string> = {
  pill: "rounded-md px-2.5 py-[3px] text-[11px]",
  underline: "px-0 pt-2 pb-[7px] text-xs",
};

const SELECTED: Record<SegmentedVariant, string> = {
  pill: "bg-selected text-bright",
  underline: "text-bright shadow-[inset_0_-2px_0_var(--color-primary-edge)]",
};

const IDLE: Record<SegmentedVariant, string> = {
  pill: "text-dim hover:bg-hover hover:text-bright",
  underline: "text-dim hover:text-bright",
};

export function Segmented<T extends string>({
  options,
  value,
  onChange,
  label,
  variant = "pill",
  className,
  tabClassName,
  testId,
}: {
  options: readonly SegmentedOption<T>[];
  value: T;
  onChange: (next: T) => void;
  label: string;
  variant?: SegmentedVariant;
  className?: string;
  tabClassName?: string;
  testId?: string;
}) {
  const tabs = useRef(new Map<string, HTMLButtonElement>());

  const move = (from: number, step: number) => {
    const next = options[(from + step + options.length) % options.length];
    onChange(next.value);
    tabs.current.get(next.value)?.focus();
  };

  return (
    <div
      role="tablist"
      aria-label={label}
      data-testid={testId}
      className={cn("flex flex-none items-center", CONTAINER[variant], className)}
    >
      {options.map((option, index) => {
        const selected = option.value === value;
        return (
          <button
            key={option.value}
            type="button"
            role="tab"
            aria-selected={selected}
            tabIndex={selected ? 0 : -1}
            title={option.title}
            data-testid={option.testId}
            ref={(node) => {
              if (node) tabs.current.set(option.value, node);
              else tabs.current.delete(option.value);
            }}
            onClick={() => onChange(option.value)}
            onKeyDown={(event) => {
              if (event.key === "ArrowRight") {
                event.preventDefault();
                move(index, 1);
              } else if (event.key === "ArrowLeft") {
                event.preventDefault();
                move(index, -1);
              }
            }}
            className={cn(
              "whitespace-nowrap transition-colors",
              option.icon != null && "flex items-center gap-1.5",
              TAB[variant],
              selected ? SELECTED[variant] : IDLE[variant],
              tabClassName,
            )}
          >
            {option.icon != null && (
              <span aria-hidden="true" className="flex flex-none">
                {option.icon}
              </span>
            )}
            {option.label}
          </button>
        );
      })}
    </div>
  );
}
