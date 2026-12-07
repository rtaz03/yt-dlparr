import { useEffect, useState } from "react";

/**
 * Loads a value once, on mount, and holds it. The load's answer is dropped
 * after unmount, once the value has been set, or when the load fails, so a
 * slow load never overwrites a newer value.
 */
export function useLoadOnce<T>(
  load: () => Promise<T>,
): [T | undefined, (value: T | undefined) => void] {
  const [first] = useState(() => load);
  const [held, setHeld] = useState<{ value: T | undefined; set: boolean }>({
    value: undefined,
    set: false,
  });
  useEffect(() => {
    let live = true;
    first().then(
      (value) => {
        if (live) setHeld((h) => (h.set ? h : { value, set: false }));
      },
      () => {},
    );
    return () => {
      live = false;
    };
  }, [first]);
  const [set] = useState(
    () => (value: T | undefined) => setHeld({ value, set: true }),
  );
  return [held.value, set];
}
