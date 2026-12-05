// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { EnvItem, Project } from "@/api/types";
import { EnvironmentTable, type SelectedRow } from "@/workspace/environment-table";

const variable = (over: Partial<EnvItem> = {}): EnvItem => ({
  id: 1,
  name: "ANTHROPIC_API_KEY",
  value: "",
  secret: true,
  project_ids: [7],
  ...over,
});

const project = (id: number, name: string): Project => ({
  id,
  name,
  machine_id: null,
  machine_name: null,
  remote_dir: "~/src",
  enrollment_hint: "",
  color: "",
  pinned: false,
});

const PROJECTS = [project(7, "customcode"), project(8, "outpost")];

interface Handlers {
  onToggleCell?: (envId: number, projectId: number, next: boolean) => void;
  onSave?: (row: EnvItem | null, draft: unknown) => Promise<unknown>;
  onDelete?: (envId: number) => Promise<unknown>;
  revealed?: boolean;
}

function open(
  variables: EnvItem[],
  selected: SelectedRow = null,
  handlers: Handlers = {},
) {
  render(
    <EnvironmentTable
      variables={variables}
      projects={PROJECTS}
      revealed={handlers.revealed ?? false}
      selected={selected}
      onSelect={vi.fn()}
      onToggleCell={handlers.onToggleCell ?? vi.fn()}
      pendingCells={new Set<string>()}
      onSave={handlers.onSave ?? vi.fn().mockResolvedValue(undefined)}
      onDelete={handlers.onDelete ?? vi.fn().mockResolvedValue(undefined)}
    />,
  );
}

function type(testId: string, value: string) {
  fireEvent.change(screen.getByTestId(testId), { target: { value } });
}

afterEach(cleanup);

describe("the matrix", () => {
  it("draws a cell per Project carrying that row's reach", () => {
    open([variable()]);
    expect(screen.getByTestId("env-cell-1-7").matches(":checked")).toBe(true);
    expect(screen.getByTestId("env-cell-1-8").matches(":checked")).toBe(false);
  });

  it("toggles exactly the Project whose cell was ticked", () => {
    const onToggleCell = vi.fn();
    open([variable()], null, { onToggleCell });
    fireEvent.click(screen.getByTestId("env-cell-1-8"));
    expect(onToggleCell).toHaveBeenCalledWith(1, 8, true);
  });

  it("shows a secret as dots and a plain value as itself", () => {
    open([
      variable(),
      variable({ id: 2, name: "EDITOR", value: "vim", secret: false }),
    ]);
    expect(screen.getByText("vim")).not.toBeNull();
    expect(screen.getByText(/•+/)).not.toBeNull();
  });

  it("says a revealed secret is never read back, since the dots cannot lift", () => {
    open(
      [variable(), variable({ id: 2, name: "EDITOR", value: "vim", secret: false })],
      null,
      {
        revealed: true,
      },
    );
    expect(screen.getByText("never read back")).not.toBeNull();
    expect(screen.queryByText(/•+/)).toBeNull();
    expect(screen.getByText("vim")).not.toBeNull();
  });
});

describe("the edit line", () => {
  it("opens under the selected row, seeded from it", () => {
    open([variable({ secret: false, value: "vim", name: "EDITOR" })], 1);
    expect(screen.getByTestId("env-edit-line")).not.toBeNull();
    expect(screen.getByTestId("env-edit-name")).toHaveProperty("value", "EDITOR");
    expect(screen.getByTestId("env-edit-value")).toHaveProperty("value", "vim");
  });

  it("prints the server's own refusal, with the name in it", async () => {
    const refusal = "An environment variable named 'TZ' already exists.";
    const onSave = vi.fn().mockRejectedValue({ detail: refusal });
    open([variable({ secret: false, value: "vim", name: "EDITOR" })], 1, { onSave });
    type("env-edit-name", "TZ");
    fireEvent.click(screen.getByTestId("env-edit-save"));
    await waitFor(() =>
      expect(screen.getByTestId("env-edit-error").textContent).toBe(refusal),
    );
  });

  it("creates a variable from the draft row the + opens", async () => {
    const onSave = vi.fn().mockResolvedValue(undefined);
    open([], "draft", { onSave });
    type("env-edit-name", "TZ");
    type("env-edit-value", "Europe/Zurich");
    fireEvent.click(screen.getByTestId("env-edit-save"));
    await waitFor(() =>
      expect(onSave).toHaveBeenCalledWith(null, {
        name: "TZ",
        value: "Europe/Zurich",
        secret: false,
      }),
    );
  });

  it("refuses a nameless variable without asking the server", () => {
    const onSave = vi.fn();
    open([], "draft", { onSave });
    fireEvent.click(screen.getByTestId("env-edit-save"));
    expect(onSave).not.toHaveBeenCalled();
    expect(screen.getByTestId("env-edit-error")).not.toBeNull();
  });

  it("deletes the row it is open on, which takes it out of every Project", async () => {
    const onDelete = vi.fn().mockResolvedValue(undefined);
    open([variable()], 1, { onDelete });
    fireEvent.click(screen.getByTestId("env-edit-delete"));
    await waitFor(() => expect(onDelete).toHaveBeenCalledWith(1));
  });
});
