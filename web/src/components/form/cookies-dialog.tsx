import { useLingui } from "@lingui/react/macro";
import { type ChangeEvent, useId, useState } from "react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Textarea } from "@/components/ui/textarea";
import { checkCookies, type SavedCookies, saveCookies } from "@/lib/cookies.ts";

export type CookiesDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSaved: (saved: SavedCookies) => void;
};

type Problem = { source: "file" | "paste"; message: string };

export function CookiesDialog({
  open,
  onOpenChange,
  onSaved,
}: CookiesDialogProps) {
  const { t } = useLingui();
  const fileId = useId();
  const pasteId = useId();
  const errorId = useId();
  const [text, setText] = useState("");
  const [problem, setProblem] = useState<Problem>();

  function changeOpen(next: boolean) {
    if (!next) {
      setText("");
      setProblem(undefined);
    }
    onOpenChange(next);
  }

  async function save(value: string, source: Problem["source"]) {
    const message = checkCookies(value);
    if (message) {
      setProblem({ source, message });
      return;
    }
    try {
      onSaved(await saveCookies(value));
      changeOpen(false);
    } catch {
      setProblem({
        source,
        message: t`This browser couldn't save the cookies. Try again.`,
      });
    }
  }

  async function onFile(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    await save(await file.text(), "file");
  }

  const fileError = problem?.source === "file" ? problem.message : undefined;
  const pasteError = problem?.source === "paste" ? problem.message : undefined;

  return (
    <Dialog open={open} onOpenChange={changeOpen}>
      <DialogContent className="bg-card sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t`Load cookies`}</DialogTitle>
          <DialogDescription>
            {t`Cookies let yt-dlp fetch videos you must sign in to see. They stay in this browser and go to the server only with jobs that use them.`}
          </DialogDescription>
        </DialogHeader>
        <ol className="flex list-decimal flex-col gap-1 ps-5 text-soft-foreground">
          <li>{t`Open a private window and sign in to the site.`}</li>
          <li>
            {t`Export its cookies with a browser extension that saves cookies.txt in Netscape format.`}
          </li>
          <li>
            {t`Close the private window without signing out, so the cookies stay valid.`}
          </li>
        </ol>
        <div className="flex flex-col gap-1.5">
          <label htmlFor={fileId} className="font-medium">
            {t`Choose a file`}
          </label>
          <input
            id={fileId}
            type="file"
            accept=".txt,text/plain"
            onChange={onFile}
            aria-invalid={fileError ? true : undefined}
            aria-describedby={fileError ? errorId : undefined}
            className="rounded-lg text-sm text-muted-foreground file:me-3 file:h-9 file:cursor-pointer file:rounded-full file:border file:border-input file:bg-surface file:px-4 file:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background focus-visible:outline-none"
          />
          {fileError && (
            <p id={errorId} role="alert" className="text-sm text-destructive">
              {fileError}
            </p>
          )}
        </div>
        <div className="flex flex-col gap-1.5">
          <label htmlFor={pasteId} className="font-medium">
            {t`Or paste it here`}
          </label>
          <Textarea
            id={pasteId}
            value={text}
            onChange={(e) => setText(e.target.value)}
            rows={5}
            spellCheck={false}
            autoComplete="off"
            dir="ltr"
            aria-invalid={pasteError ? true : undefined}
            aria-describedby={pasteError ? errorId : undefined}
            className="field-sizing-fixed min-h-24 px-3 font-mono text-xs md:text-xs"
          />
          {pasteError && (
            <p id={errorId} role="alert" className="text-sm text-destructive">
              {pasteError}
            </p>
          )}
        </div>
        <DialogFooter className="bg-transparent">
          <Button
            type="button"
            variant="outline"
            className="h-11 rounded-full px-4 md:h-9"
            onClick={() => changeOpen(false)}
          >
            {t`Cancel`}
          </Button>
          <Button
            type="button"
            className="h-11 rounded-full px-4 md:h-9"
            onClick={() => save(text, "paste")}
          >
            {t`Save cookies`}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
