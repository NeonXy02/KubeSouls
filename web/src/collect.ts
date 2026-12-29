import { h } from "./dom";
import { type Icon, icon } from "./icons";
import { isCalm } from "./motion";

const PIECES = 10;

/**
 * Shows a reward on its way to the header: pieces jump out of one element, fly
 * to another and land one by one. landed gets the part that has arrived, from
 * 0 to 1. Without animations everything arrives at once.
 */
export function collect(from: Element, to: Element, name: Icon, gain: string, delay: number, landed: (part: number) => void): void {
  const badge = (): void => {
    const el = h("span", { class: `gain ${name}`, "aria-hidden": "true" }, gain);
    const r = to.getBoundingClientRect();
    el.style.left = `${r.left}px`;
    el.style.top = `${r.bottom + 6}px`;
    document.body.append(el);
    setTimeout(() => el.remove(), 2600);
  };
  if (isCalm()) {
    landed(1);
    badge();
    return;
  }
  const a = from.getBoundingClientRect();
  const b = to.getBoundingClientRect();
  const [x, y] = [a.left + Math.min(a.width / 2, 140), a.top + a.height / 2];
  const [dx, dy] = [b.left + 12 - x, b.top + b.height / 2 - y];
  let arrived = 0;
  for (let i = 0; i < PIECES; i++) {
    const piece = h("span", { class: `piece ${name}`, "aria-hidden": "true" }, icon(name));
    piece.style.left = `${x - 14}px`;
    piece.style.top = `${y - 14}px`;
    document.body.append(piece);
    const angle = (i / PIECES) * Math.PI * 2 + delay;
    const [jx, jy] = [Math.cos(angle) * (46 + (i % 3) * 18), Math.sin(angle) * 40 - 26];
    const flight = piece.animate(
      [
        { transform: "translate(0, 0) scale(0.2)", opacity: 0, easing: "cubic-bezier(0.2, 0.9, 0.4, 1)" },
        { transform: `translate(${jx}px, ${jy}px) scale(1.25)`, opacity: 1, offset: 0.35, easing: "ease-in-out" },
        { transform: `translate(${jx}px, ${jy + 6}px) scale(1.1)`, opacity: 1, offset: 0.45, easing: "cubic-bezier(0.6, 0, 0.9, 0.5)" },
        { transform: `translate(${dx}px, ${dy}px) scale(0.6)`, opacity: 1 },
      ],
      { duration: 1250, delay: delay + i * 70, fill: "both" },
    );
    flight.onfinish = () => {
      piece.remove();
      arrived++;
      landed(arrived / PIECES);
      to.animate([{ transform: "scale(1.18)" }, { transform: "scale(1)" }], { duration: 160 });
      if (arrived === 1) badge();
    };
  }
}
