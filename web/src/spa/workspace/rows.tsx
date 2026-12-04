import type { ReactNode } from "react";

export function Row({
  label,
  buttons,
  children,
}: {
  label: string;
  buttons?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="flex items-center gap-1.5">
      <span className="flex-none text-[10px] uppercase tracking-[.08em] text-faint">
        {label}
      </span>
      <span className="min-w-0 flex-1 break-all text-right text-[11px] text-mid">
        {children}
      </span>
      {buttons}
    </div>
  );
}
