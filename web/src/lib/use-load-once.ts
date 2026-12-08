import { useEffect, useRef, useState } from "react";

export function useLoadOnce<T>(
  load: () => Promise<T>,
  onError?: (error: unknown) => void,
): [T | undefined, (value: T | undefined) => void] {
  const [first] = useState(() => load);
  const failed = useRef(onError);
  failed.current = onError;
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
      (error: unknown) => {
        if (live) failed.current?.(error);
      },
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
