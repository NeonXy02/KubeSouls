import { openPack } from "./api";
import { type Slot, sprite, wear, worn } from "./collectibles";
import { h, region, rich } from "./dom";
import { currentLang, t } from "./i18n";
import { icon, kenneySprite, logo } from "./icons";
import { play } from "./sound";
import type { Card, Collectible, State } from "./types";

/** The page of the collection, and the window that opens the packs. */
export function createCollection(items: () => Collectible[], state: () => State | null, render: () => void, onClose: () => void) {
  const dialog = h("dialog", { class: "pack-window", "aria-labelledby": "pack-title" });
  dialog.addEventListener("close", onClose);
  // The window belongs to a single moment: a click outside puts it away.
  dialog.addEventListener("click", (e) => {
    if (e.target === dialog) dialog.close();
  });

  const wearButton = (slot: Slot, id: Collectible["id"] | "", collection: Record<string, number>, redraw: () => void): HTMLElement => {
    const on = worn(slot, collection) === id;
    return h(
      "button",
      {
        "data-focus": `wear-${slot}-${id}`,
        "aria-pressed": on ? "true" : "false",
        click: () => {
          wear(slot, id);
          redraw();
        },
      },
      icon(on ? "check" : "shirt"),
      t(on ? "collection.worn" : "collection.wear"),
    );
  };

  const sealed = (failed = false): void => {
    const tear = h("button", { class: "primary", click: () => void open(tear) }, icon("gift"), t("pack.tear"));
    dialog.className = "pack-window";
    dialog.replaceChildren(
      h("h2", { id: "pack-title" }, t("pack.title")),
      h("div", { class: "pack", "aria-hidden": "true" }, h("div", { class: "pack-top" }), h("div", { class: "pack-body" }, logo())),
      h("p", { class: "error", role: "alert" }, failed ? t("pack.failed") : ""),
      h("div", { class: "actions" }, tear, h("button", { click: () => dialog.close() }, t("pack.close"))),
    );
    tear.focus();
  };

  const open = async (button: HTMLButtonElement): Promise<void> => {
    button.disabled = true;
    try {
      const cards = await openPack();
      const left = (state()?.profile.packs ?? 1) - 1; // the new state may still be on its way
      dialog.classList.add("torn");
      play("tear");
      reveal(cards, left);
    } catch {
      sealed(true);
    }
  };

  const reveal = (cards: Card[], guess: number): void => {
    const best = cards.some((c) => items().find((x) => x.id === c.id)?.rarity === "legendary");
    setTimeout(() => play(best ? "win" : "prize"), 700);
    // The new cards count as found even before the next state arrives.
    const owned = Object.fromEntries(cards.map((c) => [c.id, 1]));
    const draw = (): void => {
      const collection = { ...state()?.profile.collection, ...owned };
      const found = cards.map((c, i) => {
        const x = items().find((y) => y.id === c.id)!;
        const el = h(
          "li",
          { class: `loot ${x.rarity}` },
          sprite(x.id),
          h("strong", {}, t(`item.${x.id}.name`)),
          h("span", { class: "rarity" }, t(`rarity.${x.rarity}`)),
          h("p", {}, rich(t(`item.${x.id}.text`))),
          h("span", { class: c.new ? "ok" : "muted" }, c.new ? t("pack.new") : t("pack.copy", { m: c.millicores })),
          x.kind !== "relic" && wearButton(x.kind, x.id, collection, () => {
            const at = document.activeElement?.getAttribute("data-focus");
            render();
            draw();
            dialog.classList.add("still");
            dialog.querySelector<HTMLElement>(`[data-focus="${at}"]`)?.focus();
          }),
        );
        el.style.animationDelay = `${0.45 + i * 0.3}s`;
        return el;
      });
      const next = h("button", { class: "primary", click: () => sealed() }, icon("gift"), t("pack.next", { n: guess }));
      const close = h("button", { class: guess > 0 ? "" : "primary", click: () => dialog.close() }, t("pack.close"));
      dialog.replaceChildren(
        h("h2", { id: "pack-title" }, t("pack.title")),
        h("div", { class: "found", role: "status" }, h("ul", { class: "plain cards" }, ...found)),
        h("div", { class: "actions" }, guess > 0 && next, close),
      );
      (guess > 0 ? next : close).focus();
    };
    // The pack tears before the cards come out.
    setTimeout(draw, document.documentElement.classList.contains("calm") ? 0 : 450);
  };

  const unpack = (): void => {
    if (!dialog.isConnected) document.body.append(dialog);
    if (!dialog.open) dialog.showModal();
    sealed();
  };

  const openButton = (): HTMLElement => h("button", { class: "primary", "data-focus": "open-pack", click: unpack }, icon("gift"), t("collection.open"));

  return {
    openButton,
    draw(el: HTMLElement, s: State, meter: HTMLElement): void {
      const { packs, collection, upgrades } = s.profile;
      const wearing = [worn("hero", collection), worn("pet", collection)];
      const list = items();
      region(el, ["collection", currentLang(), list, packs, collection, wearing, upgrades], () => {
        const card = (x: Collectible): HTMLElement => {
          const n = collection[x.id] ?? 0;
          return h(
            "li",
            { class: `loot ${n ? x.rarity : "unknown"}` },
            sprite(x.id, n > 0),
            h("strong", {}, n ? t(`item.${x.id}.name`) : t("collection.missing")),
            h("span", { class: "rarity" }, t(`rarity.${x.rarity}`)),
            n > 0 && h("p", {}, rich(t(`item.${x.id}.text`))),
            n > 1 && h("span", { class: "muted" }, t("collection.copies", { n })),
            n > 0 && x.kind !== "relic" && wearButton(x.kind, x.id, collection, render),
          );
        };
        const original = (slot: Slot): HTMLElement =>
          h("li", { class: "loot" }, kenneySprite(slot === "hero" ? "hero" : "bat"), h("strong", {}, t("collection.default")), wearButton(slot, "", collection, render));
        const section = (kind: Collectible["kind"]): (HTMLElement | false)[] => {
          const here = list.filter((x) => x.kind === kind);
          return [
            h("h3", {}, t(`collection.${kind}`), h("span", { class: "muted" }, `${here.filter((x) => collection[x.id]).length}/${here.length}`)),
            kind === "pet" && !upgrades.includes("sidecar-bit") && h("p", { class: "note" }, t("collection.needBit")),
            h("ul", { class: "plain cards" }, kind !== "relic" && original(kind), ...here.map(card)),
          ];
        };
        return [
          h("h2", {}, icon("gift"), t("collection.title", { n: Object.keys(collection).length, total: list.length })),
          meter,
          packs > 0
            ? h("div", { class: "card hero pack-offer" }, h("strong", {}, t("collection.waiting", { n: packs })), openButton())
            : h("p", { class: "muted" }, t("collection.none")),
          ...section("hero"),
          ...section("pet"),
          ...section("relic"),
        ];
      });
    },
  };
}
