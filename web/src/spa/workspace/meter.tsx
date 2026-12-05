import {
  clampPercent,
  contextColor,
  contextFillPercent,
  contextLabel,
  contextTickPercents,
  windowColor,
} from "@/workspace/meter-logic";
import { relativeReset } from "@/workspace/usage";

function Bar({
  fillPercent,
  color,
  ticks = [],
}: {
  fillPercent: number;
  color: string;
  ticks?: number[];
}) {
  return (
    <div
      className="relative h-[5px] w-full overflow-hidden rounded-full bg-well"
      role="presentation"
    >
      <div
        className="h-full rounded-full transition-[width] duration-300"
        style={{ width: `${clampPercent(fillPercent)}%`, backgroundColor: color }}
      />
      {ticks.map((percent) => (
        <span
          key={percent}
          aria-hidden="true"
          className="absolute top-0 h-full w-px bg-edge"
          style={{ left: `${clampPercent(percent)}%` }}
        />
      ))}
    </div>
  );
}

function BarLabel({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-baseline gap-1.5">
      <span className="flex-none text-[10px] uppercase tracking-[.08em] text-faint">
        {label}
      </span>
      <span className="min-w-0 flex-1 truncate text-right text-[11px] text-mid">
        {value}
      </span>
    </div>
  );
}

export function InlineContextBar({
  usedTokens,
  usedPercentage,
  windowTokens,
}: {
  usedTokens: number | null | undefined;
  usedPercentage: number | null | undefined;
  windowTokens: number;
}) {
  const color = contextColor(usedTokens ?? 0);
  const fill = contextFillPercent(usedTokens, usedPercentage, windowTokens);
  const ticks = contextTickPercents(windowTokens).map((tick) => tick.percent);

  return (
    <div className="flex items-center gap-1.5" data-testid="context-bar-inline">
      <div className="min-w-[72px] flex-1">
        <Bar fillPercent={fill} color={color} ticks={ticks} />
      </div>
      <span className="flex-none whitespace-nowrap text-[11px] text-mid">
        {contextLabel(usedTokens, usedPercentage, windowTokens)}
      </span>
    </div>
  );
}

export function WindowBar({
  label,
  usedPercentage,
  resetsAt,
}: {
  label: string;
  usedPercentage: number;
  resetsAt?: string | null;
}) {
  const spent = clampPercent(usedPercentage);
  const value = resetsAt
    ? `${Math.floor(usedPercentage)}% · resets ${relativeReset(resetsAt)}`
    : `${Math.floor(usedPercentage)}%`;

  return (
    <div className="flex flex-col gap-1" data-testid="window-bar">
      <BarLabel label={label} value={value} />
      <Bar fillPercent={spent} color={windowColor(usedPercentage)} />
    </div>
  );
}
