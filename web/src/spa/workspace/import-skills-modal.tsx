import { type FormEvent, useId, useState } from "react";
import type { SkillSource } from "@/api/types";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";
import {
  type SkillOfferTarget,
  useImportSkills,
  useOfferedSkills,
  useUpdateSkillSource,
} from "@/queries/use-rucksack";
import { MarkSpinner } from "@/workspace/mark-spinner";
import { Modal } from "@/workspace/modal";
import {
  canImport,
  goneUpstream,
  isPickable,
  ownerRepoError,
  sourceForRepo,
  togglePicked,
} from "@/workspace/skill-import";
import { currentPicks, updateSummary } from "@/workspace/skill-sources";

interface ImportSkillsModalProps {
  onClose: () => void;
  onImported: (summary: string, deletedDirectories?: readonly string[]) => void;
  source?: SkillSource;
  sources: readonly SkillSource[];
}

export function ImportSkillsModal({
  onClose,
  onImported,
  source: openedOn,
  sources,
}: ImportSkillsModalProps) {
  const repoFieldId = useId();
  const refFieldId = useId();

  const [adopted, setAdopted] = useState<SkillSource | null>(null);
  const source = openedOn ?? adopted;
  const updating = source != null;

  const [repoText, setRepoText] = useState(openedOn?.owner_repo ?? "");
  const [refText, setRefText] = useState(openedOn?.tracked_ref ?? "");
  const [target, setTarget] = useState<SkillOfferTarget | null>(() =>
    openedOn == null
      ? null
      : {
          ownerRepo: openedOn.owner_repo,
          ref: openedOn.tracked_ref,
          sourceId: openedOn.id,
        },
  );
  const [picked, setPicked] = useState<readonly string[]>(() =>
    openedOn == null ? [] : currentPicks(openedOn),
  );
  const [submitError, setSubmitError] = useState<string | null>(null);

  const {
    data: offer,
    error: offerError,
    isFetching: browsing,
  } = useOfferedSkills(target);
  const { mutateAsync: importSkills, isPending: importing } = useImportSkills();
  const { mutateAsync: updateSource, isPending: applying } = useUpdateSkillSource();
  const pending = importing || applying;

  const gone = offer == null ? [] : goneUpstream(picked, offer.skills);
  const livePicks = picked.filter((name) => !gone.includes(name));

  const repoProblem = repoText.trim() === "" ? null : ownerRepoError(repoText);

  const browse = (event: FormEvent) => {
    event.preventDefault();
    if (updating || ownerRepoError(repoText) !== null) return;
    setSubmitError(null);

    const existing = sourceForRepo(sources, repoText);
    if (existing != null) {
      setAdopted(existing);
      setRepoText(existing.owner_repo);
      setRefText(existing.tracked_ref);
      setPicked(currentPicks(existing));
      setTarget({
        ownerRepo: existing.owner_repo,
        ref: existing.tracked_ref,
        sourceId: existing.id,
      });
      return;
    }

    setPicked([]);
    setTarget({ ownerRepo: repoText.trim(), ref: refText.trim() });
  };

  const submit = async () => {
    if (offer == null || !canImport(offer.owner_repo, livePicks, offer.skills)) return;
    setSubmitError(null);
    try {
      if (source != null) {
        const result = await updateSource({
          sourceId: source.id,
          draft: { skill_names: [...livePicks] },
        });
        onImported(
          `Updated ${source.owner_repo} — ${updateSummary(result)}`,
          [...result.skills_unticked, ...result.skills_removed].map(
            (name) => `skills/${name}`,
          ),
        );
      } else {
        await importSkills({
          owner_repo: offer.owner_repo,
          ref: offer.ref,
          skill_names: [...picked],
        });
        onImported(
          `Imported ${picked.length} skill${picked.length === 1 ? "" : "s"} from ` +
            `${offer.owner_repo} under their own names`,
        );
      }
      onClose();
    } catch (error) {
      setSubmitError(
        error instanceof Error
          ? error.message
          : updating
            ? "The update failed."
            : "The import failed.",
      );
    }
  };

  return (
    <Modal
      title={updating ? `Update ${source.owner_repo}` : "Import skills"}
      onClose={onClose}
      widthClass="w-[560px]"
    >
      <form className="flex flex-col gap-3.5" onSubmit={browse}>
        <p className="text-[11px] leading-relaxed text-dim">
          {updating ? (
            <>
              {adopted != null && (
                <span data-testid="skill-import-adopted">
                  <code className="text-mid">{adopted.owner_repo}</code> is already in
                  the bag, so this is its update.{" "}
                </span>
              )}
              Tick what this source should hold. Everything ticked is fetched afresh
              from <code className="text-mid">{source.tracked_ref}</code> in one go —
              new picks land, unticked ones are deleted, the rest are mirrored — so the
              source is never a mix of upstream states. Unticking needs no confirming:
              imported skills are read-only, so re-ticking brings back the same bytes.
            </>
          ) : (
            <>
              Add skills from a public GitHub repository to the Config Dir. Every
              directory holding a <code className="text-mid">SKILL.md</code> is offered;
              what you tick is copied into the bag under the name upstream gave it, and
              reaches every connected Machine straight away.
            </>
          )}{" "}
          A skill whose name is already taken, or that could not work as a{" "}
          <code className="text-mid">/</code> command, is listed but cannot be ticked —
          the reason is on the row.
        </p>

        <div className="flex gap-2">
          <label className="flex min-w-0 flex-1 flex-col gap-1" htmlFor={repoFieldId}>
            <span className="text-[10px] uppercase tracking-[.08em] text-faint">
              repository
            </span>
            <Input
              id={repoFieldId}
              value={repoText}
              error={repoProblem !== null}
              placeholder="mattpocock/skills"
              autoFocus={!updating}
              disabled={updating}
              data-testid="skill-import-repo"
              onChange={(event) => setRepoText(event.target.value)}
            />
          </label>
          <label
            className="flex w-[150px] flex-none flex-col gap-1"
            htmlFor={refFieldId}
          >
            <span className="text-[10px] uppercase tracking-[.08em] text-faint">
              ref (optional)
            </span>
            <Input
              id={refFieldId}
              value={refText}
              placeholder="default branch"
              disabled={updating}
              data-testid="skill-import-ref"
              onChange={(event) => setRefText(event.target.value)}
            />
          </label>
        </div>
        {repoProblem && (
          <span
            className="text-[11px] text-danger"
            data-testid="skill-import-repo-error"
          >
            {repoProblem}
          </span>
        )}

        <div className="flex items-center gap-2">
          {updating ? (
            browsing && <MarkSpinner />
          ) : (
            <Button
              type="submit"
              variant="secondary"
              data-testid="skill-import-browse"
              disabled={browsing || ownerRepoError(repoText) !== null}
            >
              {browsing ? <MarkSpinner /> : "Browse skills"}
            </Button>
          )}
          {offer && (
            <span className="text-[11px] text-faint" data-testid="skill-import-sha">
              {offer.ref}
              {offer.resolved_sha && ` · ${offer.resolved_sha}`}
            </span>
          )}
        </div>

        {offerError && (
          <span className="text-[11px] text-danger" data-testid="skill-import-error">
            {offerError.message}
          </span>
        )}
      </form>

      {offer && (
        <>
          {offer.skills.length === 0 ? (
            <span className="text-[11px] text-dim" data-testid="skill-import-empty">
              {offer.owner_repo} holds no skills — no directory in it has a SKILL.md.
            </span>
          ) : (
            <div
              data-testid="skill-import-list"
              className="max-h-[280px] overflow-y-auto rounded-md border border-border"
            >
              {offer.skills.map((skill) => {
                const checked = picked.includes(skill.name);
                const pickable = isPickable(skill);
                return (
                  <Checkbox
                    key={skill.path}
                    title={
                      pickable
                        ? skill.path
                        : `${skill.path} — ${skill.unavailable_reason}`
                    }
                    label={
                      pickable
                        ? updating
                          ? `Keep /${skill.name}`
                          : `Import /${skill.name}`
                        : `${skill.name} cannot be taken: ${skill.unavailable_reason}`
                    }
                    testId={`skill-import-pick-${skill.name}`}
                    checked={checked && pickable}
                    disabled={!pickable}
                    onChange={() => setPicked((prev) => togglePicked(prev, skill.name))}
                    className={cn(
                      "flex w-full items-start px-2.5 py-1.5",
                      !pickable && "opacity-60",
                      checked && pickable && "bg-selected",
                      pickable && !checked && "hover:bg-hover",
                    )}
                  >
                    <span className="flex min-w-0 flex-1 flex-col">
                      <span className="truncate text-[11px] text-bright">
                        {`/${skill.name}`}
                      </span>
                      {pickable
                        ? skill.description && (
                            <span className="truncate text-[10px] text-dim">
                              {skill.description}
                            </span>
                          )
                        : skill.unavailable_reason && (
                            <span
                              className="truncate text-[10px] text-attention"
                              data-testid={`skill-import-blocked-${skill.name}`}
                            >
                              {skill.unavailable_reason}
                            </span>
                          )}
                    </span>
                  </Checkbox>
                );
              })}
            </div>
          )}

          {gone.length > 0 && (
            <span
              className="text-[11px] text-attention"
              data-testid="skill-import-gone"
            >
              Gone upstream, deleted on apply:{" "}
              {gone.map((name) => `/${name}`).join(", ")}
            </span>
          )}

          {submitError && (
            <span
              className="text-[11px] text-danger"
              data-testid="skill-import-submit-error"
            >
              {submitError}
            </span>
          )}

          <div className="flex items-center justify-end gap-2">
            <Button variant="quiet" onClick={onClose}>
              Cancel
            </Button>
            <Button
              variant="primary"
              data-testid="skill-import-submit"
              disabled={
                pending || !canImport(offer.owner_repo, livePicks, offer.skills)
              }
              onClick={submit}
            >
              {pending ? (
                <MarkSpinner />
              ) : (
                `${updating ? "Apply" : "Import"} ${livePicks.length} skill${
                  livePicks.length === 1 ? "" : "s"
                }`
              )}
            </Button>
          </div>
        </>
      )}
    </Modal>
  );
}
