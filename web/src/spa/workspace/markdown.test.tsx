// @vitest-environment jsdom

import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { MarkdownPreview } from "@/workspace/markdown";

afterEach(cleanup);

describe("MarkdownPreview", () => {
  it("keeps embedded HTML as text, so a pasted script can never execute", () => {
    const pasted = '<script>window.pwned = true</script>\n\n<img src="x" onerror="1">';
    const { container } = render(<MarkdownPreview text={pasted} />);
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("img")).toBeNull();
    expect(container.textContent).toContain("<script>window.pwned = true</script>");
  });
});
