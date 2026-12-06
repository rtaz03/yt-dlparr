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

// Loads a cookies.txt into this browser, by file picker or paste, with the
// export steps (design: Cookies, "Rotation"). Errors name a line at most,
// never echo the text, and are announced as alerts.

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
        message: "This browser couldn't save the cookies. Try again.",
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
          <DialogTitle>Load cookies</DialogTitle>
          <DialogDescription>
            Cookies let yt-dlp fetch videos you must sign in to see. They stay
            in this browser and go to the server only with jobs that use them.
          </DialogDescription>
        </DialogHeader>
        <ol className="flex list-decimal flex-col gap-1 pl-5 text-soft-foreground">
          <li>Open a private window and sign in to the site.</li>
          <li>
            Export its cookies with a browser extension that saves cookies.txt
            in Netscape format.
          </li>
          <li>
            Close the private window without signing out, so the cookies stay
            valid.
          </li>
        </ol>
        <div className="flex flex-col gap-1.5">
          <label htmlFor={fileId} className="font-medium">
            Choose a file
          </label>
          <input
            id={fileId}
            type="file"
            accept=".txt,text/plain"
            onChange={onFile}
            aria-invalid={fileError ? true : undefined}
            aria-describedby={fileError ? errorId : undefined}
            className="rounded-lg text-sm text-muted-foreground file:mr-3 file:h-9 file:cursor-pointer file:rounded-full file:border file:border-input file:bg-surface file:px-4 file:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background focus-visible:outline-none"
          />
          {fileError && (
            <p id={errorId} role="alert" className="text-sm text-destructive">
              {fileError}
            </p>
          )}
        </div>
        <div className="flex flex-col gap-1.5">
          <label htmlFor={pasteId} className="font-medium">
            Or paste it here
          </label>
          <Textarea
            id={pasteId}
            value={text}
            onChange={(e) => setText(e.target.value)}
            rows={5}
            spellCheck={false}
            autoComplete="off"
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
            Cancel
          </Button>
          <Button
            type="button"
            className="h-11 rounded-full px-4 md:h-9"
            onClick={() => save(text, "paste")}
          >
            Save cookies
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
