import type { SkillSource } from "@/api/types";
import { IconButton } from "@/components/ui/icon-button";
import { RefreshIcon } from "@/workspace/icons";
import { shortSha, sourceFacts, sourceUrl } from "@/workspace/skill-sources";

export function SkillSourceRow({
  source,
  onUpdate,
  onRemove,
}: {
  source: SkillSource;
  onUpdate: () => void;
  onRemove: () => void;
}) {
  const facts = sourceFacts(source, new Date());
  const factsTitle = facts.fields.map((field) => field.text).join(" · ");

  return (
    <div
      className="flex h-[27px] items-center gap-2 pr-2 pl-6 hover:bg-hover"
      data-testid={`skill-source-${source.id}`}
    >
      <span
        className="min-w-0 flex-1 truncate text-[11px] text-mid"
        title={`${sourceUrl(source)} — ${factsTitle}`}
      >
        {source.owner_repo}
      </span>
      <span
        className="flex-none font-mono text-[10px] text-faint"
        data-testid={`skill-source-${source.id}-sha`}
        title={source.imported_sha}
      >
        {shortSha(source.imported_sha)}
      </span>
      <IconButton
        title={`Refresh ${source.owner_repo}: re-fetch it and pick what it holds`}
        testId={`skill-source-${source.id}-update`}
        onClick={onUpdate}
      >
        <RefreshIcon />
      </IconButton>
      <IconButton
        title={`Remove ${source.owner_repo} and the skills it still owns`}
        testId={`skill-source-${source.id}-remove`}
        onClick={onRemove}
        className="hover:bg-danger-hover hover:text-danger"
      >
        ✕
      </IconButton>
    </div>
  );
}
