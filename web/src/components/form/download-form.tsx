import { ChevronDownIcon, LinkIcon } from "lucide-react";
import {
  type FormEvent,
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";
import { type CreateJobRequest, ProblemError } from "@/api/client.ts";
import type {
  AudioFormat,
  VideoContainer,
  VideoQuality,
} from "@/api/gen/api.schemas.ts";
import { CreateJobBody } from "@/api/gen/zod/jobs/jobs.ts";
import { Button } from "@/components/ui/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import {
  loadCookies,
  removeCookies,
  type SavedCookies,
} from "@/lib/cookies.ts";
import { useJobs } from "@/lib/jobs-context.tsx";
import {
  audioQualitySupported,
  buildRequest,
  defaultFormState,
  type FormState,
  hasSaveFolder,
  type SaveFolders,
} from "@/lib/options.ts";
import {
  AdvancedOptions,
  type AdvancedTab,
  visibleTabs,
} from "./advanced-options.tsx";
import {
  FieldError,
  pill,
  pillOff,
  pillOn,
  SwitchField,
  selectPill,
} from "./fields.tsx";

// The download form (design brief: Form and Advanced options): the URL pill
// with the Download button inside it, Type pills, Quality and Format
// selects, the delivery switches when the kind has a save folder, and the
// Advanced options. It submits through useJobs(); the Downloads panel shows
// the job from there on.

export type DownloadFormProps = {
  /** From /api/info; undefined until it answers. */
  saveFolders?: SaveFolders;
};

const videoQualities: { value: VideoQuality; label: string }[] = [
  { value: "best", label: "Best quality" },
  { value: "2160", label: "2160p" },
  { value: "1440", label: "1440p" },
  { value: "1080", label: "1080p" },
  { value: "720", label: "720p" },
  { value: "480", label: "480p" },
];

const videoContainers: { value: VideoContainer; label: string }[] = [
  { value: "mp4", label: "MP4" },
  { value: "mkv", label: "MKV" },
  { value: "webm", label: "WebM" },
];

const audioFormats: { value: AudioFormat; label: string }[] = [
  { value: "mp3", label: "MP3" },
  { value: "m4a", label: "M4A" },
  { value: "opus", label: "Opus" },
  { value: "flac", label: "FLAC" },
  { value: "wav", label: "WAV" },
  { value: "best", label: "Best available" },
];

const defaultAudioQuality = "default";

const audioQualities: { value: string; label: string }[] = [
  { value: defaultAudioQuality, label: "Default quality" },
  ...Array.from({ length: 11 }, (_, q) => ({
    value: String(q),
    label:
      q === 0
        ? "Quality 0 (best)"
        : q === 10
          ? "Quality 10 (smallest)"
          : `Quality ${q}`,
  })),
];

const langsMessage =
  "Use all, or up to 10 comma-separated language codes such as en or pt-BR.";

// Fields with a place of their own in the form; any other field's error
// goes in the form-level message.
const inlineFields = new Set([
  "url",
  "audioQuality",
  "saveToServer",
  "downloadToBrowser",
  "subtitles",
  "subtitleLangs",
  "embedThumbnail",
  "embedMetadata",
  "embedChapters",
  "sponsorblockMode",
  "sponsorblockCategories",
  "useCookies",
  "cookies",
]);

// Fields whose error takes focus, so it is read with the field.
const focusedFields = new Set(["url", "subtitleLangs"]);

const fieldTabs: Record<string, AdvancedTab> = {
  subtitles: "subtitles",
  subtitleLangs: "subtitles",
  embedThumbnail: "embed",
  embedMetadata: "embed",
  embedChapters: "embed",
  sponsorblockMode: "sponsorblock",
  sponsorblockCategories: "sponsorblock",
  useCookies: "signin",
  cookies: "signin",
};

// The server's messages for the fields zod checks, so an error reads the
// same whether the form or the server catches it.
function urlMessage(url: string, tooLong: boolean): string {
  if (url === "") return "Enter a video URL.";
  if (tooLong) return "The URL is too long (at most 2048 bytes).";
  return "Enter a full http:// or https:// URL.";
}

/** The request's invalid fields per the spec's zod schema, keyed by JSON name. */
function localFieldErrors(req: CreateJobRequest): Record<string, string> {
  const issues = CreateJobBody.safeParse(req).error?.issues ?? [];
  const fields: Record<string, string> = {};
  for (const issue of issues) {
    const name = issue.path.filter((p) => typeof p === "string").at(-1);
    if (typeof name !== "string" || name in fields) continue;
    fields[name] = issue.message;
  }
  if (fields.url !== undefined) {
    const tooLong = issues.some(
      (i) => i.code === "too_big" && i.path.at(-1) === "url",
    );
    fields.url = urlMessage(req.url, tooLong);
  }
  if (fields.subtitleLangs !== undefined) fields.subtitleLangs = langsMessage;
  return fields;
}

function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : "Something went wrong.";
}

type FocusRequest = { field: "url" | "subtitleLangs"; n: number };

export function DownloadForm({ saveFolders }: DownloadFormProps) {
  const { submit, signInRequest } = useJobs();
  const inputId = useId();
  const urlErrorId = useId();
  const rowHintId = useId();
  const advancedId = useId();
  const urlRef = useRef<HTMLInputElement>(null);
  const langsEl = useRef<HTMLInputElement | null>(null);
  const focusLangsOnMount = useRef(false);
  const langsRef = useCallback((el: HTMLInputElement | null) => {
    langsEl.current = el;
    if (el && focusLangsOnMount.current) {
      focusLangsOnMount.current = false;
      el.focus();
    }
  }, []);
  const [url, setUrl] = useState("");
  const [state, setState] = useState<FormState>(defaultFormState);
  const [cookies, setCookies] = useState<SavedCookies>();
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [tab, setTab] = useState<AdvancedTab>("subtitles");
  const [submitting, setSubmitting] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [focus, setFocus] = useState<FocusRequest>();

  useEffect(() => {
    let cancelled = false;
    loadCookies().then(
      (saved) => {
        if (!cancelled) setCookies(saved);
      },
      // Nothing saved as far as the form can tell.
      () => {},
    );
    return () => {
      cancelled = true;
    };
  }, []);

  // Retry asks for the Sign-in tab when it needs cookies this browser lacks.
  useEffect(() => {
    if (signInRequest === 0) return;
    setAdvancedOpen(true);
    setTab("signin");
  }, [signInRequest]);

  // Focus moves once the error has rendered, so the field is read with it.
  // The Languages field may mount a render later, when its tab opens.
  useEffect(() => {
    if (focus === undefined) return;
    if (focus.field === "url") urlRef.current?.focus();
    else if (langsEl.current) langsEl.current.focus();
    else focusLangsOnMount.current = true;
  }, [focus]);

  const tabs = visibleTabs(state);
  const shownTab = tabs.includes(tab) ? tab : (tabs[0] ?? "embed");
  const folder = hasSaveFolder(state, saveFolders);

  function change(patch: Partial<FormState>) {
    setState((s) => ({ ...s, ...patch }));
  }

  function showErrors(fields: Record<string, string>) {
    setErrors(fields);
    const names = Object.keys(fields);
    const tabbed = visibleTabs(state).find((t) =>
      names.some((n) => fieldTabs[n] === t),
    );
    if (tabbed) {
      setAdvancedOpen(true);
      setTab(tabbed);
    }
    const target = fields.url
      ? "url"
      : fields.subtitleLangs && tabbed === "subtitles"
        ? "subtitleLangs"
        : undefined;
    if (target) setFocus((f) => ({ field: target, n: (f?.n ?? 0) + 1 }));
  }

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    // The button is aria-disabled, not disabled, so it keeps focus while
    // busy; submits (click or Enter) are ignored here instead.
    if (submitting) return;
    setErrors({});
    setFormError(null);
    const req = buildRequest(url, state, saveFolders, cookies?.text);
    const invalid = localFieldErrors(req);
    if (Object.keys(invalid).length > 0) {
      showErrors(invalid);
      if (!Object.keys(invalid).every((n) => inlineFields.has(n))) {
        setFormError("Some fields are invalid.");
      }
      return;
    }
    setSubmitting(true);
    try {
      await submit(req);
      setUrl("");
    } catch (err) {
      const fields = err instanceof ProblemError ? err.fields : {};
      const names = Object.keys(fields);
      showErrors(fields);
      if (names.length === 0 || !names.every((n) => focusedFields.has(n))) {
        setFormError(errorMessage(err));
      }
    } finally {
      setSubmitting(false);
    }
  }

  async function onCookiesRemoved() {
    try {
      await removeCookies();
    } catch {
      // Forget them in this form even if the browser kept them.
    }
    setCookies(undefined);
    change({ useCookies: false });
  }

  const urlError = errors.url;
  const audioQualityReason =
    state.audioOnly && !audioQualitySupported(state)
      ? "Audio quality applies only to MP3 and M4A."
      : undefined;
  const audioQualityMessage = errors.audioQuality ?? audioQualityReason;
  const mp4Hint =
    !state.audioOnly &&
    state.videoContainer === "mp4" &&
    (state.videoQuality === "2160" || state.videoQuality === "1440")
      ? "MP4 above 1080p holds VP9 or AV1, which some players transcode. Choose MKV for the best stream."
      : undefined;
  const deliveryError = errors.downloadToBrowser ?? errors.saveToServer;

  return (
    <div className="flex flex-col gap-4">
      <form
        noValidate
        onSubmit={onSubmit}
        className="flex flex-col items-center gap-5"
      >
        <div className="flex w-full flex-col gap-2">
          <label
            htmlFor={inputId}
            className="pl-5 text-[13px] font-medium text-soft-foreground"
          >
            Video URL
          </label>
          <div className="flex h-14 items-center gap-2 rounded-full border border-input bg-surface pr-1.5 pl-4 shadow-[0_12px_40px_rgba(0,0,0,.35)] focus-within:ring-2 focus-within:ring-ring focus-within:ring-offset-2 focus-within:ring-offset-background has-aria-invalid:border-destructive md:h-15 md:gap-2.5 md:pr-2 md:pl-5">
            <LinkIcon
              className="hidden size-4.5 flex-none text-muted-foreground md:block"
              aria-hidden="true"
            />
            <input
              ref={urlRef}
              id={inputId}
              name="url"
              type="url"
              inputMode="url"
              autoComplete="off"
              placeholder="https://www.youtube.com/watch?v=…"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              aria-invalid={urlError ? true : undefined}
              aria-describedby={urlError ? urlErrorId : undefined}
              className="h-full min-w-0 flex-1 bg-transparent text-[15px] text-foreground outline-none placeholder:text-input"
            />
            <Button
              type="submit"
              aria-disabled={submitting ? true : undefined}
              className="h-11 flex-none rounded-full bg-action px-4 text-sm text-action-foreground hover:bg-action/90 md:px-5"
            >
              Download
            </Button>
          </div>
          {urlError && <FieldError id={urlErrorId}>{urlError}</FieldError>}
        </div>

        <div className="flex flex-col items-center gap-2">
          <div className="flex flex-wrap items-center justify-center gap-2 md:gap-2.5">
            <ToggleGroup
              type="single"
              aria-label="Type"
              value={state.audioOnly ? "audio" : "video"}
              onValueChange={(v) => {
                if (v) change({ audioOnly: v === "audio" });
              }}
              spacing={1}
            >
              <ToggleGroupItem
                value="video"
                className={`${pill} ${pillOff} ${pillOn} font-normal`}
              >
                Video
              </ToggleGroupItem>
              <ToggleGroupItem
                value="audio"
                className={`${pill} ${pillOff} ${pillOn} font-normal`}
              >
                Audio only
              </ToggleGroupItem>
            </ToggleGroup>
            <span
              aria-hidden="true"
              className="hidden h-5 w-px bg-divider sm:block"
            />
            {state.audioOnly ? (
              <>
                <PillSelect
                  label="Format"
                  value={state.audioFormat}
                  options={audioFormats}
                  onChange={(v) => change({ audioFormat: v as AudioFormat })}
                />
                <PillSelect
                  label="Audio quality"
                  value={
                    audioQualityReason || state.audioQuality === undefined
                      ? defaultAudioQuality
                      : String(state.audioQuality)
                  }
                  options={audioQualities}
                  onChange={(v) =>
                    change({
                      audioQuality:
                        v === defaultAudioQuality ? undefined : Number(v),
                    })
                  }
                  disabled={audioQualityReason !== undefined}
                  describedBy={audioQualityMessage ? rowHintId : undefined}
                />
              </>
            ) : (
              <>
                <PillSelect
                  label="Quality"
                  value={state.videoQuality}
                  options={videoQualities}
                  onChange={(v) => change({ videoQuality: v as VideoQuality })}
                />
                <PillSelect
                  label="Format"
                  value={state.videoContainer}
                  options={videoContainers}
                  onChange={(v) =>
                    change({ videoContainer: v as VideoContainer })
                  }
                />
              </>
            )}
          </div>
          {audioQualityMessage && (
            <p
              id={rowHintId}
              className={
                errors.audioQuality
                  ? "text-sm text-destructive"
                  : "text-xs text-muted-foreground"
              }
            >
              {audioQualityMessage}
            </p>
          )}
          {mp4Hint && (
            <p className="max-w-md text-center text-xs text-muted-foreground">
              {mp4Hint}
            </p>
          )}
        </div>

        {folder && (
          <div className="flex flex-col items-center gap-1">
            <div className="flex flex-wrap justify-center gap-x-7 gap-y-2.5">
              <SwitchField
                label="Save to server"
                checked={state.saveToServer}
                onCheckedChange={(saveToServer) => change({ saveToServer })}
                error={errors.saveToServer ? deliveryError : undefined}
              />
              <SwitchField
                label="Download to browser"
                checked={state.downloadToBrowser}
                onCheckedChange={(downloadToBrowser) =>
                  change({ downloadToBrowser })
                }
                error={errors.downloadToBrowser ? deliveryError : undefined}
              />
            </div>
          </div>
        )}

        <Collapsible
          open={advancedOpen}
          onOpenChange={setAdvancedOpen}
          className="flex w-full flex-col items-center gap-3"
        >
          <CollapsibleTrigger
            aria-controls={advancedId}
            className="group flex h-11 items-center gap-1.5 rounded-full px-3 text-muted-foreground transition-colors outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background md:h-9"
          >
            Advanced options
            <ChevronDownIcon
              className="size-4 transition-transform group-data-[state=open]:rotate-180"
              aria-hidden="true"
            />
          </CollapsibleTrigger>
          <CollapsibleContent asChild>
            <section
              id={advancedId}
              aria-label="Advanced options"
              className="w-full overflow-hidden rounded-[20px] border border-divider bg-surface/85"
            >
              <AdvancedOptions
                state={state}
                onChange={change}
                tab={shownTab}
                onTabChange={setTab}
                errors={errors}
                cookies={cookies}
                onCookiesSaved={setCookies}
                onCookiesRemoved={onCookiesRemoved}
                langsRef={langsRef}
              />
            </section>
          </CollapsibleContent>
        </Collapsible>
      </form>
      <div role="status" aria-live="polite" className="text-center">
        {formError && <p className="text-destructive">{formError}</p>}
      </div>
    </div>
  );
}

type PillSelectProps = {
  label: string;
  value: string;
  options: { value: string; label: string }[];
  onChange: (value: string) => void;
  disabled?: boolean;
  describedBy?: string;
};

function PillSelect({
  label,
  value,
  options,
  onChange,
  disabled,
  describedBy,
}: PillSelectProps) {
  return (
    <Select value={value} onValueChange={onChange} disabled={disabled}>
      <SelectTrigger
        aria-label={label}
        aria-describedby={describedBy}
        className={selectPill}
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent position="popper">
        {options.map((o) => (
          <SelectItem key={o.value} value={o.value}>
            {o.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
