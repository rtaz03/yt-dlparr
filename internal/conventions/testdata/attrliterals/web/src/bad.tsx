export function Bad({ name }: { name: string }) {
  return (
    <div>
      <button type="button" aria-label="Close panel" />
      <img alt={"A cat"} src="/cat.png" />
      <input placeholder={`Type here`} />
      <span title='Single quoted' />
      <a href="/" aria-label={`${name} link`} />
      <div role="progressbar" aria-valuetext="Half done" />
    </div>
  );
}

export function notify(name: string, onClick: () => void) {
  toast("Saved the file.");
  toast.error(`Couldn't save ${name}.`);
  toast(name, { action: { label: "Undo", onClick } });
}
