import type { Page } from "@playwright/test";
import { expect, test } from "./support/test";

function fetchFrom(page: Page, target: string): Promise<null> {
  return page.evaluate(
    (address) =>
      fetch(address).then(
        () => null,
        () => null,
      ),
    target,
  );
}

test("a request that left the server fails the test at its end", async ({
  page,
  server,
}) => {
  test.fail();
  await page.goto(`${server.url}/accounts/login/`);
  await fetchFrom(page, "http://elsewhere.example/");
});

test("a fetch to another host is stopped and recorded", async ({
  page,
  server,
  requestsElsewhere,
}) => {
  await page.goto(`${server.url}/accounts/login/`);
  await fetchFrom(page, "http://elsewhere.example/");

  expect(requestsElsewhere.splice(0)).toEqual(["http://elsewhere.example/"]);
});

test("an image from another host is stopped and recorded", async ({
  page,
  server,
  requestsElsewhere,
}) => {
  await page.goto(`${server.url}/accounts/login/`);
  await page.evaluate(
    () =>
      new Promise((settled) => {
        const image = new Image();
        image.onload = settled;
        image.onerror = settled;
        image.src = "https://elsewhere.example/pixel.png";
      }),
  );

  expect(requestsElsewhere.splice(0)).toEqual(["https://elsewhere.example/pixel.png"]);
});

test("a WebSocket to another host is recorded", async ({
  page,
  server,
  requestsElsewhere,
}) => {
  await page.goto(`${server.url}/accounts/login/`);
  await page.evaluate(
    () =>
      new Promise((settled) => {
        const socket = new WebSocket("ws://elsewhere.example/");
        socket.onopen = settled;
        socket.onerror = settled;
      }),
  );

  expect(requestsElsewhere.splice(0)).toEqual(["ws://elsewhere.example/"]);
});

test("a request to another port of the server's host is stopped and recorded", async ({
  page,
  server,
  requestsElsewhere,
}) => {
  await page.goto(`${server.url}/accounts/login/`);
  await fetchFrom(page, "http://localhost:9/");

  expect(requestsElsewhere.splice(0)).toEqual(["http://localhost:9/"]);
});

test("the pages of the server itself record nothing", async ({
  page,
  server,
  requestsElsewhere,
}) => {
  await page.goto(`${server.url}/accounts/login/`);

  expect(requestsElsewhere).toEqual([]);
});
