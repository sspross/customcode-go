import { afterEach, describe, expect, it, vi } from "vitest";
import {
  consumeCtrlArmed,
  isCtrlArmed,
  setCtrlArmed,
  subscribeCtrlArmed,
  toggleCtrlArmed,
} from "./ctrl-arm";

afterEach(() => setCtrlArmed(false));

describe("sticky Ctrl store", () => {
  it("starts disarmed", () => {
    expect(isCtrlArmed()).toBe(false);
  });

  it("toggles armed on and off", () => {
    toggleCtrlArmed();
    expect(isCtrlArmed()).toBe(true);
    toggleCtrlArmed();
    expect(isCtrlArmed()).toBe(false);
  });

  it("consume disarms after one keystroke and reports it was armed", () => {
    setCtrlArmed(true);
    expect(consumeCtrlArmed()).toBe(true);
    expect(isCtrlArmed()).toBe(false);
    expect(consumeCtrlArmed()).toBe(false);
  });

  it("consume is a no-op (false) when nothing is armed", () => {
    expect(consumeCtrlArmed()).toBe(false);
  });

  it("notifies subscribers on real changes only", () => {
    const listener = vi.fn();
    const unsubscribe = subscribeCtrlArmed(listener);
    setCtrlArmed(true);
    setCtrlArmed(true);
    consumeCtrlArmed();
    unsubscribe();
    setCtrlArmed(true);
    expect(listener).toHaveBeenCalledTimes(2);
  });
});
