import type { ReactNode } from "react";

export function DocsLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      className="underline decoration-edge underline-offset-2 hover:text-bright"
    >
      {children}
    </a>
  );
}
