import { msg } from "@lingui/core/macro";
import { toast } from "sonner";
import { useEventCallback } from "usehooks-ts";
import { i18n } from "@/i18n/i18n.ts";
import { errorMessage } from "@/lib/error-message.ts";
import { type RetrySource, useJobActions } from "@/lib/jobs-context.tsx";

export type CardActions = {
  onCancel: (id: string) => void;
  onRetry: (source: RetrySource) => void;
  onRemove: (id: string) => void;
  onClear: () => void;
};

function run(action: Promise<unknown>) {
  action.catch((err: unknown) => toast.error(errorMessage(err)));
}

export function useCardActions(onNeedCookies: () => void): CardActions {
  const { cancel, remove, retry, clearHistory } = useJobActions();
  const onCancel = useEventCallback((id: string) => run(cancel(id)));
  const onRemove = useEventCallback((id: string) => run(remove(id)));
  const onClear = useEventCallback(() => run(clearHistory()));
  const onRetry = useEventCallback((source: RetrySource) =>
    run(
      retry(source).then((result) => {
        if (result === "needs-cookies") {
          toast.info(
            i18n._(
              msg`Load your cookies in Advanced options, Sign-in, then retry.`,
            ),
          );
          onNeedCookies();
        }
      }),
    ),
  );
  return { onCancel, onRetry, onRemove, onClear };
}
