import { useId, useState } from "react";
import { type Control, Controller } from "react-hook-form";
import type {
  SponsorblockCategory,
  SponsorblockMode,
} from "@/api/gen/api.schemas.ts";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Toggle } from "@/components/ui/toggle";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import type { SavedCookies } from "@/lib/cookies.ts";
import type { FormValues } from "@/lib/form-errors.ts";
import { audioFormats, labelOf, videoContainers } from "@/lib/option-labels.ts";
import {
  type AdvancedTab,
  type FormState,
  tabNotes,
  thumbnailSupported,
  visibleTabs,
} from "@/lib/options.ts";
import { CookiesDialog } from "./cookies-dialog.tsx";
import { pill, pillOff, pillOn, SwitchField } from "./fields.tsx";

// The Advanced options panel (design brief: Advanced options): Subtitles
// (video only), Embed, SponsorBlock and Sign-in, one tab at a time, each
// noting when its settings aren't the defaults.

const tabLabels: Record<AdvancedTab, string> = {
  subtitles: "Subtitles",
  embed: "Embed",
  sponsorblock: "SponsorBlock",
  signin: "Sign-in",
};

const modes: { value: SponsorblockMode; label: string; help: string }[] = [
  { value: "off", label: "Off", help: "Off: the video is downloaded as is." },
  {
    value: "cut",
    label: "Cut out",
    help: "Cut out: the chosen segments are removed from the file. YouTube only, crowd-sourced.",
  },
  {
    value: "mark",
    label: "Mark as chapters",
    help: "Mark as chapters: nothing is removed; the segments become chapters you can skip. YouTube only, crowd-sourced.",
  },
];

const categories: {
  value: SponsorblockCategory;
  label: string;
  tip: string;
}[] = [
  {
    value: "sponsor",
    label: "Sponsor",
    tip: "Paid promotions and ad reads, such as “this video is brought to you by…”.",
  },
  {
    value: "selfpromo",
    label: "Self-promo",
    tip: "The creator plugging their own merch, Patreon, courses or other channels.",
  },
  {
    value: "intro",
    label: "Intro",
    tip: "Intro animations or opening bumpers with no real content.",
  },
  {
    value: "outro",
    label: "Outro",
    tip: "End cards, credits and closing bumpers.",
  },
  {
    value: "interaction",
    label: "Interaction",
    tip: "Reminders to like, subscribe, comment or follow.",
  },
  {
    value: "preview",
    label: "Preview",
    tip: "Recaps of earlier episodes, or previews of what comes later.",
  },
  {
    value: "filler",
    label: "Filler",
    tip: "Tangents and jokes the main content doesn't need.",
  },
  {
    value: "music_offtopic",
    label: "Non-music",
    tip: "Parts of a music video that aren't the music.",
  },
  {
    value: "hook",
    label: "Hook",
    tip: "Teasers and greetings at the start that hold off the content.",
  },
];

export type AdvancedOptionsProps = {
  control: Control<FormValues>;
  /** The form's current values, for the notes and the disabled controls. */
  state: FormState;
  tab: AdvancedTab;
  onTabChange: (tab: AdvancedTab) => void;
  errors: Record<string, string>;
  /** Undefined when this browser has no saved cookies. */
  cookies: SavedCookies | undefined;
  /** Also turns Use cookies on. */
  onCookiesSaved: (saved: SavedCookies) => void;
  /** Also turns Use cookies off. */
  onCookiesRemoved: () => void;
};

export function AdvancedOptions(props: AdvancedOptionsProps) {
  const { state, tab, onTabChange } = props;
  const notes = tabNotes(state);
  const tabs = visibleTabs(state);
  return (
    <Tabs
      value={tab}
      onValueChange={(v) => onTabChange(v as AdvancedTab)}
      className="gap-0"
    >
      <TabsList
        variant="line"
        aria-label="Advanced options"
        className="h-auto! w-full justify-start gap-0.5 overflow-x-auto overflow-y-hidden rounded-none border-b border-divider px-2 pt-2 pb-0 sm:gap-1 sm:px-3"
      >
        {tabs.map((t) => (
          <TabsTrigger
            key={t}
            value={t}
            className="h-11! flex-none px-2.5 text-sm font-normal after:bottom-[-1px]! data-active:text-foreground sm:px-3"
          >
            {tabLabels[t]}
            {notes[t] && (
              <span className="rounded-full border border-input px-1.5 text-[11px] text-soft-foreground">
                {notes[t]}
              </span>
            )}
          </TabsTrigger>
        ))}
      </TabsList>
      <div className="min-h-38 px-5 pt-5 pb-6 md:px-6">
        <TabsContent value="subtitles" className="flex flex-col gap-3">
          <SubtitlesTab {...props} />
        </TabsContent>
        <TabsContent value="embed" className="flex flex-col gap-3">
          <EmbedTab {...props} />
        </TabsContent>
        <TabsContent value="sponsorblock" className="flex flex-col gap-3">
          <SponsorBlockTab {...props} />
        </TabsContent>
        <TabsContent value="signin" className="flex flex-col gap-3">
          <SignInTab {...props} />
        </TabsContent>
      </div>
    </Tabs>
  );
}

function SubtitlesTab({ control, errors }: AdvancedOptionsProps) {
  const langsId = useId();
  const hintId = useId();
  const errorId = useId();
  const error = errors.subtitleLangs;
  return (
    <>
      <Controller
        control={control}
        name="subtitles"
        render={({ field }) => (
          <SwitchField
            label="Embed subtitles in the video"
            info="Downloads the video's subtitles and writes them into the video, so players can turn them on."
            checked={field.value}
            onCheckedChange={field.onChange}
            error={errors.subtitles}
          />
        )}
      />
      <div className="flex max-w-72 flex-col gap-1">
        <label htmlFor={langsId} className="text-soft-foreground">
          Languages
        </label>
        <Controller
          control={control}
          name="subtitleLangs"
          render={({ field }) => (
            <Input
              {...field}
              id={langsId}
              autoComplete="off"
              spellCheck={false}
              aria-invalid={error ? true : undefined}
              aria-describedby={error ? `${errorId} ${hintId}` : hintId}
              className="h-11 rounded-[10px] px-3 font-mono text-sm md:h-9 md:text-sm"
            />
          )}
        />
        {error && (
          <p id={errorId} className="text-sm text-destructive">
            {error}
          </p>
        )}
        <span id={hintId} className="text-xs text-muted-foreground">
          Comma-separated codes such as en,fr, or all.
        </span>
      </div>
    </>
  );
}

function EmbedTab({ control, state, errors }: AdvancedOptionsProps) {
  const format = state.audioOnly
    ? labelOf(audioFormats, state.audioFormat)
    : labelOf(videoContainers, state.videoContainer);
  return (
    <>
      <span className="text-xs text-muted-foreground">
        Written into the file so media players show them.
      </span>
      <Controller
        control={control}
        name="embedThumbnail"
        render={({ field }) => (
          <SwitchField
            label="Thumbnail"
            info="Adds the video's thumbnail to the file as cover art."
            checked={field.value}
            onCheckedChange={field.onChange}
            disabledReason={
              thumbnailSupported(state)
                ? undefined
                : `${format} files can't hold a thumbnail.`
            }
            error={errors.embedThumbnail}
          />
        )}
      />
      <Controller
        control={control}
        name="embedMetadata"
        render={({ field }) => (
          <SwitchField
            label="Metadata"
            info="Writes the title, uploader, date and description into the file's tags."
            checked={field.value}
            onCheckedChange={field.onChange}
            error={errors.embedMetadata}
          />
        )}
      />
      <Controller
        control={control}
        name="embedChapters"
        render={({ field }) => (
          <SwitchField
            label="Chapters"
            info="Adds the video's chapter markers to the file, so players can jump between sections."
            checked={field.value}
            onCheckedChange={field.onChange}
            error={errors.embedChapters}
          />
        )}
      />
    </>
  );
}

function toggled(
  chosen: SponsorblockCategory[],
  c: SponsorblockCategory,
  on: boolean,
): SponsorblockCategory[] {
  return on ? [...chosen, c] : chosen.filter((x) => x !== c);
}

function SponsorBlockTab({ control, state, errors }: AdvancedOptionsProps) {
  const errorId = useId();
  const mode = modes.find((m) => m.value === state.sponsorblockMode);
  const error = errors.sponsorblockCategories ?? errors.sponsorblockMode;
  return (
    <>
      <Controller
        control={control}
        name="sponsorblockMode"
        render={({ field }) => (
          <ToggleGroup
            type="single"
            aria-label="SponsorBlock"
            value={field.value}
            onValueChange={(v) => {
              if (v) field.onChange(v as SponsorblockMode);
            }}
            spacing={1.5}
            className="flex-wrap"
          >
            {modes.map((m) => (
              <ToggleGroupItem
                key={m.value}
                value={m.value}
                className={`${pill} ${pillOff} ${pillOn} px-3.5 font-normal`}
              >
                {m.label}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
        )}
      />
      <span className="text-xs text-muted-foreground">{mode?.help}</span>
      {state.sponsorblockMode !== "off" && (
        <Controller
          control={control}
          name="sponsorblockCategories"
          render={({ field }) => (
            <fieldset
              aria-label="Segments"
              aria-describedby={error ? errorId : undefined}
              aria-invalid={error ? true : undefined}
              className="flex flex-wrap gap-1.5 pt-1"
            >
              {categories.map((c) => (
                <Tooltip key={c.value}>
                  <TooltipTrigger asChild>
                    <Toggle
                      pressed={field.value.includes(c.value)}
                      onPressedChange={(on) =>
                        field.onChange(toggled(field.value, c.value, on))
                      }
                      className={`${pill} ${pillOff} ${pillOn} aria-pressed:border-primary px-3.5 font-normal md:h-8`}
                    >
                      {c.label}
                    </Toggle>
                  </TooltipTrigger>
                  <TooltipContent className="max-w-60 text-xs leading-snug">
                    {c.tip}
                  </TooltipContent>
                </Tooltip>
              ))}
            </fieldset>
          )}
        />
      )}
      {error && (
        <p id={errorId} className="text-sm text-destructive">
          {error}
        </p>
      )}
    </>
  );
}

function summaryLine(c: SavedCookies): string {
  const noun = c.entryCount === 1 ? "cookie" : "cookies";
  const shown = c.domains.slice(0, 3).join(", ");
  const more = c.domains.length - 3;
  const domains = more > 0 ? `${shown} and ${more} more` : shown;
  return `${c.entryCount} ${noun} for ${domains}.`;
}

function SignInTab({
  control,
  errors,
  cookies,
  onCookiesSaved,
  onCookiesRemoved,
}: AdvancedOptionsProps) {
  const [dialogOpen, setDialogOpen] = useState(false);
  const errorId = useId();
  const cookiesError = errors.cookies;
  const savedAt = cookies ? new Date(cookies.savedAt) : undefined;
  const describedBy = cookiesError ? errorId : undefined;
  return (
    <>
      <Controller
        control={control}
        name="useCookies"
        render={({ field }) => (
          <SwitchField
            label="Use cookies"
            info="Sends your saved cookies with this download, so the site sees you as signed in."
            checked={field.value}
            onCheckedChange={field.onChange}
            disabledReason={cookies ? undefined : "Load a cookies.txt first."}
            error={errors.useCookies}
          />
        )}
      />
      <span className="text-xs text-muted-foreground">
        For age-restricted, members-only or Premium videos. Cookies stay in this
        browser and are sent only with jobs that use them.
      </span>
      {cookies && savedAt ? (
        <div className="flex flex-col gap-3 rounded-xl border border-divider bg-background px-4 py-3 sm:flex-row sm:items-center">
          <p className="min-w-0 flex-1 text-soft-foreground">
            {summaryLine(cookies)} Saved{" "}
            <time dateTime={cookies.savedAt}>
              {savedAt.toLocaleDateString(undefined, { dateStyle: "medium" })}
            </time>
            .
          </p>
          <div className="flex gap-2">
            <Button
              type="button"
              variant="outline"
              className="h-11 rounded-full px-4 md:h-8"
              aria-describedby={describedBy}
              data-invalid={cookiesError ? "" : undefined}
              onClick={() => setDialogOpen(true)}
            >
              Replace
            </Button>
            <Button
              type="button"
              variant="outline"
              className="h-11 rounded-full px-4 md:h-8"
              onClick={onCookiesRemoved}
            >
              Remove
            </Button>
          </div>
        </div>
      ) : (
        <Button
          type="button"
          variant="outline"
          className="h-11 self-start rounded-full px-4 md:h-9"
          aria-describedby={describedBy}
          data-invalid={cookiesError ? "" : undefined}
          onClick={() => setDialogOpen(true)}
        >
          Load cookies.txt
        </Button>
      )}
      {cookiesError && (
        <p id={errorId} className="text-sm text-destructive">
          {cookiesError}
        </p>
      )}
      <span className="text-xs text-muted-foreground">
        With YouTube Premium cookies, choose MKV for the highest-bitrate
        streams.
      </span>
      <CookiesDialog
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        onSaved={onCookiesSaved}
      />
    </>
  );
}
