import { expect, type Page } from "@playwright/test";

const CONFIG_DIR_APPLY_TIMEOUT_MS = 30_000;

export async function openTheFirstTerminal(page: Page): Promise<void> {
  const open = page.getByTestId("session-open-terminal");
  await expect(open).toBeEnabled({ timeout: CONFIG_DIR_APPLY_TIMEOUT_MS });
  await open.click();
}
