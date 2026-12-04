import { describe, expect, it } from "vitest";
import { shouldDismissScrim } from "@/components/ui/scrim-dismiss";

describe("shouldDismissScrim", () => {
  it("dismisses only when the gesture begins AND ends on the scrim", () => {
    expect(shouldDismissScrim(true, true)).toBe(true);
  });

  it("keeps the dialog when the press began inside it — the drag-out trap", () => {
    expect(shouldDismissScrim(false, true)).toBe(false);
  });

  it("keeps the dialog when the release lands back inside it", () => {
    expect(shouldDismissScrim(true, false)).toBe(false);
    expect(shouldDismissScrim(false, false)).toBe(false);
  });
});
