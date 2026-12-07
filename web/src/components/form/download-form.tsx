import { ChevronDownIcon, LinkIcon, LoaderCircleIcon } from "lucide-react";
import {
  type KeyboardEvent,
  type SubmitEvent,
  useId,
  useRef,
  useState,
} from "react";
import { flushSync } from "react-dom";
import { Controller, useForm } from "react-hook-form";
import { useMediaQuery } from "usehooks-ts";
import { ProblemError } from "@/api/client.ts";
import type {
  AudioFormat,
  VideoContainer,
  VideoQuality,
} from "@/api/gen/api.schemas.ts";
import { Button } from "@/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import {
  loadCookies,
  removeCookies,
  type SavedCookies,
} from "@/lib/cookies.ts";
import { errorMessage } from "@/lib/error-message.ts";
import {
  type ErrorRoute,
  errorPath,
  type FormValues,
  fieldMessages,
  lazyResolver,
  type RequestSchema,
  type ResolverContext,
  routeErrors,
} from "@/lib/form-errors.ts";
import { useJobActions } from "@/lib/jobs-context.tsx";
import {
  audioFormats,
  type Choice,
  videoContainers,
  videoQualities,
} from "@/lib/option-labels.ts";
import {
  type AdvancedTab,
  audioQualitySupported,
  buildRequest,
  defaultFormState,
  hasSaveFolder,
  type SaveFolders,
  visibleTabs,
} from "@/lib/options.ts";
import { roomyScreen } from "@/lib/screen.ts";
import { useLoadOnce } from "@/lib/use-load-once.ts";
import { AdvancedOptions } from "./advanced-options.tsx";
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
// Advanced options. On wide, tall screens they open in a popover that stays
// below its button, scrolling inside, so it never moves or covers the URL
// field; on phones and short screens, in a bottom Sheet. The popover isn't
// portalled, so Tab and Shift+Tab move through it in the page's order, right
// after its button. react-hook-form holds the values and the errors, local
// and the server's; routeErrors decides which tab opens and what takes
// focus, since a field in the closed Advanced options isn't mounted. It
// submits through useJobActions(); the Downloads panel shows the job from
// there on, and onQueued tells the shell the server took it.

export type DownloadFormProps = {
  /** From /api/info; undefined until it answers. */
  saveFolders?: SaveFolders;
  /** Called after the server accepts a job, with the URL field. */
  onQueued?: (urlField: HTMLInputElement | null) => void;
};

const defaultAudioQuality = "default";

const audioQualities: Choice<string>[] = [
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

// The spec's zod schema is loaded on first submit (and prefetched when the
// URL field takes focus), so zod stays out of the main bundle.
function loadSchema(): Promise<RequestSchema> {
  return import("@/api/gen/zod/jobs/jobs.ts").then((m) => m.CreateJobBody);
}

const resolver = lazyResolver(loadSchema);

function defaultValues(): FormValues {
  return { url: "", ...defaultFormState() };
}

/**
 * The elements inside root that Tab stops at, in order, leaving out the
 * invisible guards Radix puts at the page's edges to catch focus.
 */
function tabStops(root: HTMLElement): HTMLElement[] {
  return [...root.querySelectorAll<HTMLElement>("*")].filter(
    (el) =>
      el.tabIndex >= 0 &&
      !el.matches(":disabled, [data-radix-focus-guard]") &&
      el.checkVisibility({ visibilityProperty: true }),
  );
}

/** Focuses the first invalid control inside the Advanced options. */
function focusFirstInvalid(root: HTMLElement) {
  const invalid = root.querySelector<HTMLElement>(
    '[aria-invalid="true"], [data-invalid]',
  );
  const target = invalid?.matches("fieldset")
    ? invalid.querySelector<HTMLElement>("button, input")
    : invalid;
  target?.focus();
}

export function DownloadForm({ saveFolders, onQueued }: DownloadFormProps) {
  const { submit, signInRequest } = useJobActions();
  const inputId = useId();
  const urlErrorId = useId();
  const rowHintId = useId();
  const wide = useMediaQuery(roomyScreen);
  const urlRef = useRef<HTMLInputElement>(null);
  const advancedRef = useRef<HTMLDivElement>(null);
  const advancedButton = useRef<HTMLButtonElement>(null);
  // Set while the Advanced options open to show an error: their opening
  // focuses the first invalid control instead of the first tab.
  const focusOnOpen = useRef(false);
  const [cookies, setCookies] = useLoadOnce(loadCookies);
  // Errors show only on submit and stay until the next one, as the server's
  // do; routeErrors moves focus, since most fields aren't always mounted.
  const {
    control,
    register,
    handleSubmit,
    watch,
    getValues,
    setValue,
    setError,
    clearErrors,
    formState,
  } = useForm<FormValues, ResolverContext>({
    defaultValues: defaultValues(),
    resolver,
    context: { saveFolders, cookies: cookies?.text },
    mode: "onSubmit",
    reValidateMode: "onSubmit",
    shouldFocusError: false,
  });
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [tab, setTab] = useState<AdvancedTab>("subtitles");
  const [submitting, setSubmitting] = useState(false);
  // Set from submit until the request settles, so a second Enter or click
  // that lands before the re-render can't submit twice.
  const busy = useRef(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [shownSignIn, setShownSignIn] = useState(signInRequest);
  const state = watch();
  const errors = fieldMessages(formState.errors);
  const urlField = register("url");

  // Retry asks for the Sign-in tab when it needs cookies this browser lacks.
  if (signInRequest !== shownSignIn) {
    setShownSignIn(signInRequest);
    setAdvancedOpen(true);
    setTab("signin");
  }

  const tabs = visibleTabs(state);
  const shownTab = tabs.includes(tab) ? tab : (tabs[0] ?? "embed");
  const folder = hasSaveFolder(state, saveFolders);

  // The errors render before focus moves, so the field is read with them.
  function showErrors(
    fields: Record<string, string>,
    route: ErrorRoute,
    type: "validate" | "server",
  ) {
    const open = advancedRef.current !== null;
    focusOnOpen.current = route.focus === "advanced" && !open;
    flushSync(() => {
      clearErrors();
      for (const [name, message] of Object.entries(fields)) {
        setError(errorPath(name), { type, message });
      }
      setFormError(route.formError ?? null);
      if (route.tab) {
        setAdvancedOpen(true);
        setTab(route.tab);
      }
    });
    if (route.focus === "url") urlRef.current?.focus();
    if (route.focus === "advanced" && open && advancedRef.current) {
      focusFirstInvalid(advancedRef.current);
    }
  }

  function onAdvancedOpened(e: Event) {
    if (!focusOnOpen.current) return;
    focusOnOpen.current = false;
    e.preventDefault();
    if (advancedRef.current) focusFirstInvalid(advancedRef.current);
  }

  // Radix's popover loops Tab inside itself. Tab past its last control
  // moves to the next control on the page after the popover instead (or
  // wraps to the page's first, when nothing follows), so the popover
  // closes; Shift+Tab from its first control goes back to its button.
  function tabOutOfPopover(e: KeyboardEvent<HTMLDivElement>) {
    if (e.key !== "Tab" || e.altKey || e.ctrlKey || e.metaKey) return;
    const popover = e.currentTarget;
    const stops = tabStops(popover);
    const edge = e.shiftKey ? stops[0] : stops.at(-1);
    if (edge === undefined || document.activeElement !== edge) return;
    e.preventDefault();
    if (e.shiftKey) {
      advancedButton.current?.focus();
      return;
    }
    const page = tabStops(document.body).filter((el) => !popover.contains(el));
    const next = page.find(
      (el) =>
        popover.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_FOLLOWING,
    );
    (next ?? page[0])?.focus();
  }

  function showFailure(err: unknown) {
    const fields = err instanceof ProblemError ? err.fields : {};
    showErrors(
      fields,
      routeErrors(fields, getValues(), errorMessage(err)),
      "server",
    );
  }

  // It shows busy only once the local checks pass, so a refused submit
  // doesn't flash the spinner.
  const submitValid = handleSubmit(
    async (values) => {
      setSubmitting(true);
      try {
        await submit(
          buildRequest(values.url, values, saveFolders, cookies?.text),
        );
        setValue("url", "");
        onQueued?.(urlRef.current);
      } catch (err) {
        showFailure(err);
      } finally {
        setSubmitting(false);
      }
    },
    (invalid) => {
      const fields = fieldMessages(invalid);
      showErrors(fields, routeErrors(fields, getValues()), "validate");
    },
  );

  async function onSubmit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    // The button is aria-disabled, not disabled, so it keeps focus while
    // busy; submits (click or Enter) are ignored here instead.
    if (busy.current) return;
    busy.current = true;
    setFormError(null);
    try {
      await submitValid(e);
    } catch (err) {
      showFailure(err);
    } finally {
      busy.current = false;
    }
  }

  function onCookiesSaved(saved: SavedCookies) {
    setCookies(saved);
    setValue("useCookies", true);
  }

  async function onCookiesRemoved() {
    try {
      await removeCookies();
    } catch {
      // Forget them in this form even if the browser kept them.
    }
    setCookies(undefined);
    setValue("useCookies", false);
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
  const advancedTrigger = (
    <button
      ref={advancedButton}
      type="button"
      className="group flex h-11 items-center gap-1.5 rounded-full px-3 text-muted-foreground transition-colors outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background md:h-9"
    >
      Advanced options
      <ChevronDownIcon
        className="size-4 transition-transform group-data-[state=open]:rotate-180"
        aria-hidden="true"
      />
    </button>
  );
  const advancedOptions = (
    <AdvancedOptions
      control={control}
      state={state}
      tab={shownTab}
      onTabChange={setTab}
      errors={errors}
      cookies={cookies}
      onCookiesSaved={onCookiesSaved}
      onCookiesRemoved={onCookiesRemoved}
    />
  );

  // The form's column is a size container, so the popover can be as wide
  // as the column (100cqw) and never reach under the docked panel.
  return (
    <div className="@container flex flex-col gap-4">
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
              {...urlField}
              ref={(el) => {
                urlField.ref(el);
                urlRef.current = el;
              }}
              id={inputId}
              type="url"
              inputMode="url"
              autoComplete="off"
              placeholder="https://www.youtube.com/watch?v=…"
              onFocus={() => {
                loadSchema().catch(() => {});
              }}
              aria-invalid={urlError ? true : undefined}
              aria-describedby={urlError ? urlErrorId : undefined}
              className="h-full min-w-0 flex-1 bg-transparent text-[15px] text-foreground outline-none placeholder:text-input"
            />
            <Button
              type="submit"
              aria-disabled={submitting ? true : undefined}
              aria-busy={submitting ? true : undefined}
              className="relative h-11 flex-none rounded-full bg-action px-4 text-sm text-action-foreground hover:bg-action/90 aria-busy:hover:bg-action aria-busy:aria-disabled:cursor-progress aria-busy:aria-disabled:opacity-100 md:px-5"
            >
              {/* The label stays (transparent) under the spinner, so the
                  button keeps its width and its name. */}
              <span className={submitting ? "opacity-0" : undefined}>
                Download
              </span>
              {submitting && (
                <LoaderCircleIcon
                  className="absolute size-4 animate-spin motion-reduce:animate-none"
                  aria-hidden="true"
                />
              )}
            </Button>
          </div>
          {urlError && (
            <FieldError id={urlErrorId} className="pl-5">
              {urlError}
            </FieldError>
          )}
        </div>

        <div className="flex flex-col items-center gap-2">
          <div className="flex flex-wrap items-center justify-center gap-2 md:gap-2.5">
            <Controller
              control={control}
              name="audioOnly"
              render={({ field }) => (
                <ToggleGroup
                  type="single"
                  aria-label="Type"
                  value={field.value ? "audio" : "video"}
                  onValueChange={(v) => {
                    if (v) field.onChange(v === "audio");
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
              )}
            />
            <span
              aria-hidden="true"
              className="hidden h-5 w-px bg-divider sm:block"
            />
            {state.audioOnly ? (
              <>
                <Controller
                  control={control}
                  name="audioFormat"
                  render={({ field }) => (
                    <PillSelect
                      label="Format"
                      value={field.value}
                      options={audioFormats}
                      onChange={(v) => field.onChange(v as AudioFormat)}
                    />
                  )}
                />
                <Controller
                  control={control}
                  name="audioQuality"
                  render={({ field }) => (
                    <PillSelect
                      label="Audio quality"
                      value={
                        audioQualityReason || field.value === undefined
                          ? defaultAudioQuality
                          : String(field.value)
                      }
                      options={audioQualities}
                      onChange={(v) =>
                        field.onChange(
                          v === defaultAudioQuality ? undefined : Number(v),
                        )
                      }
                      disabled={audioQualityReason !== undefined}
                      describedBy={audioQualityMessage ? rowHintId : undefined}
                    />
                  )}
                />
              </>
            ) : (
              <>
                <Controller
                  control={control}
                  name="videoQuality"
                  render={({ field }) => (
                    <PillSelect
                      label="Quality"
                      value={field.value}
                      options={videoQualities}
                      onChange={(v) => field.onChange(v as VideoQuality)}
                    />
                  )}
                />
                <Controller
                  control={control}
                  name="videoContainer"
                  render={({ field }) => (
                    <PillSelect
                      label="Format"
                      value={field.value}
                      options={videoContainers}
                      onChange={(v) => field.onChange(v as VideoContainer)}
                    />
                  )}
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
              <Controller
                control={control}
                name="saveToServer"
                render={({ field }) => (
                  <SwitchField
                    label="Save to server"
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    error={errors.saveToServer ? deliveryError : undefined}
                  />
                )}
              />
              <Controller
                control={control}
                name="downloadToBrowser"
                render={({ field }) => (
                  <SwitchField
                    label="Download to browser"
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    error={errors.downloadToBrowser ? deliveryError : undefined}
                  />
                )}
              />
            </div>
          </div>
        )}

        {wide ? (
          <Popover open={advancedOpen} onOpenChange={setAdvancedOpen}>
            <PopoverTrigger asChild>{advancedTrigger}</PopoverTrigger>
            <PopoverContent
              ref={advancedRef}
              portalled={false}
              onOpenAutoFocus={onAdvancedOpened}
              onKeyDown={tabOutOfPopover}
              data-advanced="popover"
              aria-label="Advanced options"
              side="bottom"
              sideOffset={8}
              avoidCollisions={false}
              collisionPadding={16}
              className="max-h-(--radix-popover-content-available-height) w-[min(680px,100cqw)] gap-0 overflow-y-auto overscroll-contain rounded-[20px] border border-divider bg-surface p-0 shadow-[0_16px_48px_rgba(0,0,0,.55)] ring-0"
            >
              {advancedOptions}
            </PopoverContent>
          </Popover>
        ) : (
          <Sheet open={advancedOpen} onOpenChange={setAdvancedOpen}>
            <SheetTrigger asChild>{advancedTrigger}</SheetTrigger>
            <SheetContent
              ref={advancedRef}
              onOpenAutoFocus={onAdvancedOpened}
              side="bottom"
              data-advanced="sheet"
              aria-describedby={undefined}
              className="max-h-[85svh] gap-0 overflow-y-auto overscroll-contain rounded-t-[20px] border-divider bg-surface"
            >
              <SheetHeader className="pr-14 pb-0">
                <SheetTitle>Advanced options</SheetTitle>
              </SheetHeader>
              {advancedOptions}
            </SheetContent>
          </Sheet>
        )}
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
  options: Choice<string>[];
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
