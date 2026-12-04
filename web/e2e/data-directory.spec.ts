import { dirname } from "node:path";
import { createAccount } from "./support/account";
import { buildLaterRelease } from "./support/later-release";
import { ServerExited } from "./support/server";
import { expect, test } from "./support/test";

const LATER_RELEASE_BUILD_TIMEOUT_MS = 300_000;

test("a restart on the same data directory keeps the login", async ({
  page,
  server,
  startServer,
}) => {
  await createAccount(page, server);
  await expect(page.getByTestId("session-next-action")).toHaveText("Enroll a Machine");

  await server.stop();
  const restarted = await startServer({ port: server.port });
  await page.goto(restarted.url);

  await expect(page).toHaveURL(`${restarted.url}/`);
  await expect(page.getByTestId("session-next-action")).toHaveText("Enroll a Machine");
  await expect(page.getByRole("contentinfo")).toContainText("owner");
});

test("an older binary refuses a data directory a later release upgraded", async ({
  dataDirectory,
  server,
  startServer,
}) => {
  test.setTimeout(LATER_RELEASE_BUILD_TIMEOUT_MS);
  await server.stop();
  const laterRelease = await buildLaterRelease(dirname(dataDirectory));
  const upgrading = await startServer({ binary: laterRelease });
  await upgrading.stop();

  const refused = await startServer().then(
    () => null,
    (failure: unknown) => failure,
  );

  expect(refused).toBeInstanceOf(ServerExited);
  const exited = refused as ServerExited;
  expect(exited.exitCode).toBe(1);
  expect(exited.stderr).toBe(
    "customcode serve: the database is newer than this binary: it holds the migration 999912312359_from_a_later_release, which this binary does not know; it was last written by version later; start the newer binary instead\n",
  );

  const stillServes = await startServer({ binary: laterRelease });
  expect(stillServes.port).toBeGreaterThan(0);
});
