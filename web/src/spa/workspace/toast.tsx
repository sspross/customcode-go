import { useTimedValue } from "@/hooks/use-timed-value";

const TOAST_DURATION_MS = 2200;

export function useToast(): { toast: string | null; showToast: (msg: string) => void } {
  const [toast, showToast] = useTimedValue<string>(TOAST_DURATION_MS);
  return { toast, showToast };
}

export function Toast({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <div
      role="status"
      className="fixed bottom-11 left-1/2 z-50 -translate-x-1/2 rounded-lg border border-edge-hover bg-hover px-4 py-2 text-xs text-bright shadow-[0_12px_32px_rgba(0,0,0,.5)]"
    >
      {message}
    </div>
  );
}
