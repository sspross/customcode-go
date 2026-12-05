import { apiClient } from "@/api/client";

export async function postTerminalDrop(
  terminalId: number,
  file: File,
): Promise<{ data?: unknown; error?: unknown }> {
  const form = new FormData();
  form.append("file", file);
  const multipartBodyTheSchemaTypesAsJson = form as unknown as { file: string };
  return apiClient.POST("/api/terminals/{terminal_id}/drop", {
    params: { path: { terminal_id: terminalId } },
    body: multipartBodyTheSchemaTypesAsJson,
  });
}
