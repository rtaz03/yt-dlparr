import { cn } from "cn";
import { InfoIcon } from "lucide-react";
import { useId, useRef, useState } from "react";
import { Switch } from "@/components/ui/switch";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";

// Building blocks shared by the form and the Advanced options: the pill
// styles from the mockup, an info tooltip that explains a control in plain
// words, and a switch row whose whole label toggles it and which explains
// itself when disabled or invalid.

/** A pill: 44 px tall on touch layouts, 36 px from md up. */
export const pill =
  "h-11 rounded-full border px-4 text-sm transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background md:h-9";

/** An unselected pill or chip; selected ones take the light primary fill. */
export const pillOff =
  "border-input bg-transparent text-soft-foreground hover:bg-muted hover:text-foreground";

export const pillOn =
  "data-[state=on]:border-primary data-[state=on]:bg-primary data-[state=on]:text-primary-foreground";

export const selectPill =
  "h-11! rounded-full! border-input bg-surface! px-3 text-foreground md:h-9!";

export type InfoTipProps = {
  /** The control's label: the button reads "About <label>". */
  label: string;
  text: string;
};

/**
 * An info button whose tooltip opens on hover, focus and tap, and closes on
 * a second tap. Radix closes a tooltip on pointer down, so a click opens it
 * again, except after a touch that found it open.
 */
export function InfoTip({ label, text }: InfoTipProps) {
  const [open, setOpen] = useState(false);
  const tappedOpen = useRef(false);
  return (
    <Tooltip open={open} onOpenChange={setOpen}>
      <TooltipTrigger asChild>
        <button
          type="button"
          aria-label={`About ${label}`}
          onPointerDown={(e) => {
            tappedOpen.current = e.pointerType !== "mouse" && open;
          }}
          onClick={(e) => {
            e.preventDefault();
            setOpen(!tappedOpen.current);
            tappedOpen.current = false;
          }}
          className="-my-2.5 inline-flex size-11 flex-none items-center justify-center rounded-full text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background md:my-0 md:size-6"
        >
          <InfoIcon className="size-4" aria-hidden="true" />
        </button>
      </TooltipTrigger>
      <TooltipContent className="max-w-64 text-xs leading-snug">
        {text}
      </TooltipContent>
    </Tooltip>
  );
}

export type SwitchFieldProps = {
  label: string;
  /** A plain-words explanation, in an info tooltip and the description. */
  info?: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  /** Disables the switch (shown off) and says why. */
  disabledReason?: string;
  error?: string;
  className?: string;
};

export function SwitchField({
  label,
  info,
  checked,
  onCheckedChange,
  disabledReason,
  error,
  className,
}: SwitchFieldProps) {
  const id = useId();
  const descId = useId();
  const infoId = useId();
  const disabled = disabledReason !== undefined;
  const description = error ?? disabledReason;
  const describedBy = [description && descId, info && infoId]
    .filter(Boolean)
    .join(" ");
  return (
    <div className={cn("flex flex-col gap-1", className)}>
      <div className="flex min-h-6 flex-wrap items-center gap-x-2.5 gap-y-1">
        <Switch
          id={id}
          checked={!disabled && checked}
          onCheckedChange={onCheckedChange}
          disabled={disabled}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy || undefined}
        />
        <label
          htmlFor={id}
          className={cn(
            "cursor-pointer text-soft-foreground",
            disabled && "cursor-not-allowed text-muted-foreground",
          )}
        >
          {label}
        </label>
        {info && (
          <>
            <InfoTip label={label} text={info} />
            <span id={infoId} hidden>
              {info}
            </span>
          </>
        )}
      </div>
      {description && (
        <p
          id={descId}
          className={cn(
            // Lines up with the label: the switch's width plus the gap.
            "pl-[42px] text-xs",
            error ? "text-destructive" : "text-muted-foreground",
          )}
        >
          {description}
        </p>
      )}
    </div>
  );
}

export function FieldError({
  id,
  className,
  children,
}: {
  id: string;
  /** An inset, so the error lines up with its field's label. */
  className?: string;
  children: string;
}) {
  return (
    <p id={id} className={cn("text-sm text-destructive", className)}>
      {children}
    </p>
  );
}
