import {
  MODEL_FAMILY_COLOR,
  MODEL_FAMILY_LABEL,
  parseModelFamily,
} from "@/workspace/model-family";

export function ModelBadge({
  model,
  className,
  compact = false,
}: {
  model: string | null | undefined;
  className?: string;
  compact?: boolean;
}) {
  if (!model) return null;
  const family = parseModelFamily(model);
  const color = MODEL_FAMILY_COLOR[family];
  const label = MODEL_FAMILY_LABEL[family];

  return (
    <span
      className={className}
      title={model}
      data-testid="model-badge"
      data-model-family={family}
      style={{ display: "inline-flex", alignItems: "center", gap: "6px", minWidth: 0 }}
    >
      {compact ? (
        <span className="text-[11px]" style={{ color }}>
          {label}
        </span>
      ) : (
        <span className="min-w-0 truncate text-[11px]" style={{ color }}>
          {model}
        </span>
      )}
    </span>
  );
}
