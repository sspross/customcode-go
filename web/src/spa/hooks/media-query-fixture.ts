import { vi } from "vitest";

export interface MediaQueryFixture {
  set: (query: string, matches: boolean) => void;
}

type MediaQueryListStub = Pick<
  MediaQueryList,
  "matches" | "addEventListener" | "removeEventListener"
>;

export function installMatchMedia(initial: Record<string, boolean>): MediaQueryFixture {
  const state = new Map<string, boolean>(Object.entries(initial));
  const listeners = new Map<string, Set<() => void>>();
  vi.stubGlobal(
    "matchMedia",
    (query: string): MediaQueryListStub => ({
      get matches() {
        return state.get(query) ?? false;
      },
      addEventListener: (_type: string, listener: unknown) => {
        const registered = listeners.get(query) ?? new Set<() => void>();
        registered.add(listener as () => void);
        listeners.set(query, registered);
      },
      removeEventListener: (_type: string, listener: unknown) => {
        listeners.get(query)?.delete(listener as () => void);
      },
    }),
  );
  return {
    set: (query, matches) => {
      state.set(query, matches);
      for (const listener of listeners.get(query) ?? []) listener();
    },
  };
}
