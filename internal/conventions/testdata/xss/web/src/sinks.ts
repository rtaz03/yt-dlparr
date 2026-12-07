export function sinks(el: HTMLElement, text: string) {
  el.innerHTML = text;
  el.outerHTML = text;
  el.insertAdjacentHTML("beforeend", text);
  document.write(text);
  document.writeln(text);
  const f = new Function("return 1");
  eval(text);
  window.eval(text);
  return f;
}
