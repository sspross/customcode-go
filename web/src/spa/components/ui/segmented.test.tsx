// @vitest-environment jsdom

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { Segmented } from "@/components/ui/segmented";

afterEach(() => {
  cleanup();
});

it("names each option by its label alone, leaving its icon out", () => {
  render(
    <Segmented
      options={[
        { value: "one", label: "One", icon: <span>Icon one</span> },
        { value: "two", label: "Two", icon: <span>Icon two</span> },
      ]}
      value="one"
      onChange={() => {}}
      label="Choice"
    />,
  );

  expect(screen.getByRole("tab", { name: "One" })).toBeTruthy();
  expect(screen.getByRole("tab", { name: "Two" })).toBeTruthy();
});
