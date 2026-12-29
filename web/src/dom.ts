type Child = Node | string | false | null | undefined;

/** Creates an element. Text is always set as text, never parsed as HTML. */
export function h<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  props: Record<string, string | boolean | EventListener> = {},
  ...children: Child[]
): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  for (const [name, value] of Object.entries(props)) {
    if (typeof value === "function") el.addEventListener(name, value);
    else if (value === true) el.setAttribute(name, "");
    else if (value !== false) el.setAttribute(name, value);
  }
  for (const c of children) if (c) el.append(c);
  return el;
}

/** Turns `code` between backticks into code elements. */
export function rich(text: string): HTMLSpanElement {
  const parts = text.split("`").map((s, i) => (i % 2 ? h("code", {}, s) : s));
  return h("span", {}, ...parts);
}

const drawn = new WeakMap<Element, string>();

/**
 * Redraws a region only when its data changed, and keeps the keyboard focus
 * on the control with the same data-focus name.
 */
export function region(el: HTMLElement, data: unknown, draw: () => Child[]): void {
  const key = JSON.stringify(data);
  if (drawn.get(el) === key) return;
  drawn.set(el, key);
  const active = document.activeElement;
  const name = active && el.contains(active) ? active.getAttribute("data-focus") : null;
  el.replaceChildren(...draw().filter((c): c is Node | string => Boolean(c)));
  if (name) el.querySelector<HTMLElement>(`[data-focus="${CSS.escape(name)}"]`)?.focus();
}
