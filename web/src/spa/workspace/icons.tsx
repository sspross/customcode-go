import type { CSSProperties } from "react";

interface IconProps {
  className?: string;
  style?: CSSProperties;
  filled?: boolean;
}

const iconProps = {
  width: 14,
  height: 14,
  viewBox: "0 0 24 24",
  fill: "none",
  stroke: "currentColor",
  strokeWidth: 1.75,
  strokeLinecap: "round",
  strokeLinejoin: "round",
  "aria-hidden": true,
} as const;

export function ProjectIcon({ className, style, filled }: IconProps) {
  return (
    <svg
      className={className}
      style={style}
      {...iconProps}
      fill={filled ? "currentColor" : "none"}
    >
      <title>Project</title>
      <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />
    </svg>
  );
}

export function MachineIcon({ className, style, filled }: IconProps) {
  return (
    <svg
      className={className}
      style={style}
      {...iconProps}
      fill={filled ? "currentColor" : "none"}
    >
      <title>Machine</title>
      {filled ? (
        <>
          <path
            stroke="none"
            fillRule="evenodd"
            d="M4.5 4h15A1.5 1.5 0 0 1 21 5.5v4a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 9.5v-4A1.5 1.5 0 0 1 4.5 4Zm3.6 3.5a1.1 1.1 0 1 1-2.2 0 1.1 1.1 0 0 1 2.2 0Z"
          />
          <path
            stroke="none"
            fillRule="evenodd"
            d="M4.5 13h15a1.5 1.5 0 0 1 1.5 1.5v4a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18.5v-4A1.5 1.5 0 0 1 4.5 13Zm3.6 3.5a1.1 1.1 0 1 1-2.2 0 1.1 1.1 0 0 1 2.2 0Z"
          />
        </>
      ) : (
        <>
          <rect x="3" y="4" width="18" height="7" rx="1.5" />
          <rect x="3" y="13" width="18" height="7" rx="1.5" />
          <path d="M7 7.5h.01" />
          <path d="M7 16.5h.01" />
        </>
      )}
    </svg>
  );
}

export function TerminalIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps}>
      <title>Terminal</title>
      <rect x="3" y="4" width="18" height="16" rx="2" />
      <path d="m7 9 2.5 2.5L7 14" />
      <path d="M12.5 14h4" />
    </svg>
  );
}

export function RucksackIcon({ className, style, filled }: IconProps) {
  return (
    <svg
      className={className}
      style={style}
      {...iconProps}
      fill={filled ? "currentColor" : "none"}
    >
      <title>Rucksack</title>
      <path d="M6 9a6 6 0 0 1 12 0v9a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2z" />
      <path d="M9 9a3 3 0 0 1 6 0v2H9z" />
      <path d="M9 15h6" />
    </svg>
  );
}

export function GitBranchIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps}>
      <title>Git</title>
      <line x1="6" y1="3" x2="6" y2="15" />
      <circle cx="18" cy="6" r="3" />
      <circle cx="6" cy="18" r="3" />
      <path d="M18 9a9 9 0 0 1-9 9" />
    </svg>
  );
}

export function TunnelIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps}>
      <title>Editor tunnel</title>
      <polyline points="8 6 2 12 8 18" />
      <polyline points="16 6 22 12 16 18" />
    </svg>
  );
}

export function GithubIcon({ className, style }: IconProps) {
  return (
    <svg
      className={className}
      style={style}
      width={14}
      height={14}
      viewBox="0 0 24 24"
      fill="currentColor"
      aria-hidden="true"
    >
      <title>GitHub</title>
      <path d="M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12" />
    </svg>
  );
}

export function AgentIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps}>
      <title>Agent</title>
      <path d="M9.94 15.5A2 2 0 0 0 8.5 14.06l-6.14-1.58a.5.5 0 0 1 0-.96L8.5 9.94A2 2 0 0 0 9.94 8.5l1.58-6.14a.5.5 0 0 1 .96 0L14.06 8.5A2 2 0 0 0 15.5 9.94l6.14 1.58a.5.5 0 0 1 0 .96L15.5 14.06a2 2 0 0 0-1.44 1.44l-1.58 6.14a.5.5 0 0 1-.96 0z" />
      <path d="M20 3v4" />
      <path d="M22 5h-4" />
      <path d="M4 17v2" />
      <path d="M5 18H3" />
    </svg>
  );
}

export function NotebookIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps}>
      <title>Notebook</title>
      <path d="M4 5a2 2 0 0 1 2-2h13v18H6a2 2 0 0 1-2-2z" />
      <path d="M8 3v18" />
      <path d="M11.5 8H16" />
      <path d="M11.5 12H16" />
    </svg>
  );
}

export function NoteIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps}>
      <title>Note</title>
      <path d="M5 3h9l5 5v13a0 0 0 0 1 0 0H5a0 0 0 0 1 0 0z" />
      <path d="M14 3v5h5" />
      <path d="M8 13h8" />
      <path d="M8 17h5" />
    </svg>
  );
}

export function ParcelIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps}>
      <title>Parcel</title>
      <path d="M21 8.6v6.8a2 2 0 0 1-1.05 1.76l-7 3.78a2 2 0 0 1-1.9 0l-7-3.78A2 2 0 0 1 3 15.4V8.6a2 2 0 0 1 1.05-1.76l7-3.78a2 2 0 0 1 1.9 0l7 3.78A2 2 0 0 1 21 8.6z" />
      <path d="m3.4 7.5 8.6 4.7 8.6-4.7" />
      <path d="M12 21.4V12.2" />
    </svg>
  );
}

export function PromptIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps}>
      <title>Prompt</title>
      <path d="M3 5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H8l-5 4z" />
      <path d="m8 8 2.5 2.5L8 13" />
      <path d="M13 13h4" />
    </svg>
  );
}

export function EyeIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps}>
      <title>Reveal</title>
      <path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z" />
      <circle cx="12" cy="12" r="3" />
    </svg>
  );
}

export function EyeOffIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps}>
      <title>Hide</title>
      <path d="M2.5 12S6 5.5 12 5.5c1.7 0 3.2.5 4.4 1.2" />
      <path d="M19.6 9.2c1.3 1.4 1.9 2.8 1.9 2.8S18 18.5 12 18.5c-1.9 0-3.5-.6-4.8-1.4" />
      <path d="M9.9 9.9a3 3 0 0 0 4.2 4.2" />
      <path d="m3 3 18 18" />
    </svg>
  );
}

export function FolderIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps} width={13} height={13}>
      <title>Folder</title>
      <path d="M3 7.5a2 2 0 0 1 2-2h3.2l2 2H19a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-9z" />
    </svg>
  );
}

export function FileIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps} width={13} height={13}>
      <title>File</title>
      <path d="M14 3.5H7.5a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2h9a2 2 0 0 0 2-2V8l-4.5-4.5z" />
      <path d="M14 3.5V8h4.5" />
    </svg>
  );
}

export function RefreshIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps} width={12} height={12}>
      <title>Refresh</title>
      <path d="M20.5 12a8.5 8.5 0 1 1-2.5-6" />
      <path d="M20.5 3.5v5h-5" />
    </svg>
  );
}

export function SplitViewIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps}>
      <title>Split view</title>
      <path d="M4 5h16" />
      <path d="M4 9h16" />
      <path d="M4 15h16" />
      <path d="M4 19h16" />
    </svg>
  );
}

export function ByMachineViewIcon({ className }: IconProps) {
  return (
    <svg className={className} {...iconProps}>
      <title>By Machine view</title>
      <path d="M4 5h16" />
      <path d="M9 10h11" />
      <path d="M9 14h11" />
      <path d="M4 19h16" />
    </svg>
  );
}
