export type PaneFocusState = "typing" | "armed" | "idle";

export function paneFocusState(
  selected: boolean,
  keyboardFocusWithin: boolean,
): PaneFocusState {
  if (keyboardFocusWithin) return "typing";
  return selected ? "armed" : "idle";
}

export interface PaneFocusLook {
  ring: string;
  dimmed: boolean;
  headerWash: string;
  headerTintAlpha: string;
  headerLabel: string;
}

const LOOKS: Record<PaneFocusState, PaneFocusLook> = {
  typing: {
    ring: "ring-1 ring-inset ring-primary-edge/70",
    dimmed: false,
    headerWash: "bg-header-focus",
    headerTintAlpha: "40",
    headerLabel: "text-foreground",
  },
  armed: {
    ring: "ring-1 ring-inset ring-primary-edge/35",
    dimmed: false,
    headerWash: "bg-header-focus",
    headerTintAlpha: "30",
    headerLabel: "text-foreground",
  },
  idle: {
    ring: "",
    dimmed: true,
    headerWash: "bg-surface",
    headerTintAlpha: "1f",
    headerLabel: "text-header-idle",
  },
};

export function paneFocusLook(state: PaneFocusState): PaneFocusLook {
  return LOOKS[state];
}

export function keepsFocusOnFocusOut(
  relatedTarget: EventTarget | null,
  isInsideTerminal: (node: Node) => boolean,
): boolean {
  if (relatedTarget === null) return false;
  if (!isNode(relatedTarget)) return false;
  return isInsideTerminal(relatedTarget);
}

function isNode(target: EventTarget): target is Node {
  return typeof (target as Node).nodeType === "number";
}
