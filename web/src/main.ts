import { getAchievements, getCollectibles, getDiff, getMissions, getShop, login, post, Unauthorized, watchState } from "./api";
import { collect } from "./collect";
import { worn } from "./collectibles";
import { createCollection } from "./collection";
import { createCoop } from "./coop";
import { h, region, rich } from "./dom";
import { currentLang, type Key, pick, t, toggleLang } from "./i18n";
import { flag, type Icon, icon, logo, trophyTile, upgradeIcon, upgradeTile } from "./icons";
import { isCalm, toggleCalm } from "./motion";
import type { MapNode, NodeState, Stage } from "./stage";
import { hasMusic, listen, toggleMusic } from "./music";
import { createOnCall } from "./oncall";
import { isMuted, play, toggleMute } from "./sound";
import { applySkin, currentSkin, isSkin, wearSkin } from "./skin";
import "./style.css";
import { symbols } from "./symbols";
import { openTerminal } from "./terminal";
import type { Achievement, Change, Check, Collectible, Feature, Mission, Pod, Power, State, Upgrade, Workload } from "./types";
import { worlds } from "./worlds";

const app = document.querySelector<HTMLElement>("#app")!;

type Tab = "missions" | "coop" | "oncall" | "shop" | "collection" | "codex" | "trophies";

let missions: Mission[] = [];
let shop: Upgrade[] = [];
let trophies: Achievement[] = [];
let collectibles: Collectible[] = [];
let fresh: string[] = [];
let state: State | null = null;
let stage: Stage | null = null;
let terminal: ReturnType<typeof openTerminal> | null = null;
let tab: Tab = "missions";
/** What the shell belongs to: another game or role needs a new one. */
let shellOf = "";
let selected = "";
let changes: Change[] = [];
let clockOffset = 0;
let connected = true;
let actionError = false;
/** What the header shows. After a reward it waits for the coins to land. */
let shown = { xp: 0, millicores: 0 };
let reward: { xp: number; millicores: number } | null = null;
let sent: { xp: number; millicores: number } | null = null;

const el = {
  header: h("header", { class: "bar" }),
  alert: h("div", { class: "alert", role: "status" }),
  toast: h("div", { class: "alert toast", role: "status" }),
  spoken: h("div", { class: "spoken", role: "status" }),
  hud: h("section", { class: "box" }),
  tabs: h("nav", { class: "tabs" }),
  main: h("section", { class: "main", tabindex: "-1", "aria-label": "KubeSouls" }),
  diff: h("section", { class: "box" }),
  scene: h("section", { class: "box" }),
  stage: h("div", { class: "stage", "aria-hidden": "true" }),
  terminalTitle: h("div", { class: "terminal-title" }),
  terminal: h("div", { class: "terminal" }),
};

async function act(path: string): Promise<void> {
  actionError = false;
  try {
    await post(path);
  } catch {
    actionError = true;
  }
  render();
}

function clock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

function stars(n: number): HTMLElement {
  return h("span", { class: "stars", role: "img", "aria-label": t("missions.stars", { n }) }, "★".repeat(n) + "☆".repeat(3 - n));
}

function goalText(c: Check): string {
  const { allowed, ...rest } = c;
  if (c.type === "serviceRoutes" && c.targetPort) return t("mission.goal.serviceRoutesPort", rest);
  const key = c.type === "accessAllowed" && !allowed ? "mission.goal.accessDenied" : (`mission.goal.${c.type}` as const);
  return t(key, rest);
}

/** Minutes, difficulty and reward of a mission. */
function meta(m: Mission): HTMLElement {
  return h("p", { class: "muted meta" }, icon("clock"), t("missions.meta", { min: m.estimatedMinutes, d: m.difficulty, m: m.reward }));
}

const onCall = createOnCall(launch, () => render(), stars);
const coop = createCoop({ render: () => render(), stars, goalText, budget: (n) => meter("boss.budget", n, "budget"), owns, shareable: (code) => onCall.shareable(code) });
const collection = createCollection(
  () => collectibles,
  () => state,
  () => render(),
  () => {
    render();
    // The browser moves the focus after this event, to a button that may be gone.
    setTimeout(() => {
      if (document.activeElement === document.body) focusMain();
    });
  },
);

function owns(id: string): boolean {
  return state?.profile.upgrades.includes(id) ?? false;
}

/** True while the arena belongs to a mission. */
const inMission = (s: State): boolean => ["active", "completed", "failed"].includes(s.mission.phase);

function nodeState(s: State, m: Mission): NodeState {
  if (s.profile.results[m.id]) return "done";
  return m.locked ? "locked" : "open";
}

function start(m: Mission): void {
  if (state?.mission.phase === "idle" && !state.coop.side && !m.locked) launch(m);
}

/** The time zone is for the achievements that look at the clock. */
function launch(m: Mission): void {
  void act(`/api/missions/${m.id}/start?tz=${-new Date().getTimezoneOffset()}`);
}

/** Walks to a mission. Choosing the one where the player already is starts it. */
function choose(id: string): void {
  const m = missions.find((x) => x.id === id);
  if (!m) return;
  if (selected === id) {
    start(m);
    return;
  }
  selected = id;
  tab = "missions";
  render();
  el.main.querySelector<HTMLElement>(`[data-focus="node-${CSS.escape(id)}"]`)?.focus();
}

function drawHeader(s: State): void {
  const p = s.profile;
  region(el.header, [currentLang(), p.rank, p.nextRankXp, isCalm(), isMuted(), hasMusic()], () => {
    const stat = (name: string, label: Key, picture: Icon, ...value: (HTMLElement | string)[]) =>
      h("div", { class: `stat ${name}`, "data-stat": name }, icon(picture), h("span", {}, t(label)), h("strong", {}, ...value));
    const toggle = (name: string, picture: Element, label: Key, click: () => void, lang: string | false = false) =>
      h(
        "button",
        {
          "data-focus": name,
          lang,
          click: () => {
            click();
            render();
          },
        },
        picture,
        t(label),
      );
    const other = currentLang() === "it" ? "en" : "it";
    return [
      h("h1", {}, logo(), "KubeSouls"),
      stat("rank", "stat.rank", "crown", t(`rank.${p.rank}` as Key)),
      h("div", { class: "xp-box" }, stat("xp", "stat.xp", "fire"), h("div", { class: "xp-bar", "aria-hidden": "true" }, h("span"))),
      stat("wallet", "stat.wallet", "coins"),
      h(
        "div",
        { class: "actions end" },
        toggle("motion", icon(isCalm() ? "play" : "pause"), isCalm() ? "motion.off" : "motion.on", () => {
          toggleCalm();
          applyMotion();
        }),
        toggle("music", icon("music"), hasMusic() ? "music.on" : "music.off", toggleMusic),
        toggle("sound", icon(isMuted() ? "volume-x" : "volume-3"), isMuted() ? "sound.off" : "sound.on", toggleMute),
        toggle("lang", flag(other), "lang.switch", toggleLang, other),
      ),
    ];
  });
  if (!reward) shown = { xp: p.xp, millicores: p.millicores };
  drawTotals(s);
}

function drawTotals(s: State): void {
  const next = s.profile.nextRankXp;
  const { xp, millicores } = shown;
  el.header.querySelector(".xp strong")!.textContent = next ? `${xp} / ${next}` : String(xp);
  el.header.querySelector(".wallet strong")!.textContent = `${millicores}m`;
  el.header.querySelector<HTMLElement>(".xp-bar span")!.style.width = `${next ? Math.min(100, (xp / next) * 100) : 100}%`;
}

/** Sends the reward from the debrief to the header. */
function collectReward(): void {
  const from = el.main.querySelector(".reward");
  if (!reward || !from) return;
  if (sent === reward) return;
  const [before, gain] = [{ ...shown }, reward];
  sent = gain;
  // Without animations everything lands at once: count before sending.
  let landing = [gain.millicores, gain.xp].filter((n) => n > 0).length;
  const send = (kind: "xp" | "millicores", target: string, picture: Icon, text: string, delay: number): void => {
    if (gain[kind] <= 0) return;
    collect(from, el.header.querySelector(target)!, picture, text, delay, (part) => {
      if (reward !== gain) return; // the player has already left
      shown = { ...shown, [kind]: before[kind] + Math.round(gain[kind] * part) };
      play("coin");
      if (part === 1 && --landing === 0) {
        reward = null;
        if (state) shown = { xp: state.profile.xp, millicores: state.profile.millicores }; // a pack may have paid too
      }
      if (state) drawTotals(state);
    });
  };
  send("millicores", ".wallet", "coins", `+${gain.millicores}m`, 350);
  send("xp", ".xp", "fire", `+${gain.xp} XP`, 750);
}

function applyMotion(): void {
  document.documentElement.classList.toggle("calm", isCalm());
  stage?.setCalm(isCalm());
}

function drawAlert(s: State): void {
  const m = s.mission;
  const key: Key | null = !connected
    ? "connection.lost"
    : actionError
      ? "error.action"
      : m.notice
        ? `notice.${m.notice}`
        : m.phase === "booting" || m.phase === "starting" || m.phase === "stopping"
          ? `phase.${m.phase}`
          : null;
  region(el.alert, [currentLang(), key], () => [key ? h("p", {}, t(key)) : null]);
}

const tabIcons: Record<Tab, Icon> = { missions: "map", coop: "users", oncall: "siren", shop: "store", collection: "gift", codex: "book-open", trophies: "trophy" };

function drawTabs(s: State): void {
  const show = !inMission(s);
  const list: Tab[] = ["missions", "coop", "oncall", "shop", "collection", ...(owns("codex") ? (["codex"] as const) : []), "trophies"];
  const packs = s.profile.packs;
  const inRoom = s.coop.side !== "";
  region(el.tabs, [currentLang(), show, tab, list, packs, inRoom], () =>
    show
      ? list.map((x) =>
          h(
            "button",
            {
              "data-focus": `tab-${x}`,
              "aria-current": x === tab ? "page" : false,
              click: () => {
                tab = x;
                if (x === "oncall") onCall.load();
                if (x === "coop") coop.load();
                render();
              },
            },
            icon(tabIcons[x]),
            t(`tab.${x}`),
            x === "collection" && packs > 0 && h("span", { class: "count", "aria-label": t("collection.waiting", { n: packs }) }, String(packs)),
            x === "coop" && inRoom && icon("fire", "lit"),
          ),
        )
      : [],
  );
}

function drawMissions(s: State): void {
  const m = missions.find((x) => x.id === selected);
  region(el.main, ["list", currentLang(), missions, selected, s.preflight, s.profile.results, s.mission.phase, s.coop.side], () => {
    if (!m) return [];
    const missing = m.requires.find((f) => s.preflight[f] !== "yes");
    const result = s.profile.results[m.id];
    const features: Feature[] = ["storageClass", "metricsServer", "networkPolicy"];
    const mark: Record<NodeState, Icon> = { done: "check", open: "target", locked: "lock" };
    return [
      h("p", { class: "muted" }, t("map.help")),
      h(
        "div",
        { class: "nodes worlds", role: "group", "aria-label": t("map.worlds") },
        ...worlds.map((name, i) => {
          const inside = missions.filter((x) => x.world === i + 1);
          const target = inside.find((x) => nodeState(s, x) === "open") ?? inside[0];
          const st = inside.every((x) => s.profile.results[x.id]) ? "done" : target && nodeState(s, target) !== "locked" ? "open" : "locked";
          return h(
            "button",
            {
              "data-focus": `world-${i + 1}`,
              "aria-pressed": m.world === i + 1 ? "true" : "false",
              "aria-label": `${t("missions.world", { n: i + 1 })}, ${name}, ${t(`mission.state.${st}`)}`,
              title: name,
              class: st,
              click: () => {
                if (!target || m.world === i + 1) return;
                selected = target.id;
                render();
              },
            },
            icon(mark[st]),
            t("missions.world", { n: i + 1 }),
          );
        }),
      ),
      h(
        "div",
        { class: "nodes", role: "group", "aria-label": worlds[m.world - 1]! },
        ...missions.filter((x) => x.world === m.world).map((x, i) => {
          const st = nodeState(s, x);
          return h(
            "button",
            {
              "data-focus": `node-${x.id}`,
              "aria-pressed": x.id === selected ? "true" : "false",
              "aria-label": `${x.boss ? "Boss" : `${x.world}-${i + 1}`}, ${pick(x.title)}, ${t(`mission.state.${st}`)}`,
              class: st,
              click: () => choose(x.id),
            },
            icon(x.boss && st === "open" ? "skull" : mark[st]),
            x.boss ? "Boss" : `${x.world}-${i + 1}`,
          );
        }),
      ),
      h(
        "article",
        { class: `card hero ${m.boss ? "boss" : ""}` },
        h("div", { class: "eyebrow" }, `${t("missions.world", { n: m.world })}, ${worlds[m.world - 1]}`),
        h("h2", {}, pick(m.title), " ", result ? stars(result.stars) : null),
        h("p", {}, rich(pick(m.briefing))),
        meta(m),
        m.boss && h("p", { class: "muted" }, icon("skull"), t("boss.rule")),
        (result?.stars ?? 0) < 3 && h("p", { class: "muted" }, icon("gift"), t("pack.promise")),
        m.locked
          ? h("p", {}, icon("lock"), t("mission.locked"))
          : h(
              "button",
              { class: "primary", "data-focus": "start", disabled: s.mission.phase !== "idle" || s.coop.side !== "", click: () => start(m) },
              icon(result ? "reload" : "play"),
              t(result ? "missions.replay" : "missions.start"),
            ),
        s.coop.side !== "" && h("p", { class: "note" }, icon("fire"), t("coop.busy")),
        missing && h("p", { class: "muted" }, t("missions.simulated", { f: t(`preflight.${missing}`) })),
      ),
      missions.every((x) => s.profile.results[x.id]) && h("p", { class: "reward" }, t("map.next")),
      h("h3", {}, t("preflight.title")),
      h("ul", { class: "plain muted" }, ...features.map((f) => h("li", { class: s.preflight[f] }, icon(s.preflight[f] === "yes" ? "check" : s.preflight[f] === "no" ? "close" : "circle"), `${t(`preflight.${f}`)}: ${t(`preflight.${s.preflight[f]}`)}`))),
    ];
  });
}

function drawShop(s: State): void {
  const { millicores, upgrades } = s.profile;
  region(el.main, ["shop", currentLang(), shop, millicores, upgrades, s.mission.phase, currentSkin()], () => [
    h("h2", {}, icon("store"), t("shop.title")),
    h("p", { class: "muted" }, t("shop.text")),
    ...shop.map((u) => {
      const owned = upgrades.includes(u.id);
      return h(
        "article",
        { class: `card item ${owned ? "owned" : ""}` },
        upgradeTile(u.id),
        h("h3", {}, t(`upgrade.${u.id}.name`)),
        h("p", {}, rich(t(`upgrade.${u.id}.text`))),
        owned
          ? isSkin(u.id)
            ? skinButton(u.id)
            : h("p", { class: "ok" }, icon("check"), t("shop.owned"))
          : millicores < u.price
            ? h("p", { class: "muted" }, icon("lock"), `${u.price}m. ${t("shop.poor", { m: u.price - millicores })}`)
            : h(
                "button",
                { class: "primary", "data-focus": `buy-${u.id}`, disabled: s.mission.phase !== "idle", click: () => void act(`/api/shop/${u.id}/buy`) },
                icon("coins"),
                t("shop.buy", { m: u.price }),
              ),
      );
    }),
  ]);
}

function skinButton(id: Parameters<typeof wearSkin>[0]): HTMLElement {
  const on = currentSkin() === id;
  return h(
    "button",
    {
      "data-focus": `wear-${id}`,
      "aria-pressed": on ? "true" : "false",
      click: () => {
        wearSkin(on ? "" : id);
        render();
      },
    },
    t(on ? "shop.takeOff" : "shop.wear"),
  );
}

function drawTrophies(s: State): void {
  const won = s.profile.achievements;
  region(el.main, ["trophies", currentLang(), trophies, won], () => [
    h("h2", {}, icon("trophy"), t("trophies.title", { n: won.length, total: trophies.length })),
    h(
      "ul",
      { class: "plain trophies" },
      ...trophies.map((x) => {
        const have = won.includes(x.id);
        const hidden = x.secret && !have;
        return h(
          "li",
          { class: `card item ${have ? "owned" : "muted"}` },
          trophyTile(x.id, have),
          h("h3", {}, hidden ? t("trophies.secret") : t(`trophy.${x.id}.name`)),
          h("p", {}, rich(hidden ? t("trophies.secretText") : t(`trophy.${x.id}.text`))),
          h("p", { class: "eyebrow" }, t(have ? "trophies.yes" : "trophies.no")),
        );
      }),
    ),
  ]);
}

function drawToast(s: State): void {
  region(el.toast, [currentLang(), fresh], () =>
    s.profile.achievements.filter((id) => fresh.includes(id)).map((id) => h("p", {}, icon("trophy"), h("strong", {}, t("trophies.new")), ` ${t(`trophy.${id}.name`)}`)),
  );
}

/** Announces what was not in the last state, for a few seconds. */
function noticeTrophies(before: State | null, now: State): void {
  if (!before) return;
  const added = now.profile.achievements.filter((id) => !before.profile.achievements.includes(id));
  if (added.length === 0) return;
  fresh = [...fresh, ...added];
  setTimeout(() => {
    fresh = fresh.filter((id) => !(added as string[]).includes(id));
    render();
  }, 12_000);
}

/** Holds the totals of the header until the reward has been collected. */
function noticeReward(before: State | null, now: State): void {
  if (now.mission.phase !== "completed") reward = null;
  // A guest is paid a moment after the end of the game.
  if (!before || before.mission.earned || !now.mission.earned) return;
  const xp = now.profile.xp - before.profile.xp;
  const millicores = now.profile.millicores - before.profile.millicores;
  if (xp > 0 || millicores > 0) reward = { xp, millicores };
}

/** Plays a sound for what has changed, and tells it to screen readers. */
function noticeChanges(before: State | null, now: State): void {
  if (!before) return;
  const [a, b] = [before.mission, now.mission];
  const news = a.phase === b.phase ? coop.news(before, now) : null;
  if (news) {
    play(news.sound);
    if (news.text) el.spoken.textContent = news.text;
    return;
  }
  if (now.profile.achievements.length > before.profile.achievements.length || now.profile.upgrades.length > before.profile.upgrades.length) play("prize");
  if (a.phase !== b.phase) {
    if (b.phase === "active") play("start");
    if (b.phase === "completed" || b.phase === "failed") {
      play(b.phase === "completed" ? "win" : "lose");
      el.spoken.textContent = t(b.phase === "completed" ? "debrief.title" : "failed.title");
    }
    return;
  }
  if (b.phase !== "active") return;
  // The goals change with each wave of a boss: compare only the same ones.
  const same = JSON.stringify(a.goals) === JSON.stringify(b.goals);
  const turned = same ? b.goals.flatMap((g, i) => (a.checks[i] !== b.checks[i] ? [{ g, ok: b.checks[i] ?? false }] : [])) : [];
  if (turned.length > 0) {
    play(turned.some((x) => x.ok) ? "good" : "bad");
    el.spoken.textContent = turned.map((x) => `${goalText(x.g)}: ${t(x.ok ? "mission.goal.done" : "mission.goal.todo")}`).join(". ");
    return;
  }
  const was = new Map(before.world.pods.map((p) => [p.name, p.state]));
  const turnedInto = now.world.pods.filter((p) => was.get(p.name) !== p.state).map((p) => p.state);
  if (turnedInto.includes("oomKilled")) play("confetti");
  else if (turnedInto.includes("crashLoop")) play("stumble");
}

/** The four golden signals of the arena, seen from the requests of the game. */
function drawHUD(s: State): void {
  const x = s.signals;
  region(el.hud, [currentLang(), x], () => {
    if (!x) return [];
    const stat = (key: Key, value: string): HTMLElement => h("div", {}, h("dt", { class: "muted" }, t(key)), h("dd", {}, value));
    const none = x.samples === 0;
    return [
      h("h3", {}, icon("chart"), t("hud.title")),
      h(
        "dl",
        { class: "hud" },
        stat("hud.latency", x.latencyMs ? `${x.latencyMs} ms` : "-"),
        stat("hud.traffic", none ? "-" : t("hud.perMinute", { n: x.perMinute })),
        stat("hud.errors", none ? "-" : `${x.errorsPct}%`),
        stat("hud.saturation", `${x.saturation}%`),
      ),
    ];
  });
}

/** The mission in progress: a shift is not in the list of the campaign. */
function current(s: State): Mission | undefined {
  if (s.mission.coop) return s.coop.incident;
  return s.shift ?? missions.find((x) => x.id === s.mission.missionId);
}

function lesson(m: Pick<Mission, "debrief" | "docs">): (HTMLElement | null)[] {
  if (!m.debrief) return [];
  return [
    h("h3", {}, t("debrief.cause")),
    h("p", {}, rich(pick(m.debrief.cause))),
    h("h3", {}, t("debrief.fix")),
    h("p", {}, rich(pick(m.debrief.fix))),
    h("h3", {}, t("debrief.command")),
    h("p", {}, h("code", {}, m.debrief.command)),
    m.docs ? h("p", {}, h("a", { href: m.docs, target: "_blank", rel: "noreferrer" }, t("debrief.docs"))) : null,
  ];
}

function drawCodex(): void {
  region(el.main, ["codex", currentLang(), missions], () => {
    const known = missions.filter((m) => m.debrief);
    return [
      h("h2", {}, icon("book-open"), t("codex.title")),
      known.length === 0 && h("p", { class: "muted" }, t("codex.empty")),
      known.length > 0 && h("p", { class: "muted" }, t("codex.count", { n: known.length, total: missions.length })),
      ...worlds.flatMap((name, i) => {
        const here = known.filter((m) => m.world === i + 1);
        if (here.length === 0) return [];
        return [h("h3", {}, name), ...here.map((m) => h("details", { class: "card" }, h("summary", {}, `${pick(m.title)}: ${m.skills.join(", ")}`), ...lesson(m)))];
      }),
    ];
  });
}

function meter(label: Key, percent: number, kind: string): HTMLElement {
  const bar = h("div", { class: `meter ${kind}`, role: "meter", "aria-label": t(label), "aria-valuemin": "0", "aria-valuemax": "100", "aria-valuenow": String(percent) }, h("span"));
  (bar.firstChild as HTMLElement).style.width = `${percent}%`;
  return h("div", {}, h("div", { class: "meter-label" }, h("span", {}, t(label)), h("strong", {}, `${percent}%`)), bar);
}

function bossMeters(s: State): HTMLElement | null {
  const m = s.mission;
  if (m.budget === undefined) return null;
  if (s.shift) return h("div", { class: "meters" }, meter("boss.budget", m.budget, "budget"));
  const total = m.goals.length + m.hidden;
  const alive = total - m.checks.filter(Boolean).length;
  return h("div", { class: "meters" }, meter("boss.budget", m.budget, "budget"), meter("boss.life", Math.round((alive / total) * 100), "life"));
}

/** The upgrades that work once in each boss fight. */
function powerBar(powers: Power[]): HTMLElement | null {
  if (powers.length === 0) return null;
  return h(
    "div",
    { class: "actions" },
    ...powers.map((p) => {
      const name = t(`upgrade.${p.id}.name`);
      if (p.until) return h("span", { class: "power on" }, icon(upgradeIcon(p.id)), `${name}: `, h("strong", { class: "countdown", "data-until": String(p.until) }));
      if (p.used) return h("span", { class: "power muted" }, icon(upgradeIcon(p.id)), `${name}: ${t("power.used")}`);
      if (p.auto) return h("span", { class: "power" }, icon(upgradeIcon(p.id)), `${name}: ${t("power.auto")}`);
      return h("button", { "data-focus": `power-${p.id}`, click: () => void act(`/api/mission/use/${p.id}`) }, icon(upgradeIcon(p.id)), name);
    }),
  );
}

function drawActive(s: State, m: Mission): void {
  const st = s.mission;
  region(el.main, ["active", currentLang(), m.id, st.hints, st.goals, st.checks, st.hidden, st.budget, st.powers, st.simulated, s.profile.upgrades], () => [
    h("div", { class: "eyebrow" }, m.shift ? `${t("tab.oncall")}, ${m.shift.code}` : t("missions.world", { n: m.world })),
    h("h2", {}, pick(m.title)),
    bossMeters(s),
    powerBar(st.powers),
    st.simulated && h("p", { class: "note" }, t("mission.simulated", { f: t(`preflight.${st.simulated}`) })),
    h("p", {}, rich(pick(m.briefing))),
    h("p", {}, icon("clock"), `${t("mission.time")}: `, h("strong", { class: "timer" }), ` / ${m.estimatedMinutes}:00`),
    h("h3", {}, icon("target"), t("mission.goals")),
    h(
      "ul",
      { class: "plain" },
      ...st.goals.map((c, i) => {
        const ok = st.checks[i] ?? false;
        return h("li", { class: ok ? "ok" : "" }, icon(ok ? "check" : "circle"), `${goalText(c)} (${t(ok ? "mission.goal.done" : "mission.goal.todo")})`);
      }),
      st.hidden > 0 && h("li", { class: "muted" }, t("mission.goal.hidden", { n: st.hidden })),
    ),
    h("h3", {}, icon("lightbulb"), t("mission.hints")),
    m.shift && m.shift.liars > 0 && h("p", { class: "note" }, t("oncall.liars", { n: m.shift.liars })),
    h("ol", { class: "hints" }, ...st.hints.map((x) => h("li", {}, rich(pick(x))))),
    st.hints.length === 0 && h("p", { class: "muted" }, t(owns("sidecar-bit") ? "mission.hint.bit" : "mission.hint.warning")),
    h(
      "div",
      { class: "actions" },
      st.hints.length < m.hintCount &&
        h(
          "button",
          { "data-focus": "hint", click: () => void act("/api/mission/hint") },
          icon("lightbulb"),
          t("mission.hint.button", { n: st.hints.length + 1, total: m.hintCount }),
        ),
      h("button", { "data-focus": "restart", click: () => void act("/api/mission/restart") }, icon("reload"), t(owns("time-machine") ? "mission.rewind" : "mission.restart")),
      h("button", { "data-focus": "stop", click: () => void act("/api/mission/stop") }, icon("logout"), t("mission.abandon")),
    ),
    h("p", { class: "muted" }, t(owns("time-machine") ? "mission.rewind.text" : "mission.restart.text")),
  ]);
  tickClock();
}

function drawFailed(s: State, m: Mission): void {
  region(el.main, ["failed", currentLang(), m.id, s.coop.room], () => [
    h("div", { class: "eyebrow" }, pick(m.title)),
    h("h2", {}, icon("skull"), t("failed.title")),
    bossMeters(s),
    h("p", {}, t(s.mission.coop ? "coop.failed" : m.shift ? "oncall.failed" : "failed.text")),
    ...(s.mission.coop && s.coop.room ? coop.back(s, s.coop.room) : [h(
      "div",
      { class: "actions" },
      h("button", { class: "primary", "data-focus": "retry", click: () => launch(m) }, icon("reload"), t("failed.retry")),
      h("button", { "data-focus": "leave", click: () => void act("/api/mission/stop") }, t("mission.leave")),
    )]),
  ].filter((x) => x !== false));
}

function drawDebrief(s: State, m: Mission): void {
  const e = s.mission.earned!;
  const room = s.mission.coop && s.coop.room;
  region(el.main, ["debrief", currentLang(), m, e, s.profile.packs, onCall.key(), room], () => {
    const star = (label: Key, won: boolean) => h("li", { class: won ? "ok" : "" }, `${won ? "★" : "☆"} ${t(label)} (${t(won ? "star.yes" : "star.no")})`);
    return [
      h("div", { class: "eyebrow" }, pick(m.title)),
      h("h2", {}, icon("trophy"), t(room ? "coop.won" : "debrief.title"), " ", stars(e.stars)),
      room && coop.party(s, room, false),
      room && h("p", {}, t(room.alone ? "coop.won.alone" : "coop.won.team", { a: room.host.name, b: room.guest?.name ?? "" })),
      h("p", { class: "reward" }, icon("coins"), icon("fire"), e.millicores > 0 ? t("debrief.reward", { m: e.millicores, xp: e.xp, t: clock(e.seconds) }) : t("debrief.nothing")),
      h("ul", { class: "plain" }, star("star.completed", true), star("star.noHints", e.noHints), star("star.inTime", e.inTime)),
      e.pack && s.profile.packs > 0 && h("div", { class: "card hero pack-offer" }, h("strong", {}, t("pack.won")), collection.openButton()),
      ...lesson(m),
      m.shift && onCall.shareable(m.shift.code),
      ...(m.shift?.lessons ?? []).map((x) => h("section", { class: "card" }, h("h3", {}, h("code", {}, x.service)), ...lesson(x))),
      ...(room
        ? coop.back(s, room)
        : [h("div", { class: "actions" }, h("button", { class: "primary", "data-focus": "leave", click: () => void act("/api/mission/stop") }, t(m.shift ? "oncall.abandon" : "mission.leave")))]),
    ];
  });
}

function drawDiff(s: State): void {
  const show = inMission(s) && owns("diff-lens");
  region(el.diff, [currentLang(), show, changes], () => {
    if (!show) return [];
    const line = (c: Change): HTMLElement =>
      c.kind === "changed"
        ? h("li", {}, h("strong", {}, c.object), ` ${c.path}: `, h("del", {}, c.from || t("diff.empty")), " → ", h("ins", {}, c.to || t("diff.empty")))
        : h("li", {}, h("strong", {}, c.object), ` ${t(`diff.${c.kind}`)}`);
    return [h("h3", {}, icon("search"), t("diff.title")), changes.length ? h("ul", { class: "plain diff" }, ...changes.map(line)) : h("p", { class: "muted" }, t("diff.none"))];
  });
}

let diffTimer = 0;

/** Asks for the changes at most once a second while the arena moves. */
function refreshDiff(s: State): void {
  if (!inMission(s) || !owns("diff-lens")) {
    changes = [];
    return;
  }
  if (diffTimer) return;
  diffTimer = window.setTimeout(() => {
    diffTimer = 0;
    getDiff()
      .then((list) => {
        changes = list;
        if (state) drawDiff(state);
      })
      .catch(() => undefined); // the mission has just ended
  }, 1000);
}

function drawScene(s: State): void {
  const show = inMission(s);
  const duo = s.mission.phase === "active" && s.mission.coop !== undefined && s.coop.room?.guest?.online === true && !s.coop.room.alone;
  region(el.scene, [currentLang(), show, show && s.world, duo], () => {
    if (!show) return [];
    const radar = (text?: string): HTMLElement | null => (text ? h("span", { class: "radar" }, text) : null);
    const workload = (w: Workload): HTMLElement =>
      h("li", { class: w.ready < w.want ? "" : "ok" }, h("strong", {}, `${w.kind}/${w.name}`), ` ${t("scene.ready", { n: w.ready, total: w.want })}`, radar(w.warning));
    const pod = (p: Pod): HTMLElement =>
      h(
        "li",
        { class: `pod ${p.state}` },
        h("span", { class: "badge", "aria-hidden": "true" }, symbols[p.state]),
        h(
          "span",
          {},
          h("strong", {}, p.name),
          ` ${t(`pod.${p.state}`)}`,
          h("span", { class: "muted" }, ` ${p.reason}${p.restarts > 0 ? `, ${t("scene.restarts", { n: p.restarts })}` : ""}`),
          radar(p.warning),
        ),
        duo && h("button", { class: "point", "data-focus": `look-${p.name}`, "aria-label": t("coop.say.look.label", { pod: p.name }), click: () => coop.act("say", `look:${p.name}`) }, icon("target"), t("coop.say.look.button")),
      );
    return [
      h("h3", {}, icon("server"), t("scene.title")),
      s.world.pods.length ? h("ul", { class: "plain" }, ...s.world.pods.map(pod)) : h("p", { class: "muted" }, t("scene.empty")),
      h("ul", { class: "plain" }, ...s.world.workloads.map(workload)),
      h("ul", { class: "plain" }, ...s.world.services.map((x) => h("li", {}, h("strong", {}, `svc/${x.name}`), ` ${t("scene.endpoints", { n: x.endpoints })}`))),
    ];
  });
}

function drawStage(s: State): void {
  if (!stage) return;
  if (inMission(s)) {
    const m = s.mission;
    const code = current(s)?.shift?.code;
    // A shift takes place in one of the six worlds, always the same for its code.
    const world = code ? 1 + ([...code].reduce((n, c) => n + c.charCodeAt(0), 0) % worlds.length) : (current(s)?.world ?? 1);
    const total = m.goals.length + m.hidden;
    listen(current(s)?.boss ? "boss" : { world, busy: s.mission.phase === "active" });
    stage.showArena(world, s.world.pods, m.budget === undefined || s.shift || m.coop ? null : { total, alive: total - m.checks.filter(Boolean).length }, coop.duo(s));
    return;
  }
  if (tab === "coop") {
    listen("camp");
    stage.showCamp(coop.camp(s));
    return;
  }
  const world = missions.find((x) => x.id === selected)?.world ?? 1;
  listen({ world, busy: false });
  const nodes: MapNode[] = missions.filter((m) => m.world === world).map((m) => ({ id: m.id, state: nodeState(s, m), boss: m.boss }));
  const owned = s.profile.collection;
  stage.showMap(world, nodes, selected, { hero: worn("hero", owned), pet: worn("pet", owned), bit: owns("sidecar-bit") });
}

function tickClock(): void {
  const timer = el.main.querySelector(".timer");
  const now = Date.now() + clockOffset;
  if (timer && state?.mission.startedAt) timer.textContent = clock((now - state.mission.startedAt) / 1000);
  for (const c of el.main.querySelectorAll<HTMLElement>(".countdown")) c.textContent = `${Math.max(0, Math.ceil((Number(c.dataset.until) - now) / 1000))} s`;
}

const focusMain = (): void => (el.main.querySelector<HTMLElement>("button.primary:not([disabled])") ?? el.main.querySelector<HTMLElement>("button:not([disabled])") ?? el.main).focus();

function render(): void {
  if (!state) return;
  const s = state;
  const m = current(s);
  const busy = inMission(s);
  app.className = busy ? "game mission" : "game";
  applySkin(s.profile.upgrades);
  drawHeader(s);
  drawAlert(s);
  drawToast(s);
  drawTabs(s);
  if (m && s.mission.phase === "active" && s.mission.coop) {
    coop.drawGame(el.main, s, m);
    tickClock();
  } else if (m && s.mission.phase === "active") drawActive(s, m);
  else if (m && s.mission.phase === "failed") drawFailed(s, m);
  else if (m && s.mission.phase === "completed" && s.mission.earned) {
    drawDebrief(s, m);
    collectReward();
  } else if (tab === "shop") drawShop(s);
  else if (tab === "collection") {
    const n = Object.keys(s.profile.collection).length;
    collection.draw(el.main, s, meter("collection.progress", Math.floor((n / Math.max(1, collectibles.length)) * 100), "budget"));
  } else if (tab === "codex") drawCodex();
  else if (tab === "coop") coop.draw(el.main, s);
  else if (tab === "oncall") onCall.draw(el.main, s);
  else if (tab === "trophies") drawTrophies(s);
  else drawMissions(s);
  drawHUD(s);
  drawDiff(s);
  drawScene(s);
  drawStage(s);
  region(el.terminalTitle, currentLang(), () => [h("strong", { id: "terminal-title" }, icon("terminal"), t("terminal.title")), h("span", { class: "muted" }, t("terminal.leave"))]);
  // One shell for each mission: an Alias Pack just bought works in the next.
  // In a game for two also another role, or a guest who comes back, needs another.
  const shell = !busy ? "" : s.mission.coop ? `${s.mission.coop.game} ${s.coop.room?.alone}` : "solo";
  const cut = s.coop.link?.status === "lost";
  if (terminal && busy && shell !== shellOf) {
    terminal.close();
    terminal = null;
  }
  if (busy && !terminal && !cut) {
    shellOf = shell;
    terminal = openTerminal(el.terminal, focusMain);
    terminal.focus();
  } else if (terminal && cut) {
    terminal.close();
    terminal = null;
  } else if (!busy && terminal) {
    terminal.close();
    terminal = null;
    focusMain();
  }
}

function onKey(e: KeyboardEvent): void {
  if (document.querySelector("dialog[open]")) return;
  if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey) return;
  if (e.key === "F6" && terminal) {
    e.preventDefault();
    terminal.focus();
    return;
  }
  if (!state || inMission(state) || tab !== "missions") return;
  const step = e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0;
  const next = missions[missions.findIndex((m) => m.id === selected) + step];
  if (step !== 0 && next) {
    e.preventDefault();
    choose(next.id);
  } else if (e.key === "Enter" && document.activeElement === document.body) {
    choose(selected);
  }
}

/** Goes to the first mission that is open, or stays on the last one. */
function selectNext(s: State): void {
  selected = (missions.find((m) => nodeState(s, m) === "open") ?? missions[missions.length - 1])?.id ?? "";
}

async function showGame(): Promise<void> {
  app.replaceChildren(
    el.header,
    el.spoken,
    el.stage,
    h("main", { class: "panel" }, el.alert, el.toast, el.tabs, el.main, el.hud, el.diff, el.scene),
    h("section", { class: "console", "aria-labelledby": "terminal-title" }, el.terminalTitle, el.terminal),
  );
  el.tabs.setAttribute("aria-label", t("tab.label"));
  applyMotion();
  document.addEventListener("keydown", onKey);
  setInterval(tickClock, 500);
  let phase = "";
  watchState(
    (s) => {
      noticeTrophies(state, s);
      noticeChanges(state, s);
      noticeReward(state, s);
      state = s;
      clockOffset = s.now - Date.now();
      const next = s.mission.phase;
      const before = phase;
      phase = next;
      if (selected === "") selectNext(s);
      // A room brings its page with it: after a game, and when the page opens.
      if (s.coop.side !== "" && next === "idle" && next !== before) tab = "coop";
      coop.dress(s);
      if (next !== before) actionError = false;
      // Whatever comes next starts with what the player has to read.
      if (next !== before) el.main.closest(".panel")?.scrollTo(0, 0);
      if (next === "idle" && next !== before) {
        onCall.load(); // it may have opened, or been solved
        coop.load();
      }
      refreshDiff(s);
      // Debriefs and locks change only when a mission is completed.
      if (next !== before && next === "completed") {
        void getMissions()
          .then((list) => {
            missions = list;
            if (!s.shift && !s.mission.coop) selectNext(s);
          })
          .finally(render);
        return;
      }
      render();
    },
    (up) => {
      if (connected !== up) {
        connected = up;
        render();
      }
    },
  );
  const { createStage } = await import("./stage");
  stage = await createStage(el.stage, choose);
  stage.setCalm(isCalm());
  render();
}

function showLogin(error?: Key): void {
  const input = h("input", { id: "token", type: "password", autocomplete: "off", required: true });
  const message = h("p", { class: "error", role: "alert" }, error ? t(error) : "");
  const submit = async (e: Event): Promise<void> => {
    e.preventDefault();
    try {
      if (await login(input.value.trim())) await boot();
      else message.textContent = t("login.wrong");
    } catch {
      message.textContent = t("error.network");
    }
  };
  app.className = "login";
  app.replaceChildren(
    h("main", {}, h(
      "form",
      { submit: (e) => void submit(e) },
      logo("big"),
      h("h1", {}, "KubeSouls"),
      h("p", { class: "muted" }, t("tagline")),
      h("label", { for: "token" }, t("login.label")),
      input,
      h("button", { class: "primary" }, icon("key"), t("login.button")),
      h("p", { class: "muted" }, t("login.help")),
      message,
    )),
  );
  input.focus();
}

async function boot(): Promise<void> {
  try {
    [missions, shop, trophies, collectibles] = await Promise.all([getMissions(), getShop(), getAchievements(), getCollectibles()]);
  } catch (e) {
    showLogin(e instanceof Unauthorized ? undefined : "error.network");
    return;
  }
  await showGame();
}

void boot();
