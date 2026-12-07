import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "@fontsource-variable/geist";
import "@fontsource-variable/geist-mono";
import "./index.css";
import App from "./App.tsx";
import { detectLocale } from "./i18n/detect.ts";
import { activate, i18n, savedLocale } from "./i18n/i18n.ts";
import { sourceLocale } from "./i18n/locales.ts";
import { shareCSPNonce } from "./lib/csp-nonce.ts";

shareCSPNonce();

const root = document.getElementById("root");
if (!root) {
  throw new Error("Root element #root not found");
}

function render(container: HTMLElement) {
  createRoot(container).render(
    <StrictMode>
      <App />
    </StrictMode>,
  );
}

activate(detectLocale(savedLocale(), navigator.languages)).then(
  () => render(root),
  () => {
    i18n.loadAndActivate({ locale: sourceLocale, messages: {} });
    render(root);
  },
);
