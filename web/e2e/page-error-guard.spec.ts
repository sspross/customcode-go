import { expect, test } from "./support/test";

const THROWING_SCRIPT = 'throw new Error("thrown by the test");';

test("an uncaught error in a page fails the test at its end", async ({
  page,
  server,
}) => {
  test.fail();
  await page.goto(`${server.url}/accounts/login/`);
  const thrown = page.waitForEvent("pageerror");
  await page.addScriptTag({ content: THROWING_SCRIPT });
  await thrown;
});

test("an uncaught error in a page is recorded", async ({
  page,
  server,
  uncaughtPageErrors,
}) => {
  await page.goto(`${server.url}/accounts/login/`);
  await page.addScriptTag({ content: THROWING_SCRIPT });

  await expect.poll(() => uncaughtPageErrors).toEqual(["Error: thrown by the test"]);
  uncaughtPageErrors.length = 0;
});
