import sheetURL from "./assets/collectibles.png";
import { h } from "./dom";
import type { CollectibleId } from "./types";

/** The tiles of collectibles.png, in the order of hack/collectibles.py. */
const tiles: CollectibleId[] = [
  "floppy", "mug", "cable", "sticky", "pizza", "tab", "plant", "usb",
  "badge", "alarm", "runbook", "compass", "crystal", "lava-lamp", "server", "gold-nine",
  "bonfire", "sword", "gold-yaml", "pager", "hero-hoodie", "hero-hiviz", "hero-santa", "hero-wizard",
  "hero-ninja", "hero-astronaut", "hero-viking", "hero-robot", "hero-knight", "pet-bat-blue", "pet-slime", "pet-ghost",
  "pet-duck", "pet-crab", "pet-cloud", "pet-bee", "pet-mimic", "pet-dragon",
];
const COLUMNS = 8;
const SIZE = 64;

export const frame = (id: CollectibleId): number => tiles.indexOf(id);

/** A collectible, four times its size. The text next to it says what it is. */
export function sprite(id: CollectibleId, found = true): HTMLElement {
  const n = frame(id);
  const el = h("span", { class: found ? "sprite" : "sprite missing", "aria-hidden": "true" });
  el.style.backgroundImage = `url("${sheetURL}")`;
  el.style.backgroundPosition = `${-(n % COLUMNS) * SIZE}px ${-Math.floor(n / COLUMNS) * SIZE}px`;
  return el;
}

export type Slot = "hero" | "pet";
const key = (slot: Slot): string => `kubesouls.${slot}`;

/** What the hero or the companion wears, or "" for the original look. */
export function worn(slot: Slot, collection: Record<string, number>): CollectibleId | "" {
  const id = localStorage.getItem(key(slot)) ?? "";
  return collection[id] && id.startsWith(`${slot}-`) && (tiles as string[]).includes(id) ? (id as CollectibleId) : "";
}

export function wear(slot: Slot, id: CollectibleId | ""): void {
  localStorage.setItem(key(slot), id);
}
