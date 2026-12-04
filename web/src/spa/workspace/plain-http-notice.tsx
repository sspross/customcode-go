const COPY_UNAVAILABLE_ON_PLAIN_HTTP =
  "Copy is unavailable: this page is served over plain http, and browsers allow clipboard access only over https or on localhost.";

export function PlainHttpNotice() {
  if (typeof window === "undefined" || window.isSecureContext !== false) return null;
  return (
    <div
      role="note"
      data-testid="plain-http-notice"
      className="shrink-0 border-b border-attention/40 bg-attention/10 px-2.5 py-1 text-center text-[10px] text-attention"
    >
      {COPY_UNAVAILABLE_ON_PLAIN_HTTP}
    </div>
  );
}
