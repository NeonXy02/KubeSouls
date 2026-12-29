import type { SkinId } from "./types";

const KEY = "kubesouls.skin";
export const skins: SkinId[] = ["skin-crt", "skin-distroless", "skin-monolith", "skin-friday"];

export function isSkin(id: string): id is SkinId {
  return (skins as string[]).includes(id);
}

export function currentSkin(): string {
  return localStorage.getItem(KEY) ?? "";
}

/** Wears a skin, or none with "". */
export function wearSkin(id: SkinId | ""): void {
  localStorage.setItem(KEY, id);
}

/** Dresses the page, but only with what the player owns. */
export function applySkin(owned: string[]): void {
  const on = currentSkin();
  for (const s of skins) document.documentElement.classList.toggle(s, s === on && owned.includes(s));
}

/** A color of the skin, for what CSS cannot reach. */
export function color(name: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}
