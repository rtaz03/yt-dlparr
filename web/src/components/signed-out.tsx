import { useLingui } from "@lingui/react/macro";
import { appName } from "@/components/header.tsx";
import { Button } from "@/components/ui/button";
import { codeMessage } from "@/i18n/messages.ts";

export function SignedOut() {
  const { t } = useLingui();
  return (
    <main className="flex min-h-svh flex-col items-center justify-center gap-4 bg-glow px-4 text-center">
      <h1 className="text-base font-semibold">{appName}</h1>
      <p className="max-w-[40ch] text-sm text-muted-foreground">
        {codeMessage("sign_in_required")}
      </p>
      <Button type="button" onClick={() => location.reload()}>
        {t`Reload`}
      </Button>
    </main>
  );
}
