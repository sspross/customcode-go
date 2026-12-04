import type { InputHTMLAttributes } from "react";
import { cn } from "@/lib/utils";

interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  error?: boolean;
}

export function Input({ error, className, ...rest }: InputProps) {
  return (
    <input
      className={cn(
        "w-full rounded-md border bg-well px-2 py-[7px] text-xs text-bright outline-none focus:border-primary-edge",
        error ? "border-danger/60" : "border-edge",
        className,
      )}
      {...rest}
    />
  );
}
