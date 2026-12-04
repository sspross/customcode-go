import { watchPendingDrop } from "@/queries/pending-drops";
import { postTerminalDrop } from "@/queries/post-terminal-drop";

export const FILE_DROP_MAX_SIZE_MB = 25;
const MAX_BYTES = FILE_DROP_MAX_SIZE_MB * 1024 * 1024;

export function namedFile(file: File): File {
  if (file.name) return file;
  const ext = file.type.split("/")[1] || "bin";
  return new File([file], `pasted-image.${ext}`, { type: file.type });
}

function serverMessage(error: unknown, fallback: string): string {
  if (error && typeof error === "object" && "detail" in error) {
    const detail = (error as { detail?: unknown }).detail;
    if (typeof detail === "string" && detail) return detail;
  }
  return fallback;
}

export function acceptedDropId(data: unknown): string | null {
  if (data && typeof data === "object") {
    const dropId = (data as { drop_id?: unknown }).drop_id;
    if (typeof dropId === "string" && dropId) return dropId;
    if (typeof dropId === "number") return String(dropId);
  }
  return null;
}

async function uploadOne(terminalId: number, file: File): Promise<string | null> {
  const { data, error } = await postTerminalDrop(terminalId, file);
  if (error) throw new Error(serverMessage(error, `Couldn't send ${file.name}`));
  return acceptedDropId(data);
}

export interface DropContext {
  terminalId: number;
  machineName: string;
  showToast: (message: string) => void;
  focus: (terminalId: number) => void;
}

export async function sendFilesToTerminal(
  files: File[],
  ctx: DropContext,
): Promise<void> {
  for (const raw of files) {
    const file = namedFile(raw);
    if (file.size > MAX_BYTES) {
      ctx.showToast(
        `${file.name} is over the ${FILE_DROP_MAX_SIZE_MB} MB limit — skipped`,
      );
      continue;
    }
    ctx.showToast(`Uploading ${file.name} → ${ctx.machineName}…`);
    try {
      const dropId = await uploadOne(ctx.terminalId, file);
      if (dropId != null) {
        watchPendingDrop(dropId, {
          fileName: file.name,
          terminalId: ctx.terminalId,
          showToast: ctx.showToast,
          focus: ctx.focus,
        });
      }
    } catch (err) {
      ctx.showToast(err instanceof Error ? err.message : `Couldn't send ${file.name}`);
    }
  }
}
