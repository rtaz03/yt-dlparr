import { msg } from "@lingui/core/macro";
import { i18n } from "@/i18n/i18n.ts";

const noBody = [204, 205, 304];

export class NetworkError extends Error {
  constructor(options?: ErrorOptions) {
    super(i18n._(msg`Can't reach the server. Check it's running.`), options);
    this.name = "NetworkError";
  }
}

function isJSON(contentType: string | null): boolean {
  const type = contentType?.split(";")[0]?.trim().toLowerCase() ?? "";
  return type === "application/json" || type.endsWith("+json");
}

const parseJsonOrKeepText = (text: string): unknown => {
  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
};

export const apiFetch = async <T>(
  url: string,
  init?: RequestInit,
): Promise<T> => {
  try {
    const res = await fetch(url, init);
    let data: unknown = null;
    if (!noBody.includes(res.status)) {
      const text = await res.text();
      data = isJSON(res.headers.get("Content-Type"))
        ? parseJsonOrKeepText(text)
        : text;
    }
    return { data, status: res.status, headers: res.headers } as T;
  } catch (err) {
    if (err instanceof TypeError) throw new NetworkError({ cause: err });
    throw err;
  }
};
