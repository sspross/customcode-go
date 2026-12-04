// A press that starts inside the dialog and releases over the scrim fires `click`
// on the scrim (the common ancestor), so a click-only guard would close the
// dialog: `pointerdown` records where the press began.

import { type MouseEvent, type PointerEvent, useRef } from "react";

export function shouldDismissScrim(
  pressBeganOnScrim: boolean,
  clickLandedOnScrim: boolean,
): boolean {
  return pressBeganOnScrim && clickLandedOnScrim;
}

export interface ScrimDismissHandlers {
  onPointerDown: (event: PointerEvent<HTMLDivElement>) => void;
  onClick: (event: MouseEvent<HTMLDivElement>) => void;
}

export function useScrimDismiss(onDismiss: () => void): ScrimDismissHandlers {
  const pressBeganOnScrim = useRef(false);
  return {
    onPointerDown: (event) => {
      pressBeganOnScrim.current = event.target === event.currentTarget;
    },
    onClick: (event) => {
      const beganOnScrim = pressBeganOnScrim.current;
      pressBeganOnScrim.current = false;
      if (shouldDismissScrim(beganOnScrim, event.target === event.currentTarget)) {
        onDismiss();
      }
    },
  };
}
