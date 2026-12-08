// Shows the browser's own form validation (required, type="email",
// setCustomValidity …) the application's way: every invalid field is outlined
// in red with a message under it, and focus moves to the first one. It listens
// on the document, so every form gets it without changes, both on submit and
// when code calls form.reportValidity().

type Field = HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement;

const ERROR_ATTR = "data-validation-error";
const MESSAGE_CLASS = "field-validation-error";

type ValidityLike = Pick<ValidityState, "valueMissing" | "typeMismatch" | "customError">;

/** The text shown under an invalid field. */
export function validationMessage(field: { type?: string; validity: ValidityLike; validationMessage: string }, label: string) {
  const name = label.replace(/\*/g, "").replace(/\((required|optional)\)/gi, "").replace(/\s+/g, " ").trim();
  if (field.validity.valueMissing) return name ? `${name} is required.` : "This field is required.";
  if (field.validity.customError) return field.validationMessage;
  if (field.validity.typeMismatch && field.type === "email") return "Enter a valid email address.";
  return field.validationMessage || "Enter a valid value.";
}

const isField = (target: EventTarget | null): target is Field =>
  target instanceof HTMLInputElement || target instanceof HTMLSelectElement || target instanceof HTMLTextAreaElement;

// Radio buttons and checkboxes that share a name are one question.
function group(field: Field): Field[] {
  if (!(field instanceof HTMLInputElement) || (field.type !== "radio" && field.type !== "checkbox") || !field.name) return [field];
  const scope = field.form ?? field.ownerDocument;
  return Array.from(scope.querySelectorAll<HTMLInputElement>(`input[name="${CSS.escape(field.name)}"]`));
}

function labelText(field: Field) {
  const legend = field.closest("fieldset")?.querySelector("legend")?.textContent;
  if (field instanceof HTMLInputElement && (field.type === "radio") && legend) return legend;
  return field.labels?.[0]?.textContent ?? field.getAttribute("aria-label") ?? legend ?? "";
}

// The element the message goes in: Carbon's form item, else the field's parent.
function container(field: Field) {
  if (field instanceof HTMLInputElement && field.type === "radio") return field.closest("fieldset") ?? field.closest(".cds--form-item") ?? field.parentElement;
  return field.closest(".cds--form-item") ?? field.parentElement;
}

function messageID(field: Field) {
  const base = field.id || field.name || "field";
  return `${base}-validation-error`;
}

function addDescribedBy(field: Field, id: string) {
  const ids = (field.getAttribute("aria-describedby") ?? "").split(/\s+/).filter(Boolean);
  if (!ids.includes(id)) field.setAttribute("aria-describedby", [...ids, id].join(" "));
}

function removeDescribedBy(field: Field, id: string) {
  const ids = (field.getAttribute("aria-describedby") ?? "").split(/\s+/).filter((value) => value && value !== id);
  if (ids.length) field.setAttribute("aria-describedby", ids.join(" "));
  else field.removeAttribute("aria-describedby");
}

function showError(field: Field) {
  const fields = group(field);
  const first = fields[0];
  const id = messageID(first);
  const text = validationMessage(field, labelText(field));
  for (const each of fields) {
    each.setAttribute(ERROR_ATTR, text);
    each.setAttribute("aria-invalid", "true");
    addDescribedBy(each, id);
  }
  const box = container(first);
  if (!box) return;
  // Carbon already shows its own message for a field passed invalidText.
  if (box.querySelector(`.cds--form-requirement:not(.${MESSAGE_CLASS})`)) return;
  let message = box.querySelector<HTMLElement>(`:scope > .${MESSAGE_CLASS}`);
  if (!message) {
    message = field.ownerDocument.createElement("div");
    message.className = MESSAGE_CLASS;
    message.id = id;
    box.appendChild(message);
  }
  message.textContent = text;
}

function clearError(field: Field) {
  const fields = group(field);
  const id = messageID(fields[0]);
  for (const each of fields) {
    each.removeAttribute(ERROR_ATTR);
    each.removeAttribute("aria-invalid");
    removeDescribedBy(each, id);
  }
  container(fields[0])?.querySelector(`:scope > .${MESSAGE_CLASS}`)?.remove();
}

/** Starts the feedback for every form in the document; returns a function that stops it. */
export function installFormValidationFeedback(doc: Document = document) {
  let firstInvalid: Field | null = null;

  function onInvalid(event: Event) {
    if (!isField(event.target)) return;
    event.preventDefault(); // replaces the browser's own bubble
    showError(event.target);
    // The browser fires "invalid" for every bad field in one go, in page order.
    if (firstInvalid) return;
    firstInvalid = event.target;
    queueMicrotask(() => {
      const field = firstInvalid;
      firstInvalid = null;
      field?.focus();
      field?.scrollIntoView?.({ block: "center", behavior: "smooth" });
    });
  }

  function onEdit(event: Event) {
    if (!isField(event.target) || !event.target.hasAttribute(ERROR_ATTR)) return;
    if (group(event.target).some((each) => each.validity.valid)) clearError(event.target);
    else showError(event.target);
  }

  function onReset(event: Event) {
    if (!(event.target instanceof HTMLFormElement)) return;
    event.target.querySelectorAll<Field>(`[${ERROR_ATTR}]`).forEach(clearError);
  }

  doc.addEventListener("invalid", onInvalid, true);
  doc.addEventListener("input", onEdit, true);
  doc.addEventListener("change", onEdit, true);
  doc.addEventListener("reset", onReset, true);
  return () => {
    doc.removeEventListener("invalid", onInvalid, true);
    doc.removeEventListener("input", onEdit, true);
    doc.removeEventListener("change", onEdit, true);
    doc.removeEventListener("reset", onReset, true);
  };
}
