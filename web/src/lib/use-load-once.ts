import { useEffect, useState } from "react";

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
