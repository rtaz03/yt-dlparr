export function Fine({ name, title }: { name: string; title: string }) {
  const { t } = useLingui();
  return (
    <div className="flex" data-side="left">
      <button type="button" aria-label={t`Close panel`} title={title} />
      <img alt="" src="/cat.png" />
      <input placeholder="https://example.com/watch?v=…" />
      <a href="/" aria-label={`${name} · ${title}`} />
      <SheetTitle>{name}</SheetTitle>
    </div>
  );
}

export function notify(name: string, onClick: () => void) {
  toast(i18n._(msg`Saved ${name}.`));
  toast(name, { action: { label: i18n._(msg`Undo`), onClick } });
}
