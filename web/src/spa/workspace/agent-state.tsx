import type { AgentState } from "@/api/types";
import { cn } from "@/lib/utils";

export interface AgentStateLook {
  glyph: string;
  tone: string;
  title: string;
}

const LOOKS: Record<AgentState, AgentStateLook> = {
  working: { glyph: "◆", tone: "text-working", title: "Agent working" },
  blocked: { glyph: "◆", tone: "text-attention", title: "Agent blocked" },
  idle: { glyph: "◇", tone: "text-ok", title: "Agent idle" },
};

export function agentStateLook(state: AgentState | undefined): AgentStateLook | null {
  if (state === undefined || !Object.hasOwn(LOOKS, state)) return null;
  return LOOKS[state];
}

export function reportedAgentState(
  states: Record<string, AgentState> | undefined,
  id: number,
): AgentState | undefined {
  if (!states || !Object.hasOwn(states, String(id))) return undefined;
  return states[String(id)];
}

export function AgentStateMark({
  state,
  testId,
  className,
}: {
  state: AgentState | undefined;
  testId: string;
  className?: string;
}) {
  const look = agentStateLook(state);
  if (!look) return null;
  return (
    <span
      role="img"
      aria-label={look.title}
      title={look.title}
      data-testid={testId}
      data-agent-state={state}
      className={cn("flex-none select-none leading-none", look.tone, className)}
    >
      {look.glyph}
    </span>
  );
}
