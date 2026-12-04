import type { Telemetry, TerminalTelemetry } from "@/api/types";

export type ReportingAgent = keyof TerminalTelemetry;

export interface ReportedTelemetry {
  agent: ReportingAgent;
  telemetry: Telemetry;
}

export const REPORTING_AGENT_TITLE: Record<ReportingAgent, string> = {
  claude: "claude",
  antigravity: "antigravity",
};

export const NO_REPORT_TITLE = "agent";

export function telemetrySectionTitle(agent: ReportingAgent | null): string {
  return agent == null ? NO_REPORT_TITLE : REPORTING_AGENT_TITLE[agent];
}

const REPORTING_AGENTS = Object.keys(REPORTING_AGENT_TITLE) as ReportingAgent[];

export function reportedTelemetry(
  terminal: TerminalTelemetry | null | undefined,
): ReportedTelemetry | null {
  if (terminal == null) return null;
  for (const agent of REPORTING_AGENTS) {
    const telemetry = terminal[agent];
    if (telemetry != null) return { agent, telemetry };
  }
  return null;
}
