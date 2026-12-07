import { useEffect, useState } from "react";

function media(query: string): MediaQueryList | undefined {
  return typeof window.matchMedia === "function"
    ? window.matchMedia(query)
    : undefined;
}

/** Whether the query matches; fallback where matchMedia is missing (jsdom). */
export function useMediaQuery(query: string, fallback: boolean): boolean {
  const [matches, setMatches] = useState(
    () => media(query)?.matches ?? fallback,
  );
  useEffect(() => {
    const m = media(query);
    if (!m) return;
    const onChange = () => setMatches(m.matches);
    onChange();
    m.addEventListener("change", onChange);
    return () => m.removeEventListener("change", onChange);
  }, [query]);
  return matches;
}
