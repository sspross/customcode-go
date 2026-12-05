import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import type { Page } from "@playwright/test";
import { createAccount } from "./support/account";
import type { Machine } from "./support/machine";
import { REPOSITORY_ROOT, type RunningServer } from "./support/server";
import { openTheFirstTerminal } from "./support/terminal";
import { tokenOfTheOnlyTerminal } from "./support/terminal-token";
import { expect, test } from "./support/test";

const MACHINE_NAME = "laptop";
const PROJECT_NAME = "notes";
const MAILED_NAME = "Field Report.MD";
const SERVED_NAME = "field-report.md";
const MAILED_CONTENT = "# Field report\n\nThe parcel holds 4711.\n";
const SKILL_FILE = join(
  REPOSITORY_ROOT,
  "internal/agentconfig/tree/shared/skills/customcode-parcel/SKILL.md",
);
const SKILL_EXAMPLE_FILE = "/tmp/build.log";
const SKILL_UPLOAD_COMMAND = /```sh\n(curl -sS -X POST[^`]*)```/;

async function enrollAndConnect(page: Page, machine: Machine): Promise<void> {
  await page.getByTestId("session-next-action").click();
  await page.getByLabel("Machine name").fill(MACHINE_NAME);
  await page.getByRole("button", { name: "Create" }).click();
  const command = (await page.getByTestId("install-command").textContent()) ?? "";
  const enrolling = await machine.run(command);
  expect(enrolling.stderr).toBe("");
  expect(enrolling.exitCode).toBe(0);
  machine.startOutpostInTheForeground();
  await expect(page.getByTestId("enroll-connected")).toBeVisible();
}

async function openATerminalInANewProject(page: Page): Promise<void> {
  await page.getByTestId("add-project").click();
  await page.getByLabel("Name", { exact: true }).fill(PROJECT_NAME);
  await page.getByLabel("Remote directory").fill("~");
  await page.getByRole("button", { name: "Add Project" }).click();
  await openTheFirstTerminal(page);
  await expect(page.getByTestId("terminal-pane")).toBeVisible();
}

function uploadCommandOfTheSkill(file: string): string {
  const documented = SKILL_UPLOAD_COMMAND.exec(readFileSync(SKILL_FILE, "utf8"));
  if (!documented) throw new Error(`${SKILL_FILE} documents no upload command`);
  return documented[1].replace(SKILL_EXAMPLE_FILE, file);
}

async function mailFromTheMachine(
  machine: Machine,
  server: RunningServer,
  token: string,
  file: string,
): Promise<string> {
  const mailing = await machine.run(
    [
      `export CUSTOMCODE_URL='${server.url}'`,
      `export CUSTOMCODE_TERMINAL_ID='${token}'`,
      uploadCommandOfTheSkill(file),
    ].join("\n"),
  );
  expect(mailing.stderr).toBe("");
  expect(mailing.exitCode).toBe(0);
  return mailing.stdout;
}

test("a file mailed with a terminal token waits in the browser and downloads as it was sent", async ({
  page,
  server,
  machine,
}) => {
  await createAccount(page, server);
  await enrollAndConnect(page, machine);
  await openATerminalInANewProject(page);
  const file = join(machine.home, MAILED_NAME);
  writeFileSync(file, MAILED_CONTENT);
  const token = tokenOfTheOnlyTerminal(server.dataDirectory) ?? "";
  expect(token).toMatch(/^[0-9a-f]{64}$/);

  let answered = "";
  await expect
    .poll(async () => {
      answered = await mailFromTheMachine(machine, server, token, file);
      return answered;
    })
    .toContain(`"filename":"${SERVED_NAME}"`);
  expect(JSON.parse(answered)).toEqual({
    parcel_id: expect.stringMatching(/^[0-9a-f]{32}$/),
    filename: SERVED_NAME,
    size_bytes: Buffer.byteLength(MAILED_CONTENT),
  });

  const row = page.getByTestId("parcel-row");
  await expect(row).toHaveCount(1);
  await expect(row).toContainText(SERVED_NAME);
  await expect(page.getByTestId("parcels-count")).toHaveText("1");
  await expect(row.getByRole("button")).toHaveCount(1);

  const downloading = page.waitForEvent("download");
  await row.getByTestId("parcel-download").click();
  const download = await downloading;
  expect(download.suggestedFilename()).toBe(SERVED_NAME);
  expect(readFileSync(await download.path(), "utf8")).toBe(MAILED_CONTENT);
  await expect(row).toHaveCount(1);

  await row.getByTestId("parcel-dismiss").click();
  await expect(page.getByTestId("parcels-empty")).toBeVisible();
  await expect(row).toHaveCount(0);
});
