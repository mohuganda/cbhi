// Opens the calendar when a date field is clicked anywhere, not only on its
// calendar icon. Listens on the document, so every date field gets it.

const pickerTypes = new Set(["date", "datetime-local", "month", "week", "time"]);

/** True for an input whose picker a click should open. */
export function opensPickerOnClick(input: Pick<HTMLInputElement, "type" | "disabled" | "readOnly">) {
  return pickerTypes.has(input.type) && !input.disabled && !input.readOnly;
}

/** Starts the behaviour for the whole document; returns a function that stops it. */
export function installDatePickerOnClick(doc: Document = document) {
  function onClick(event: MouseEvent) {
    const input = event.target;
    if (!(input instanceof HTMLInputElement) || !opensPickerOnClick(input) || typeof input.showPicker !== "function") return;
    try {
      input.showPicker();
    } catch {
      // Already open, or the browser refused (e.g. inside a cross-origin frame): the icon still works.
    }
  }
  doc.addEventListener("click", onClick, true);
  return () => doc.removeEventListener("click", onClick, true);
}
