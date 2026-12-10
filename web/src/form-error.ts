/**
 * Shows an error under the form that was submitted and moves focus to it, so
 * the message is read out and in view even when the form sits low on a phone.
 * An empty text removes it.
 */
export function formError(form: HTMLFormElement, text: string) {
  let note = form.querySelector<HTMLParagraphElement>(":scope > .form-error");
  if (!text) {
    note?.remove();
    return;
  }
  if (!note) {
    note = document.createElement("p");
    note.className = "form-error";
    note.setAttribute("role", "alert");
    note.tabIndex = -1;
    form.append(note);
  }
  note.textContent = text;
  note.focus({ preventScroll: true });
  note.scrollIntoView({ block: "nearest", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
}
