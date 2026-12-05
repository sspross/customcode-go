import type { ButtonHTMLAttributes } from "react";
import { cn } from "@/lib/utils";

export type ButtonVariant = "primary" | "secondary" | "danger" | "quiet";

const VARIANT: Record<ButtonVariant, string> = {
  primary:
    "border border-primary-edge bg-primary text-primary-foreground hover:bg-primary-hover",
  secondary: "border border-edge bg-raised text-mid hover:bg-hover hover:text-bright",
  danger: "border border-danger/60 bg-danger/15 text-danger hover:bg-danger/25",
  quiet: "text-dim hover:text-bright",
};

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
}

export function Button({
  variant = "secondary",
  type,
  className,
  children,
  ...rest
}: ButtonProps) {
  return (
    <button
      type={type ?? "button"}
      className={cn(
        "inline-flex items-center justify-center gap-1.5 rounded-md px-3 py-1.5 text-xs transition-colors disabled:cursor-default disabled:opacity-60",
        VARIANT[variant],
        className,
      )}
      {...rest}
    >
      {children}
    </button>
  );
}
