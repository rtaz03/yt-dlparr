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

export function shareCSPNonce(): void {
  if (cspNonce) {
    (globalThis as { __webpack_nonce__?: string }).__webpack_nonce__ = cspNonce;
  }
}
