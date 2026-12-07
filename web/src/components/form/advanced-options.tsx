import { msg, plural } from "@lingui/core/macro";
import { useLingui } from "@lingui/react/macro";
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
import { i18n } from "@/i18n/i18n.ts";
import { withValue } from "@/i18n/with-value.tsx";
import type { SavedCookies } from "@/lib/cookies.ts";
import type { FormValues } from "@/lib/form-errors.ts";
import { audioFormats, labelOf, videoContainers } from "@/lib/option-labels.ts";
import {
  type AdvancedTab,
  type FormState,
  type TabNote,
  tabNotes,
  thumbnailSupported,
  visibleTabs,
} from "@/lib/options.ts";
import { CookiesDialog } from "./cookies-dialog.tsx";
import { pill, pillOff, pillOn, SwitchField } from "./fields.tsx";

const sponsorBlock = "SponsorBlock";

function tabLabel(tab: AdvancedTab): string {
  switch (tab) {
    case "subtitles":
      return i18n._(msg`Subtitles`);
    case "embed":
      return i18n._(msg`Embed`);
    case "sponsorblock":
      return sponsorBlock;
    case "signin":
      return i18n._(msg`Sign-in`);
  }
}

function tabNote(note: TabNote): string {
  switch (note) {
    case "on":
      return i18n._(msg`On`);
    case "changed":
      return i18n._(msg`Changed`);
    case "cut":
      return i18n._(msg`Cut`);
    case "mark":
      return i18n._(msg`Mark`);
  }
}

type Mode = {
  value: SponsorblockMode;
  label: () => string;
  help: () => string;
};

const modes: Mode[] = [
  {
    value: "off",
    label: () => i18n._(msg`Off`),
    help: () => i18n._(msg`Off: the video is downloaded as is.`),
  },
  {
    value: "cut",
    label: () => i18n._(msg`Cut out`),
    help: () =>
      i18n._(
        msg`Removes the chosen segments. YouTube only, crowd-sourced. The video ID is sent to the SponsorBlock API.`,
      ),
  },
  {
    value: "mark",
    label: () => i18n._(msg`Mark as chapters`),
    help: () =>
      i18n._(
        msg`Turns the chosen segments into chapters you can skip. YouTube only, crowd-sourced. The video ID is sent to the SponsorBlock API.`,
      ),
  },
];

type Category = {
  value: SponsorblockCategory;
  label: () => string;
  tip: () => string;
};

const categories: Category[] = [
  {
    value: "sponsor",
    label: () => i18n._(msg`Sponsor`),
    tip: () =>
      i18n._(
        msg`Paid promotions and ad reads, such as “this video is brought to you by…”.`,
      ),
  },
  {
    value: "selfpromo",
    label: () => i18n._(msg`Self-promo`),
    tip: () =>
      i18n._(
        msg`The creator plugging their own merch, Patreon, courses or other channels.`,
      ),
  },
  {
    value: "intro",
    label: () => i18n._(msg`Intro`),
    tip: () =>
      i18n._(msg`Intro animations or opening bumpers with no real content.`),
  },
  {
    value: "outro",
    label: () => i18n._(msg`Outro`),
    tip: () => i18n._(msg`End cards, credits and closing bumpers.`),
  },
  {
    value: "interaction",
    label: () => i18n._(msg`Interaction`),
    tip: () => i18n._(msg`Reminders to like, subscribe, comment or follow.`),
  },
  {
    value: "preview",
    label: () => i18n._(msg`Preview`),
    tip: () =>
      i18n._(msg`Recaps of earlier episodes, or previews of what comes later.`),
  },
  {
    value: "filler",
    label: () => i18n._(msg`Filler`),
    tip: () => i18n._(msg`Tangents and jokes the main content doesn't need.`),
  },
  {
    value: "music_offtopic",
    label: () => i18n._(msg`Non-music`),
    tip: () => i18n._(msg`Parts of a music video that aren't the music.`),
  },
  {
    value: "hook",
    label: () => i18n._(msg`Hook`),
    tip: () =>
      i18n._(
        msg`Teasers and greetings at the start that hold off the content.`,
      ),
  },
];

export type AdvancedOptionsProps = {
  control: Control<FormValues>;
  state: FormState;
  tab: AdvancedTab;
  onTabChange: (tab: AdvancedTab) => void;
  errors: Record<string, string>;
  cookies: SavedCookies | undefined;
  onCookiesSaved: (saved: SavedCookies) => void;
  onCookiesRemoved: () => void;
};

export function AdvancedOptions(props: AdvancedOptionsProps) {
  const { t } = useLingui();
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
        aria-label={t`Advanced options`}
        className="h-auto! w-full justify-start gap-0.5 overflow-x-auto overflow-y-hidden rounded-none border-b border-divider px-2 pt-2 pb-0 sm:gap-1 sm:px-3"
      >
        {tabs.map((id) => (
          <TabsTrigger
            key={id}
            value={id}
            className="h-11! flex-none px-2.5 text-sm font-normal after:bottom-[-1px]! data-active:text-foreground sm:px-3"
          >
            {tabLabel(id)}
            {notes[id] && (
              <span className="rounded-full border border-input px-1.5 text-[11px] text-soft-foreground">
                {tabNote(notes[id])}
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
  const { t } = useLingui();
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
            label={t`Embed subtitles in the video`}
            info={t`Downloads the video's subtitles and writes them into the video, so players can turn them on.`}
            checked={field.value}
            onCheckedChange={field.onChange}
            error={errors.subtitles}
          />
        )}
      />
      <div className="flex max-w-72 flex-col gap-1">
        <label htmlFor={langsId} className="text-soft-foreground">
          {t`Languages`}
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
              dir="ltr"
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
          {t`Comma-separated codes such as en,fr, or all.`}
        </span>
      </div>
    </>
  );
}

function EmbedTab({ control, state, errors }: AdvancedOptionsProps) {
  const { t } = useLingui();
  const format = state.audioOnly
    ? labelOf(audioFormats, state.audioFormat)
    : labelOf(videoContainers, state.videoContainer);
  return (
    <>
      <span className="text-xs text-muted-foreground">
        {t`Written into the file so media players show them.`}
      </span>
      <Controller
        control={control}
        name="embedThumbnail"
        render={({ field }) => (
          <SwitchField
            label={t`Thumbnail`}
            info={t`Adds the video's thumbnail to the file as cover art.`}
            checked={field.value}
            onCheckedChange={field.onChange}
            disabledReason={
              thumbnailSupported(state)
                ? undefined
                : t`${format} files can't hold a thumbnail.`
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
            label={t`Metadata`}
            info={t`Writes the title, uploader, date and description into the file's tags.`}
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
            label={t`Chapters`}
            info={t`Adds the video's chapter markers to the file, so players can jump between sections.`}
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
  const { t } = useLingui();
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
            aria-label={sponsorBlock}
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
                {m.label()}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
        )}
      />
      <span className="text-xs text-muted-foreground">{mode?.help()}</span>
      {state.sponsorblockMode !== "off" && (
        <Controller
          control={control}
          name="sponsorblockCategories"
          render={({ field }) => (
            <fieldset
              aria-label={t`Segments`}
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
                      {c.label()}
                    </Toggle>
                  </TooltipTrigger>
                  <TooltipContent className="max-w-60 text-xs leading-snug">
                    {c.tip()}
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
  const more = c.domains.length - 3;
  const shown = c.domains.slice(0, 3);
  if (more > 0) shown.push(i18n._(msg`${more} more`));
  const domains = new Intl.ListFormat(i18n.locale, {
    type: "conjunction",
  }).format(shown);
  return i18n._(
    msg`${plural(c.entryCount, { one: `# cookie for ${domains}.`, other: `# cookies for ${domains}.` })}`,
  );
}

function SignInTab({
  control,
  errors,
  cookies,
  onCookiesSaved,
  onCookiesRemoved,
}: AdvancedOptionsProps) {
  const { t, i18n: active } = useLingui();
  const [dialogOpen, setDialogOpen] = useState(false);
  const errorId = useId();
  const cookiesError = errors.cookies;
  const savedAt = cookies
    ? active.date(cookies.savedAt, { dateStyle: "medium" })
    : undefined;
  const describedBy = cookiesError ? errorId : undefined;
  return (
    <>
      <Controller
        control={control}
        name="useCookies"
        render={({ field }) => (
          <SwitchField
            label={t`Use cookies`}
            info={t`Sends your saved cookies with this download, so the site sees you as signed in.`}
            checked={field.value}
            onCheckedChange={field.onChange}
            disabledReason={cookies ? undefined : t`Load a cookies.txt first.`}
            error={errors.useCookies}
          />
        )}
      />
      <span className="text-xs text-muted-foreground">
        {t`For age-restricted, members-only or Premium videos. Cookies stay in this browser and are sent only with jobs that use them.`}
      </span>
      {cookies && savedAt ? (
        <div className="flex flex-col gap-3 rounded-xl border border-divider bg-background px-4 py-3 sm:flex-row sm:items-center">
          <p className="min-w-0 flex-1 text-soft-foreground">
            {`${summaryLine(cookies)} `}
            {withValue(t`Saved ${savedAt}.`, savedAt, (date) => (
              <time dateTime={cookies.savedAt}>{date}</time>
            ))}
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
              {t`Replace`}
            </Button>
            <Button
              type="button"
              variant="outline"
              className="h-11 rounded-full px-4 md:h-8"
              onClick={onCookiesRemoved}
            >
              {t`Remove`}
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
          {t`Load cookies.txt`}
        </Button>
      )}
      {cookiesError && (
        <p id={errorId} className="text-sm text-destructive">
          {cookiesError}
        </p>
      )}
      <span className="text-xs text-muted-foreground">
        {t`With YouTube Premium cookies, choose MKV for the highest-bitrate streams.`}
      </span>
      <CookiesDialog
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        onSaved={onCookiesSaved}
      />
    </>
  );
}
