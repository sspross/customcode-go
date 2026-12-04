// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { installAnchorOpen } from "./anchor-open";

function installAndCapture(): { clicked: HTMLAnchorElement[] } {
  const clicked: HTMLAnchorElement[] = [];
  document.addEventListener("click", (event) => {
    if (event.target instanceof HTMLAnchorElement) clicked.push(event.target);
    event.preventDefault();
  });
  installAnchorOpen(window);
  return { clicked };
}

describe("installAnchorOpen", () => {
  it("opens a URL by clicking an anchor targeting a new tab", () => {
    const { clicked } = installAndCapture();

    window.open("https://example.com/path", "_blank", "noopener,noreferrer");

    expect(clicked).toHaveLength(1);
    expect(clicked[0].href).toBe("https://example.com/path");
    expect(clicked[0].target).toBe("_blank");
    expect(clicked[0].rel).toBe("noopener noreferrer");
  });

  it("accepts a URL object", () => {
    const { clicked } = installAndCapture();

    window.open(new URL("https://example.com/from-url-object"));

    expect(clicked).toHaveLength(1);
    expect(clicked[0].href).toBe("https://example.com/from-url-object");
  });

  it("returns null and leaves no anchor behind in the document", () => {
    installAndCapture();

    const opened = window.open("https://example.com");

    expect(opened).toBeNull();
    expect(document.querySelectorAll("a")).toHaveLength(0);
  });

  it("does nothing without a URL", () => {
    const { clicked } = installAndCapture();

    expect(window.open()).toBeNull();
    expect(window.open("")).toBeNull();
    expect(clicked).toHaveLength(0);
  });
});
