import { useCallback, useState } from "react";
import { readStoredChoice, writeStoredChoice } from "@/lib/stored-choice";

export type StoredChoiceUpdate<T> = T | ((current: T) => T);

export type StoredChoice<T> = [T, (next: StoredChoiceUpdate<T>) => void];

function isUpdater<T>(next: StoredChoiceUpdate<T>): next is (current: T) => T {
  return typeof next === "function";
}

export function useStoredChoice<T>(
  key: string,
  parse: (raw: string | null) => T,
  serialize: (value: T) => string = String,
): StoredChoice<T> {
  const [value, setValue] = useState<T>(() => parse(readStoredChoice(key)));

  const set = useCallback(
    (next: StoredChoiceUpdate<T>) => {
      setValue((current) => {
        const resolved = isUpdater(next) ? next(current) : next;
        writeStoredChoice(key, serialize(resolved));
        return resolved;
      });
    },
    [key, serialize],
  );

  return [value, set];
}
