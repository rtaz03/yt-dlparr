import { cn } from "cn";
import { type ReactNode, useId } from "react";
import { Switch } from "@/components/ui/switch";

// Building blocks shared by the form and the Advanced options: the pill
// styles from the mockup, the yt-dlp flag hint, and a switch row whose whole
// label toggles it and which explains itself when disabled or invalid.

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

/** The yt-dlp flag behind a control, as a small hint. */
export function FlagHint({ children }: { children: ReactNode }) {
  return (
    <code className="font-mono text-xs text-muted-foreground">{children}</code>
  );
}

export type SwitchFieldProps = {
  label: string;
  flag?: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  /** Disables the switch (shown off) and says why. */
  disabledReason?: string;
  error?: string;
  className?: string;
};

export function SwitchField({
  label,
  flag,
  checked,
  onCheckedChange,
  disabledReason,
  error,
  className,
}: SwitchFieldProps) {
  const id = useId();
  const descId = useId();
  const disabled = disabledReason !== undefined;
  const description = error ?? disabledReason;
  return (
    <div className={cn("flex flex-col gap-1", className)}>
      <div className="flex min-h-6 flex-wrap items-center gap-x-2.5 gap-y-1">
        <Switch
          id={id}
          checked={!disabled && checked}
          onCheckedChange={onCheckedChange}
          disabled={disabled}
          aria-invalid={error ? true : undefined}
          aria-describedby={description ? descId : undefined}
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
        {flag && <FlagHint>{flag}</FlagHint>}
      </div>
      {description && (
        <p
          id={descId}
          className={cn(
            "text-xs",
            error ? "text-destructive" : "text-muted-foreground",
          )}
        >
          {description}
        </p>
      )}
    </div>
  );
}

export function FieldError({ id, children }: { id: string; children: string }) {
  return (
    <p id={id} className="text-sm text-destructive">
      {children}
    </p>
  );
}
