// The fetch used by every generated call (orval.config.ts `mutator`). It
// returns `{data, status, headers}` like Orval's own fetch client, but reads
// a body that isn't valid JSON (a proxy's error page, say) as text instead
// of throwing, so client.ts can still report the status.

const noBody = [204, 205, 304];

function isJSON(contentType: string | null): boolean {
  const type = contentType?.split(";")[0]?.trim().toLowerCase() ?? "";
  return type === "application/json" || type.endsWith("+json");
}

export const apiFetch = async <T>(
  url: string,
  init?: RequestInit,
): Promise<T> => {
  const res = await fetch(url, init);
  let data: unknown = null;
  if (!noBody.includes(res.status)) {
    const text = await res.text();
    data = text;
    if (isJSON(res.headers.get("Content-Type"))) {
      try {
        data = JSON.parse(text);
      } catch {
        // Keep the text; the caller treats it as an unreadable body.
      }
    }
  }
  return { data, status: res.status, headers: res.headers } as T;
};
