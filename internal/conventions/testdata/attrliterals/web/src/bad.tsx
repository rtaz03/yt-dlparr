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

export function Hard({ open, name }: { open: boolean; name: string }) {
  return (
    <div>
      <button
        type="button"
        aria-label=
          "Split across lines"
      />
      <button
        type="button"
        title={
          `Template on its own line`
        }
      />
      <button aria-label="Wraps
        inside the value" />
      <button aria-label={open ? "Hide it" : "Show it"} />
      <button title={name && "Named only"} />
      <button title={name ?? "Fallback"} />
    </div>
  );
}

export const items = [
  { title: "Object title", value: 1 },
  { description: `Object description`, value: 2 },
];
