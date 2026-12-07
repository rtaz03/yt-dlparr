export function Frame({ html }: { html: string }) {
  return (
    <>
      <div dangerouslySetInnerHTML={{ __html: html }} />
      <iframe title="x" srcDoc={html} />
    </>
  );
}
