import type { EnvItem, EnvItemDraft } from "@/api/types";

export const SECRET_PLACEHOLDER = "•••••••• (re-enter to change)";

export type EnvCommitPlan =
  | { commit: false; error?: undefined }
  | { commit: false; error: string }
  | { commit: true; draft: EnvItemDraft; error?: undefined };

const SECRET_NEEDS_VALUE = "Re-enter the value to save changes to a secret variable.";
const SECRET_NEEDS_VALUE_TO_CREATE =
  "Enter the value: a secret cannot be read back once it is stored.";
const NAME_REQUIRED = "A variable needs a name.";

export function planEnvCommit(
  item: EnvItem | null,
  local: EnvItemDraft,
): EnvCommitPlan {
  if (local.name === "") return { commit: false, error: NAME_REQUIRED };

  if (item === null) {
    if (local.secret && local.value === "") {
      return { commit: false, error: SECRET_NEEDS_VALUE_TO_CREATE };
    }
    return { commit: true, draft: { ...local } };
  }

  const nameChanged = local.name !== item.name;
  const secretChanged = local.secret !== item.secret;

  if (item.secret) {
    if (local.value !== "") {
      return { commit: true, draft: { ...local } };
    }
    if (nameChanged || secretChanged) {
      return { commit: false, error: SECRET_NEEDS_VALUE };
    }
    return { commit: false };
  }

  const valueChanged = local.value !== item.value;
  if (nameChanged || secretChanged || valueChanged) {
    return { commit: true, draft: { ...local } };
  }
  return { commit: false };
}

export function envErrorMessage(
  error: unknown,
  fallback = "Could not save the change. Please try again.",
): string {
  if (!error || typeof error !== "object") return fallback;

  const detail = (error as { detail?: unknown }).detail;
  if (typeof detail === "string" && detail.trim() !== "") return detail;
  if (Array.isArray(detail)) {
    const msgs = detail
      .map((item) =>
        item && typeof item === "object" ? (item as { msg?: unknown }).msg : null,
      )
      .filter((msg): msg is string => typeof msg === "string" && msg.trim() !== "");
    if (msgs.length > 0) return msgs.join("; ");
  }

  const message = (error as { message?: unknown }).message;
  if (typeof message === "string" && message.trim() !== "") return message;

  return fallback;
}
