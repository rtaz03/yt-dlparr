// zod would use new Function and eval here; innerHTML is mentioned only in this comment.
/* document.write in a block comment */
export const url = "https://example.com/evaluate";
export function evaluate(el: HTMLElement) {
  return el.textContent;
}
