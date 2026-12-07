// The page's style nonce. The server's Content-Security-Policy allows only
// stylesheets from its own origin, plus <style> elements carrying the nonce it
// writes into index.html's <meta property="csp-nonce"> for each page. Radix
// adds such elements at run time: the Select viewport's (given the nonce as a
// prop) and react-remove-scroll's scroll lock for dialogs, sheets and selects,
// which reads it from get-nonce. get-nonce falls back to the
// __webpack_nonce__ global, which shareCSPNonce sets; the bundle keeps only that
// path, so no direct dependency on get-nonce is needed. The browser hides the
// nonce attribute from CSS, so only the .nonce property reads it.

const placeholder = "CSP_NONCE";

function readNonce(): string | undefined {
  if (typeof document === "undefined") return undefined;
  const meta = document.querySelector<HTMLMetaElement>(
    'meta[property="csp-nonce"]',
  );
  const nonce = meta?.nonce;
  return nonce && nonce !== placeholder ? nonce : undefined;
}

export const cspNonce = readNonce();

/** Hands the nonce to the libraries that add <style> elements themselves. */
export function shareCSPNonce(): void {
  if (cspNonce) {
    (globalThis as { __webpack_nonce__?: string }).__webpack_nonce__ = cspNonce;
  }
}
