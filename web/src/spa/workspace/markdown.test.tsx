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

  it("shows a remote image as a link, so the browser requests no other host", () => {
    const { container } = render(
      <MarkdownPreview text="See ![the chart](https://host.example/x.png) here" />,
    );
    expect(container.querySelector("img")).toBeNull();
    const links = [...container.querySelectorAll("a")];
    expect(links.map((link) => [link.getAttribute("href"), link.textContent])).toEqual([
      ["https://host.example/x.png", "the chart"],
    ]);
  });

  it("names an image without a description by its address", () => {
    const { container } = render(
      <MarkdownPreview text="![](https://host.example/x.png)" />,
    );
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("a")?.textContent).toBe(
      "https://host.example/x.png",
    );
  });

  it("shows an image defined by reference as a link too", () => {
    const text = "![the chart][chart]\n\n[chart]: https://host.example/x.png";
    const { container } = render(<MarkdownPreview text={text} />);
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("a")?.getAttribute("href")).toBe(
      "https://host.example/x.png",
    );
    expect(container.querySelector("a")?.textContent).toBe("the chart");
  });

  it("keeps the one link around a linked image and drops the image's address", () => {
    const text =
      "[![badge](https://host.example/badge.svg)](https://docs.example/page)";
    const { container } = render(<MarkdownPreview text={text} />);
    expect(container.querySelector("img")).toBeNull();
    const links = [...container.querySelectorAll("a")];
    expect(links.map((link) => [link.getAttribute("href"), link.textContent])).toEqual([
      ["https://docs.example/page", "badge"],
    ]);
    expect(container.innerHTML).not.toContain("badge.svg");
  });

  it("renders no element that loads a resource, whatever the Markdown holds", () => {
    const text = [
      "![a](https://host.example/a.png)",
      "![b](//host.example/b.png)",
      "![c](/static/c.png)",
      '<img src="https://host.example/d.png">',
      '<iframe src="https://host.example/"></iframe>',
      "| ![e](https://host.example/e.png) |\n| --- |",
    ].join("\n\n");
    const { container } = render(<MarkdownPreview text={text} />);
    expect(
      container.querySelectorAll("img, picture, source, video, audio, iframe, object"),
    ).toHaveLength(0);
    expect(container.querySelectorAll("[src], [srcset], [style]")).toHaveLength(0);
  });
});
