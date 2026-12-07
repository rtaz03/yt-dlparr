import type { ReactNode } from "react";

export function withValue(
  text: string,
  value: string,
  wrap: (value: string) => ReactNode,
): ReactNode {
  const at = value === "" ? -1 : text.indexOf(value);
  if (at < 0) return text;
  return (
    <>
      {text.slice(0, at)}
      {wrap(value)}
      {text.slice(at + value.length)}
    </>
  );
}
