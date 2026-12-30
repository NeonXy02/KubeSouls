import arrowRight from "pixelarticons/svg/arrow-right.svg?raw";
import bookOpen from "pixelarticons/svg/book-open.svg?raw";
import box from "pixelarticons/svg/box.svg?raw";
import bug from "pixelarticons/svg/bug.svg?raw";
import building from "pixelarticons/svg/building.svg?raw";
import calendar from "pixelarticons/svg/calendar.svg?raw";
import chart from "pixelarticons/svg/chart.svg?raw";
import check from "pixelarticons/svg/check.svg?raw";
import circle from "pixelarticons/svg/circle.svg?raw";
import clock from "pixelarticons/svg/clock.svg?raw";
import close from "pixelarticons/svg/close.svg?raw";
import code from "pixelarticons/svg/code.svg?raw";
import coins from "pixelarticons/svg/coins.svg?raw";
import copy from "pixelarticons/svg/copy.svg?raw";
import crown from "pixelarticons/svg/crown.svg?raw";
import database from "pixelarticons/svg/database.svg?raw";
import doorClosed from "pixelarticons/svg/door-closed.svg?raw";
import fire from "pixelarticons/svg/fire.svg?raw";
import flagIcon from "pixelarticons/svg/flag.svg?raw";
import gift from "pixelarticons/svg/gift.svg?raw";
import globe from "pixelarticons/svg/globe.svg?raw";
import heart from "pixelarticons/svg/heart.svg?raw";
import hourglass from "pixelarticons/svg/hourglass.svg?raw";
import key from "pixelarticons/svg/key.svg?raw";
import lightbulb from "pixelarticons/svg/lightbulb.svg?raw";
import lock from "pixelarticons/svg/lock.svg?raw";
import login from "pixelarticons/svg/login.svg?raw";
import logout from "pixelarticons/svg/logout.svg?raw";
import map from "pixelarticons/svg/map.svg?raw";
import message from "pixelarticons/svg/message.svg?raw";
import moon from "pixelarticons/svg/moon.svg?raw";
import pause from "pixelarticons/svg/pause.svg?raw";
import play from "pixelarticons/svg/play.svg?raw";
import plug from "pixelarticons/svg/plug.svg?raw";
import radio from "pixelarticons/svg/radio.svg?raw";
import reload from "pixelarticons/svg/reload.svg?raw";
import robot from "pixelarticons/svg/robot.svg?raw";
import search from "pixelarticons/svg/search.svg?raw";
import server from "pixelarticons/svg/server.svg?raw";
import shield from "pixelarticons/svg/shield.svg?raw";
import shirt from "pixelarticons/svg/shirt.svg?raw";
import siren from "pixelarticons/svg/siren.svg?raw";
import skull from "pixelarticons/svg/skull.svg?raw";
import sliders from "pixelarticons/svg/sliders.svg?raw";
import snowflake from "pixelarticons/svg/snowflake.svg?raw";
import speedFast from "pixelarticons/svg/speed-fast.svg?raw";
import star from "pixelarticons/svg/star.svg?raw";
import store from "pixelarticons/svg/store.svg?raw";
import sun from "pixelarticons/svg/sun.svg?raw";
import sword from "pixelarticons/svg/sword.svg?raw";
import target from "pixelarticons/svg/target.svg?raw";
import terminal from "pixelarticons/svg/terminal.svg?raw";
import trash from "pixelarticons/svg/trash.svg?raw";
import trendingUp from "pixelarticons/svg/trending-up.svg?raw";
import trophy from "pixelarticons/svg/trophy.svg?raw";
import tv from "pixelarticons/svg/tv.svg?raw";
import undo from "pixelarticons/svg/undo.svg?raw";
import userPlus from "pixelarticons/svg/user-plus.svg?raw";
import users from "pixelarticons/svg/users.svg?raw";
import music from "pixelarticons/svg/music.svg?raw";
import volume3 from "pixelarticons/svg/volume-3.svg?raw";
import volumeX from "pixelarticons/svg/volume-x.svg?raw";
import warningDiamond from "pixelarticons/svg/warning-diamond.svg?raw";
import zap from "pixelarticons/svg/zap.svg?raw";
import dungeonURL from "./assets/tiny-dungeon.png";
import logoSVG from "./assets/logo.svg?raw";
import { h } from "./dom";
import type { AchievementId, UpgradeId } from "./types";

// Every icon stands next to a text that says the same, so all of them are
// hidden from assistive technology.

const icons = {
  "arrow-right": arrowRight,
  "book-open": bookOpen,
  box,
  bug,
  building,
  calendar,
  chart,
  check,
  circle,
  clock,
  close,
  code,
  coins,
  copy,
  crown,
  database,
  "door-closed": doorClosed,
  fire,
  flag: flagIcon,
  gift,
  globe,
  heart,
  hourglass,
  key,
  lightbulb,
  lock,
  login,
  logout,
  map,
  message,
  moon,
  pause,
  play,
  plug,
  radio,
  reload,
  robot,
  search,
  server,
  shield,
  shirt,
  siren,
  skull,
  sliders,
  snowflake,
  "speed-fast": speedFast,
  star,
  store,
  sun,
  sword,
  target,
  terminal,
  trash,
  "trending-up": trendingUp,
  trophy,
  tv,
  undo,
  "user-plus": userPlus,
  users,
  music,
  "volume-3": volume3,
  "volume-x": volumeX,
  "warning-diamond": warningDiamond,
  zap,
};

export type Icon = keyof typeof icons;

const drawings = new Map<string, Element>();

/** Turns one of the drawings of the build into an element. */
function drawing(svg: string, className: string): Element {
  let el = drawings.get(svg);
  if (!el) {
    el = new DOMParser().parseFromString(svg, "image/svg+xml").documentElement;
    drawings.set(svg, el);
  }
  const copy = document.importNode(el, true);
  copy.setAttribute("class", className);
  copy.setAttribute("aria-hidden", "true");
  return copy;
}

export const icon = (name: Icon, className = ""): Element => drawing(icons[name], `icon ${className}`);

/** The bonfire of the game, with a sword that nobody has ever restarted. */
export const logo = (className = ""): Element => drawing(logoSVG, `logo ${className}`);

const flags = {
  it: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 30 20"><path fill="#fff" d="M0 0h30v20H0z"/><path fill="#009246" d="M0 0h10v20H0z"/><path fill="#ce2b37" d="M20 0h10v20H20z"/></svg>',
  en: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 30 20"><path fill="#012169" d="M0 0h30v20H0z"/><path stroke="#fff" stroke-width="4" d="m0 0 30 20M30 0 0 20"/><path stroke="#c8102e" stroke-width="1.6" d="m0 0 30 20M30 0 0 20"/><path stroke="#fff" stroke-width="6.6" d="M15 0v20M0 10h30"/><path stroke="#c8102e" stroke-width="4" d="M15 0v20M0 10h30"/></svg>',
};

export const flag = (lang: keyof typeof flags): Element => drawing(flags[lang], "flag");

/** The hero, a friend or Bit, as they are on the map without a skin. */
export function kenneySprite(name: "hero" | "friend" | "bat"): HTMLElement {
  const el = h("span", { class: `sprite ${name}`, "aria-hidden": "true" });
  el.style.backgroundImage = `url("${dungeonURL}")`;
  return el;
}

const upgrades: Record<UpgradeId, Icon> = {
  "alias-pack": "terminal",
  "sidecar-bit": "robot",
  codex: "book-open",
  "diff-lens": "search",
  "readiness-shield": "shield",
  "liveness-respawn": "heart",
  "event-radar": "radio",
  "hpa-overdrive": "trending-up",
  "golden-signals": "chart",
  "time-machine": "hourglass",
  "priority-vip": "crown",
  "skin-crt": "tv",
  "skin-distroless": "box",
  "skin-monolith": "building",
  "skin-friday": "sun",
};

export const upgradeIcon = (id: UpgradeId): Icon => upgrades[id];

/** The big icon of a card. */
export function upgradeTile(id: UpgradeId): HTMLElement {
  return h("span", { class: `tile tile-${id}`, "aria-hidden": "true" }, id === "sidecar-bit" ? kenneySprite("bat") : icon(upgrades[id]));
}

const trophies: Record<AchievementId, Icon> = {
  "hello-world": "globe",
  hydra: "skull",
  baron: "skull",
  "it-was-dns": "skull",
  lich: "skull",
  reaper: "skull",
  chaos: "skull",
  "no-force": "sword",
  "no-hints": "lightbulb",
  "five-nines": "chart",
  "sub-minute": "clock",
  "world-class": "star",
  perfectionist: "check",
  "first-purchase": "coins",
  "platform-team": "users",
  capex: "store",
  "one-core": "coins",
  "friday-deployer": "sun",
  "night-shift": "moon",
  "works-on-latest": "server",
  "one-percent": "speed-fast",
  "second-life": "heart",
  blameless: "undo",
  overtime: "hourglass",
  "on-call": "siren",
  "daily-standup": "calendar",
  "root-cause": "bug",
  "pager-duty": "radio",
  "first-pull": "gift",
  "full-registry": "box",
};

/** The icon of a trophy, or a lock while it is still to win. */
export function trophyTile(id: AchievementId, have: boolean): HTMLElement {
  return h("span", { class: `tile ${have ? "won" : "locked"}`, "aria-hidden": "true" }, icon(have ? trophies[id] : "lock"));
}
