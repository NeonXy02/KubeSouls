const KEY = "kubesouls.calm";
const system = matchMedia("(prefers-reduced-motion: reduce)");

/** True when animations are off, by choice or by the setting of the system. */
export function isCalm(): boolean {
  const saved = localStorage.getItem(KEY);
  return saved === null ? system.matches : saved === "1";
}

export function toggleCalm(): void {
  localStorage.setItem(KEY, isCalm() ? "0" : "1");
}
