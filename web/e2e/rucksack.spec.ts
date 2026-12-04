import type { Page } from "@playwright/test";
import { createAccount } from "./support/account";
import { expect, test } from "./support/test";

const SHARED_NOTE = "config-dir-entry-shared:notes/today.md";
const CLAUDE_NOTE = "config-dir-entry-claude:notes/today.md";

async function openRucksack(page: Page): Promise<void> {
  await page.getByTestId("open-rucksack").click();
  await expect(page.getByTestId("rucksack-view")).toBeVisible();
}

async function typeIntoEditor(page: Page, text: string): Promise<void> {
  await page.getByTestId("config-dir-file-text").getByRole("textbox").click();
  await page.keyboard.type(text);
}

test("a file created and saved in the Rucksack is there after a reload", async ({
  page,
  server,
}) => {
  await createAccount(page, server);
  await openRucksack(page);

  await page.getByTestId("config-dir-add-shared").click();
  await page.getByTestId("config-dir-add-file-shared").click();
  await page.getByTestId("config-dir-new-name").fill("notes/today.md");
  await page.getByTestId("config-dir-new-submit").click();
  await expect(page.getByTestId("config-dir-file-breadcrumb")).toContainText(
    "today.md",
  );

  await typeIntoEditor(page, "carried onto every Machine");
  await expect(page.getByTestId("config-dir-file-dirty")).toBeVisible();
  await page.getByTestId("config-dir-file-save").click();
  await expect(page.getByTestId("config-dir-file-dirty")).toHaveCount(0);

  await page.reload();
  await openRucksack(page);
  await page.getByTestId(SHARED_NOTE).click();
  await expect(page.getByTestId("config-dir-file-text")).toContainText(
    "carried onto every Machine",
  );
});

test("a shared file is overridden for one Harness and the override deleted", async ({
  page,
  server,
}) => {
  await createAccount(page, server);
  await openRucksack(page);

  await page.getByTestId("config-dir-add-shared").click();
  await page.getByTestId("config-dir-add-file-shared").click();
  await page.getByTestId("config-dir-new-name").fill("notes/today.md");
  await page.getByTestId("config-dir-new-submit").click();
  await expect(page.getByTestId(SHARED_NOTE)).toBeVisible();

  await page.getByTestId("config-dir-entry-result:notes").click();
  await page.getByTestId("config-dir-entry-result:notes/today.md").hover();
  await page.getByTestId("config-dir-override-result:notes/today.md").click();
  await page.getByTestId("config-dir-override-confirm").click();

  const overrideRow = page
    .getByTestId("config-dir-column-harness")
    .getByTestId(CLAUDE_NOTE);
  await expect(overrideRow).toBeVisible();
  await overrideRow.hover();
  await page.getByTestId("config-dir-delete-claude:notes/today.md").click();
  await page.getByTestId("config-dir-delete-confirm").click();
  await expect(page.getByTestId(CLAUDE_NOTE)).toHaveCount(0);
  await expect(page.getByTestId(SHARED_NOTE).first()).toBeVisible();
});

test("customcode's own files are listed read-only", async ({ page, server }) => {
  await createAccount(page, server);
  await openRucksack(page);

  const shipped = page
    .getByTestId("config-dir-column-harness")
    .getByTestId("config-dir-entry-claude:CUSTOMCODE.md");
  await shipped.click();
  await expect(page.getByTestId("config-dir-file-save")).toHaveText("read only");
  await expect(page.getByTestId("config-dir-file-save")).toHaveAttribute(
    "title",
    /ships with the server and is rewritten when the server starts/,
  );
});
