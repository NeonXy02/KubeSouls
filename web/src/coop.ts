import { askCoop, getCoop, Refused, sendCoop } from "./api";
import type { Camp } from "./camp";
import { sprite, worn } from "./collectibles";
import { h, region, rich } from "./dom";
import { type Icon, icon, kenneySprite } from "./icons";
import { currentLang, type Key, pick, t } from "./i18n";
import type { Sound } from "./sound";
import { short } from "./symbols";
import type { Duo } from "./stage";
import type { Check, CollectibleId, CoopGame, CoopPage, Link, Look, Mission, Player, Role, Room, Say, Side, State, Task } from "./types";
import type { Fellow } from "./walker";

type Child = HTMLElement | false | null | undefined;

const LEVEL = "kubesouls.coop.level";
const roles: Role[] = ["dev", "platform"];
const roleIcon: Record<Role, Icon> = { dev: "code", platform: "sliders" };
const refusals = ["now", "name", "password", "address", "role", "fast", "link"] as const;

/** Parts of the page that the co-op mode uses too. */
interface Tools {
  render(): void;
  stars(n: number): HTMLElement;
  goalText(c: Check): string;
  budget(percent: number): HTMLElement;
  owns(id: string): boolean;
  shareable(code: string): HTMLElement;
}

const other = (side: Side): Side => (side === "host" ? "guest" : "host");
const playerOf = (r: Room, side: Side): Player | undefined => (side === "host" ? r.host : r.guest);
const rolesOf = (r: Room, side: Side): Role[] => {
  if (r.alone) return side === "host" ? roles : [];
  const role = playerOf(r, side)?.role;
  return role ? [role] : [];
};

export function badge(role: Role): HTMLElement {
  return h("span", { class: `role-badge ${role}` }, icon(roleIcon[role]), t(`coop.role.${role}`));
}

/** The co-op mode in the page: the door, the room, and what a game for two adds to a mission. */
export function createCoop(tools: Tools) {
  let page: CoopPage | null = null;
  let level = Number(localStorage.getItem(LEVEL)) || 1;
  /** What the player is typing. Drawing the page again must not lose it. */
  const typed = { name: "", address: "", password: "", code: "" };
  let filled = false;
  let error: Key | "" = "";
  /** The last request: a refusal shows up next to its button. */
  let asked = "";
  let removing = "";
  let copied = false;
  let sentLook = "";

  const load = (): void => {
    void getCoop()
      .then((x) => {
        page = x;
        tools.render();
      })
      .catch(() => undefined); // the page already says that the connection is lost
  };

  const refused = (e: unknown): void => {
    const code = e instanceof Refused ? e.message : "";
    error = (refusals as readonly string[]).includes(code) ? (`coop.error.${code}` as Key) : "error.action";
    tools.render();
  };
  const send = (path: string, body: Record<string, unknown> = {}): void => {
    error = "";
    asked = path;
    sendCoop(path, body).then(tools.render, refused);
  };
  const act = (what: string, arg = ""): void => send("do", { do: what, arg });

  const myLook = (s: State): Look => ({ hero: worn("hero", s.profile.collection), pet: worn("pet", s.profile.collection), bit: tools.owns("sidecar-bit") });
  const me = (s: State): Side => (s.coop.side === "guest" ? "guest" : "host");

  const field = (name: keyof typeof typed, label: Key, props: Record<string, string | boolean> = {}): HTMLElement => {
    const input = h("input", { id: `coop-${name}`, "data-focus": `coop-${name}`, autocomplete: "off", spellcheck: "false", autocapitalize: "none", required: true, ...props });
    input.value = typed[name];
    input.addEventListener("input", () => {
      typed[name] = input.value;
    });
    return h("div", { class: "field" }, h("label", { for: `coop-${name}` }, t(label)), input);
  };
  const problem = (): HTMLElement => h("p", { class: "error", role: "alert" }, error ? t(error) : "");

  const face = (p: Player, side: Side): HTMLElement =>
    h("span", { class: "face", "aria-hidden": "true" }, p.look.hero ? sprite(p.look.hero as CollectibleId) : kenneySprite(side === "host" ? "hero" : "friend"));

  /** Both players, side by side. */
  const party = (s: State, r: Room, lobby: boolean): HTMLElement =>
    h(
      "ul",
      { class: "plain party" },
      ...(["host", "guest"] as const).map((side) => {
        const p = playerOf(r, side);
        if (!p || (side === "guest" && r.alone)) return lobby ? h("li", { class: "seat empty" }, h("span", { class: "face", "aria-hidden": "true" }, "?"), h("div", {}, h("strong", {}, t("coop.is.coming")))) : null;
        const status: Key | "" = !p.online ? "coop.is.away" : lobby ? (p.ready ? "coop.is.ready" : "coop.is.unready") : "";
        return h(
          "li",
          { class: `seat ${rolesOf(r, side)[0] ?? ""} ${p.ready ? "ready" : ""} ${p.online ? "" : "away"}` },
          face(p, side),
          h(
            "div",
            {},
            h("strong", {}, side === me(s) ? t("coop.you", { name: p.name }) : p.name),
            h("div", { class: "badges" }, ...(rolesOf(r, side).length ? rolesOf(r, side).map(badge) : [h("span", { class: "muted" }, t("coop.role.none"))])),
            status ? h("span", { class: p.online && p.ready ? "ok" : "muted" }, icon(!p.online ? "plug" : p.ready ? "check" : "hourglass"), t(status)) : null,
          ),
        );
      }).filter((x): x is HTMLLIElement => x !== null),
    );

  const length = (m: Mission): string => t(m.coop!.phases === 1 ? "coop.meta.one" : "coop.meta", { phases: m.coop!.phases, min: m.estimatedMinutes, d: m.difficulty });
  const incidentMeta = (m: Mission): HTMLElement =>
    h("p", { class: "muted meta" }, icon("clock"), length(m));

  // ---------------------------------------------------------------- the door

  const failure = (l: Link): HTMLElement => {
    const vars = { address: l.address, name: l.name, host: l.hostVersion ?? "?", mine: l.myVersion ?? "?", n: l.retry ?? 0 };
    const key = l.error === "version" ? (`coop.fail.version.${l.update ?? "guest"}` as const) : (`coop.fail.${l.error ?? "unreachable"}` as const);
    return h("p", { class: "note bad", role: "alert" }, icon("warning-diamond"), rich(t(key, vars)));
  };

  /** What happens between "join" and the room. */
  const door = (l: Link): Child[] => {
    const cancel = (label: Key): HTMLElement => h("button", { "data-focus": "link-cancel", click: () => send("leave") }, icon("close"), t(label));
    if (l.status === "confirm" || l.status === "changed") {
      const changed = l.status === "changed";
      return [
        h(
          "article",
          { class: `card hero ${changed ? "boss" : ""}` },
          h("h3", {}, icon(changed ? "warning-diamond" : "shield"), t(changed ? "coop.link.changed" : "coop.link.confirm", { address: l.address })),
          h("p", { class: "secret" }, l.code ?? ""),
          h("p", {}, t(changed ? "coop.link.changed.text" : "coop.link.confirm.text", { host: l.oldHost ?? "?" })),
          h("div", { class: "actions" }, h("button", { class: "primary", "data-focus": "link-same", click: () => send("confirm") }, icon("check"), t("coop.link.same")), cancel("coop.link.different")),
        ),
      ];
    }
    const key = l.status === "waiting" ? "coop.link.waiting" : l.status === "lost" ? "coop.link.lost" : "coop.link.checking";
    return [h("article", { class: "card hero", role: "status" }, h("h3", {}, icon("hourglass", "turning"), t(key, { address: l.address })), l.code && l.status === "waiting" && h("p", { class: "secret" }, l.code), cancel("coop.link.cancel"))];
  };

  const outside = (s: State): Child[] => {
    const c = s.coop;
    if (c.link && c.link.status !== "failed") return [h("h2", {}, icon("users"), t("coop.title")), ...door(c.link)];
    const idle = s.mission.phase === "idle";
    const open = (e: Event): void => {
      e.preventDefault();
      send("open", { name: typed.name.trim(), look: myLook(s), incident: page?.incidents[0]?.id ?? "" });
    };
    const join = (e: Event): void => {
      e.preventDefault();
      send("join", { name: typed.name.trim(), address: typed.address.trim(), password: typed.password, look: myLook(s) });
    };
    return [
      h("h2", {}, icon("users"), t("coop.title")),
      h("p", { class: "muted" }, t("coop.text")),
      field("name", "coop.name", { maxlength: "16", "aria-describedby": "coop-name-help" }),
      h("p", { class: "muted small", id: "coop-name-help" }, t("coop.name.help")),
      h(
        "form",
        { class: "card hero", submit: open },
        h("h3", {}, icon("fire"), t("coop.host.title")),
        h("p", {}, t("coop.host.text")),
        doorNote(s),
        asked === "open" && problem(),
        h("button", { class: "primary", "data-focus": "coop-open", disabled: !idle }, icon("fire"), t("coop.host.open")),
      ),
      h(
        "form",
        { class: "card", submit: join },
        h("h3", {}, icon("door-closed"), t("coop.join.title")),
        h("p", { class: "muted" }, t("coop.join.text")),
        field("address", "coop.address", { placeholder: "192.168.1.20", inputmode: "url" }),
        field("password", "coop.password", { type: "password", minlength: "8", maxlength: "128", autocomplete: "off", "aria-describedby": "coop-password-help" }),
        h("p", { class: "muted small", id: "coop-password-help" }, t("coop.password.help")),
        c.link && failure(c.link),
        asked !== "open" && problem(),
        h("button", { class: "primary", "data-focus": "coop-join", disabled: !idle }, icon("login"), t("coop.join.button")),
      ),
      ...accounts(s),
      page !== null && h("h3", {}, icon("siren"), t("coop.incidents")),
      ...(page?.incidents ?? []).map((m) => h("details", { class: "card" }, h("summary", {}, pick(m.title), " ", m.coop?.result ? tools.stars(m.coop.result.stars) : null), h("p", {}, rich(pick(m.briefing))), incidentMeta(m))),
    ];
  };

  const doorNote = (s: State): HTMLElement =>
    s.coop.host.forward
      ? h("p", { class: "ok" }, icon("check"), t("coop.door.open", { address: s.coop.host.lan ?? "" }))
      : h("p", { class: "note" }, icon("plug"), rich(t("coop.door.closed")));

  /** The friends that the game of the host knows. */
  const accounts = (s: State): Child[] => {
    const list = s.coop.host.players;
    if (list.length === 0) return [];
    return [
      h("h3", {}, icon("key"), t("coop.players")),
      h("p", { class: "muted small" }, t("coop.players.text")),
      h(
        "ul",
        { class: "plain accounts" },
        ...list.map((p) => {
          const sure = removing === p.name;
          return h(
            "li",
            {},
            h("strong", {}, p.name),
            h(
              "button",
              {
                "data-focus": `remove-${p.name}`,
                "aria-label": t(sure ? "coop.players.sure" : "coop.players.remove", { name: p.name }) + (sure ? "" : `: ${p.name}`),
                click: () => {
                  if (sure) send("remove", { name: p.name });
                  removing = sure ? "" : p.name;
                  tools.render();
                },
              },
              icon("trash"),
              t(sure ? "coop.players.sure" : "coop.players.remove", { name: p.name }),
            ),
          );
        }),
      ),
    ];
  };

  // ---------------------------------------------------------------- the room

  const invite = (s: State, r: Room): Child[] => {
    const { knock, lan, code, forward } = s.coop.host;
    if (knock) {
      return [
        h(
          "article",
          { class: "card hero knock", role: "alert" },
          h("h3", {}, icon("door-closed"), t("coop.knock", { name: knock })),
          h("p", {}, rich(t("coop.knock.text", { code: `\`${code}\`` }))),
          h(
            "div",
            { class: "actions" },
            h("button", { class: "primary", "data-focus": "knock-yes", click: () => send("answer", { yes: true }) }, icon("check"), t("coop.knock.yes")),
            h("button", { "data-focus": "knock-no", click: () => send("answer", { yes: false }) }, icon("close"), t("coop.knock.no")),
          ),
        ),
      ];
    }
    if (r.guest?.online) return [];
    if (!forward || !lan) return [doorNote(s)];
    return [
      h(
        "article",
        { class: "card hero" },
        h("h3", {}, icon("user-plus"), t("coop.invite")),
        h("p", {}, t("coop.invite.text")),
        h("p", { class: "secret" }, lan),
        h(
          "div",
          { class: "actions" },
          h(
            "button",
            {
              "data-focus": "copy-address",
              click: () =>
                void navigator.clipboard?.writeText(lan).then(() => {
                  copied = true;
                  tools.render();
                }),
            },
            icon(copied ? "check" : "copy"),
            t(copied ? "oncall.copied" : "coop.invite.copy"),
          ),
        ),
        h("p", { class: "muted" }, `${t("coop.invite.code")}: `, h("code", {}, code)),
      ),
    ];
  };

  const chooseRole = (s: State, r: Room): Child[] => [
    h("h3", {}, icon("users"), t("coop.roles")),
    h(
      "div",
      { class: "roles", role: "group", "aria-label": t("coop.roles") },
      ...roles.map((role) => {
        const owner = (["host", "guest"] as const).find((side) => playerOf(r, side)?.role === role);
        const p = owner && playerOf(r, owner);
        const mine = owner === me(s);
        return h(
          "button",
          { class: `role ${role}`, "data-focus": `role-${role}`, "aria-pressed": mine ? "true" : "false", click: () => act("role", role) },
          h("span", { class: "role-name" }, icon(roleIcon[role]), h("strong", {}, t(`coop.role.${role}`))),
          h("span", { class: "small" }, t(`coop.role.${role}.text`)),
          h("span", { class: "owner" }, p ? (mine ? t("coop.you", { name: p.name }) : p.name) : t("coop.role.free")),
        );
      }),
    ),
    h("p", { class: "muted small" }, t("coop.role.read")),
  ];

  const pickShift = (body: { code?: string; difficulty?: number }): void => {
    error = "";
    askCoop<Mission>("shift", body).then(
      (m) => act("incident", m.id),
      () => {
        error = body.code ? "oncall.code.wrong" : "error.action";
        tools.render();
      },
    );
  };

  const chooseIncident = (s: State, r: Room): Child[] => {
    const now = s.coop.incident;
    const chosen = now && h(
      "article",
      { class: "card hero" },
      now.shift && h("div", { class: "eyebrow" }, `${t("coop.shift.title")}, ${now.shift.code}`),
      h("h2", {}, pick(now.title), " ", now.coop?.result ? tools.stars(now.coop.result.stars) : null),
      h("p", {}, rich(pick(now.briefing))),
      incidentMeta(now),
      h("p", {}, icon("flag"), h("strong", {}, `${t("coop.goal")}: `), rich(pick(now.coop!.goal))),
      now.shift && tools.shareable(now.shift.code),
      (now.coop?.result?.stars ?? 0) < 3 && h("p", { class: "muted" }, icon("gift"), t("pack.promise")),
    );
    if (me(s) === "guest") return [chosen, h("p", { class: "muted" }, t("coop.incidents.host", { name: r.host.name }))];
    const at = page?.levels.find((x) => x.difficulty === level) ?? page?.levels[0];
    return [
      chosen,
      h("h3", {}, icon("siren"), t("coop.incidents.pick")),
      h(
        "div",
        { class: "incidents", role: "group", "aria-label": t("coop.incidents.pick") },
        ...(page?.incidents ?? []).map((m) =>
          h(
            "button",
            { "data-focus": `incident-${m.id}`, "aria-pressed": m.id === r.incident ? "true" : "false", click: () => act("incident", m.id) },
            icon(m.coop?.result ? "check" : "target"),
            h("span", {}, h("strong", {}, pick(m.title)), h("span", { class: "small" }, length(m))),
            m.coop?.result ? tools.stars(m.coop.result.stars) : null,
          ),
        ),
      ),
      at &&
        h(
          "details",
          { class: "card", ...(now?.shift ? { open: true } : {}) },
          h("summary", {}, t("coop.shift.title")),
          h("p", { class: "muted" }, t("coop.shift.text")),
          h(
            "div",
            { class: "nodes", role: "group", "aria-label": t("oncall.difficulty") },
            ...page!.levels.map((x) =>
              h(
                "button",
                {
                  "data-focus": `coop-level-${x.difficulty}`,
                  "aria-pressed": x.difficulty === at.difficulty ? "true" : "false",
                  "aria-label": `${t("oncall.difficulty")} ${x.difficulty}`,
                  click: () => {
                    level = x.difficulty;
                    localStorage.setItem(LEVEL, String(level));
                    tools.render();
                  },
                },
                String(x.difficulty),
              ),
            ),
          ),
          h("p", { class: "muted" }, t("coop.shift.level", { ...at })),
          h("button", { "data-focus": "coop-shift", click: () => pickShift({ difficulty: at.difficulty }) }, icon("siren"), t("coop.shift.new")),
          h(
            "form",
            {
              class: "actions",
              submit: (e: Event) => {
                e.preventDefault();
                pickShift({ code: typed.code.trim() });
              },
            },
            field("code", "oncall.code", { placeholder: "S11-000000-2P" }),
            h("button", { "data-focus": "coop-code-open" }, t("oncall.code.open")),
          ),
        ),
    ];
  };

  const lobby = (s: State, r: Room): Child[] => {
    const mine = playerOf(r, me(s));
    const missing: Key | "" = !r.guest?.online ? "coop.need.friend" : !r.host.role || !r.guest.role ? "coop.need.roles" : "";
    const idle = s.mission.phase === "idle";
    return [
      h("h2", {}, icon("fire"), t("coop.room", { name: r.host.name })),
      s.coop.link?.status === "lost" && h("p", { class: "note bad" }, icon("plug"), t("coop.link.lost")),
      party(s, r, true),
      ...(me(s) === "host" ? invite(s, r) : []),
      problem(),
      ...chooseRole(s, r),
      ...chooseIncident(s, r),
      h(
        "div",
        { class: "ready-bar" },
        h("button", { class: mine?.ready ? "" : "primary", "data-focus": "ready", "aria-pressed": mine?.ready ? "true" : "false", disabled: missing !== "" || !idle, click: () => act("ready", mine?.ready ? "no" : "yes") }, icon(mine?.ready ? "undo" : "sword"), t(mine?.ready ? "coop.unready" : "coop.ready")),
        h("p", { class: "muted small", role: "status" }, t(missing || "coop.need.ready")),
      ),
      ...(me(s) === "host" ? accounts(s) : []),
      h("div", { class: "actions" }, h("button", { "data-focus": "room-leave", click: () => send(me(s) === "host" ? "close" : "leave") }, icon("logout"), t(me(s) === "host" ? "coop.close" : "coop.leave"))),
    ];
  };

  // ---------------------------------------------------------------- the game

  const goals = (list: Check[], checks: boolean[]): HTMLElement =>
    h(
      "ul",
      { class: "plain" },
      ...list.map((c, i) => {
        const ok = checks[i] ?? false;
        return h("li", { class: ok ? "ok" : "" }, icon(ok ? "check" : "circle"), `${tools.goalText(c)} (${t(ok ? "mission.goal.done" : "mission.goal.todo")})`);
      }),
    );

  const taskCard = (x: Task, mine: boolean, alone: boolean): HTMLElement =>
    h(
      "article",
      { class: `card task ${x.role} ${x.done ? "finished" : ""} ${mine ? "mine" : ""}` },
      h("h3", {}, icon(x.done ? "check" : "target"), rich(pick(x.title))),
      alone && badge(x.role),
      goals(x.goals, x.checks),
      x.hints.length > 0 && h("ol", { class: "hints" }, ...x.hints.map((hint) => h("li", {}, rich(pick(hint))))),
      mine &&
        !x.done &&
        x.hints.length < x.hintCount &&
        h("button", { "data-focus": `hint-${x.id}`, click: () => act("hint", x.id) }, icon("lightbulb"), t("mission.hint.button", { n: x.hints.length + 1, total: x.hintCount })),
    );

  const phases = (g: CoopGame): HTMLElement =>
    h(
      "ol",
      { class: "plain phases" },
      ...Array.from({ length: g.total }, (_, i) => {
        const title = g.phases[i];
        const st = i + 1 < g.phase ? "past" : i + 1 === g.phase ? "now" : "next";
        return h("li", { class: st, "aria-current": st === "now" ? "step" : false }, h("span", { class: "step" }, st === "past" ? icon("check") : String(i + 1)), h("span", {}, title ? pick(title) : t("coop.phase.next")));
      }),
    );

  const text = (x: Say, name = (pod: string) => pod): string => (x.kind === "look" ? t("coop.say.look", { pod: name(x.pod ?? "") }) : t(`coop.say.${x.kind}`));

  /** The guest is missing: what it means, and what the host can do. */
  const missing = (s: State, r: Room): Child[] => {
    if (s.coop.link?.status === "lost") return [h("p", { class: "note bad", role: "alert" }, icon("plug"), t("coop.link.lost"))];
    if (r.alone) return [h("p", { class: "note" }, icon("users"), t("coop.alone.now"))];
    if (!r.lostAt || r.guest?.online) return [];
    const name = r.guest?.name ?? "?";
    if (!r.asking) return [h("p", { class: "note bad", role: "alert" }, icon("plug"), h("strong", {}, `${t("coop.lost", { name })}. `), `${t("coop.lost.text")} `, h("strong", { class: "countdown", "data-until": String(r.lostAt + 60_000) }))];
    return [
      h(
        "article",
        { class: "card hero boss", role: "alert" },
        h("h3", {}, icon("plug"), t("coop.asking", { name })),
        h("p", {}, t("coop.asking.text")),
        h(
          "div",
          { class: "actions" },
          h("button", { class: "primary", "data-focus": "coop-wait", click: () => act("wait") }, icon("hourglass"), t("coop.wait")),
          h("button", { "data-focus": "coop-alone", click: () => act("alone") }, icon("sword"), t("coop.alone")),
          h("button", { "data-focus": "coop-end", click: () => act("stop") }, icon("logout"), t("coop.end")),
        ),
      ),
    ];
  };

  const game = (s: State, m: Mission, r: Room, g: CoopGame): Child[] => {
    const side = me(s);
    const mine = rolesOf(r, side);
    const friend = playerOf(r, other(side));
    const yours = g.tasks.filter((x) => mine.includes(x.role));
    const theirs = g.tasks.filter((x) => !mine.includes(x.role));
    const last = g.phase === g.total;
    return [
      h("div", { class: "eyebrow" }, `${t("tab.coop")}, ${m.shift ? m.shift.code : t("coop.phase", { n: g.phase, total: g.total })}`),
      h("h2", {}, pick(m.title)),
      party(s, r, false),
      ...missing(s, r),
      problem(),
      g.total > 1 && phases(g),
      last && s.mission.budget !== undefined && h("div", { class: "meters" }, tools.budget(s.mission.budget)),
      g.stableSince !== undefined && last && h("p", { class: "reward stable" }, icon("fire"), `${t("coop.stable")} `, h("strong", { class: "countdown", "data-until": String(g.stableSince + g.stableFor * 1000) })),
      yours.length > 0 && h("h3", { class: "whose" }, icon("sword"), t("coop.yours")),
      ...yours.map((x) => taskCard(x, true, r.alone)),
      theirs.length > 0 && h("h3", { class: "whose" }, icon("users"), t("coop.theirs", { name: friend?.name ?? "?" })),
      ...theirs.map((x) => taskCard(x, false, false)),
      h("h3", { class: "whose" }, icon("flag"), t("coop.together")),
      h(
        "article",
        { class: "card task together" },
        h("h3", {}, rich(pick(g.goal.title))),
        g.goal.goals.length > 0 ? goals(g.goal.goals, g.goal.checks) : h("p", { class: "muted" }, t("coop.together.later")),
        last && g.stableFor > 5 && h("p", { class: "muted small" }, t("coop.stable.rule", { n: g.stableFor })),
        !last && s.mission.budget !== undefined && h("p", { class: "muted small" }, t("coop.budget.last")),
      ),
      h("p", { class: "muted small" }, rich(pick(m.briefing))),
      h("p", {}, icon("clock"), `${t("mission.time")}: `, g.held ? h("strong", {}, t("coop.time.held")) : h("strong", { class: "timer" }), ` / ${m.estimatedMinutes}:00`),
      !r.alone && h("h3", {}, icon("message"), t("coop.say")),
      !r.alone &&
        h(
          "div",
          { class: "actions" },
          h("button", { "data-focus": "say-turn", click: () => act("say", "turn") }, icon("arrow-right"), t("coop.say.turn")),
          h("button", { "data-focus": "say-done", click: () => act("say", "done") }, icon("check"), t("coop.say.done")),
        ),
      r.said.length > 0 && h("ul", { class: "plain said" }, ...r.said.slice(-3).map((x) => h("li", { class: rolesOf(r, x.from)[0] ?? "" }, h("strong", {}, `${playerOf(r, x.from)?.name ?? "?"}: `), text(x)))),
      h("p", { class: "muted small" }, icon("lightbulb"), g.hints ? t("coop.hint.team", { n: g.hints }) : t("coop.hint.warning")),
      h("p", { class: "muted small" }, t(side === "host" ? "coop.restart.text" : "coop.host.rules")),
      h(
        "div",
        { class: "actions" },
        ...(side === "host"
          ? [h("button", { "data-focus": "restart", click: () => act("restart") }, icon("reload"), t("mission.restart")), h("button", { "data-focus": "stop", click: () => act("stop") }, icon("logout"), t("coop.end"))]
          : [h("button", { "data-focus": "stop", click: () => send("leave") }, icon("logout"), t("coop.leave"))]),
      ),
    ];
  };

  /** The button that ends a game, for each side. */
  const back = (s: State, r: Room): Child[] =>
    me(s) === "host"
      ? [h("div", { class: "actions" }, h("button", { class: "primary", "data-focus": "leave", click: () => act("stop") }, icon("fire"), t("coop.back")))]
      : [h("p", { class: "note", role: "status" }, icon("fire"), t("coop.back.wait", { name: r.host.name })), h("div", { class: "actions" }, h("button", { "data-focus": "leave", click: () => send("leave") }, icon("logout"), t("coop.leave")))];

  const fellow = (s: State, r: Room, side: Side): Fellow | null => {
    const p = playerOf(r, side);
    if (!p) return null;
    const said = r.said.filter((x) => x.from === side).at(-1);
    return {
      side, name: p.name, look: p.look, roles: rolesOf(r, side), ready: p.ready && !r.playing,
      here: p.online && !(side === "host" && s.coop.link?.status === "lost"),
      ...(said ? { said: { id: said.id, text: text(said, short), ...(said.pod ? { pod: said.pod } : {}) } } : {}),
    };
  };

  return {
    load,
    back,
    act,
    me,
    party,
    /** Tells the friend that the player has changed clothes. */
    dress(s: State): void {
      const r = s.coop.room;
      const mine = r && playerOf(r, me(s));
      if (!mine || s.coop.link?.status === "lost") return;
      const look = JSON.stringify(myLook(s));
      if (look === JSON.stringify({ hero: mine.look.hero, pet: mine.look.pet, bit: mine.look.bit }) || look === sentLook) return;
      sentLook = look;
      sendCoop("do", { do: "look", arg: look }).catch(() => {
        sentLook = "";
      });
    },
    draw(el: HTMLElement, s: State): void {
      const c = s.coop;
      if (!filled) {
        filled = true;
        [typed.name, typed.address] = [c.name, c.address];
      }
      if (c.link?.status === "joined") typed.password = "";
      region(el, ["coop", currentLang(), c, page, level, error, asked, removing, copied, s.mission.phase, s.profile.collection], () => (c.room ? lobby(s, c.room) : outside(s)).filter((x): x is HTMLElement => Boolean(x)));
    },
    drawGame(el: HTMLElement, s: State, m: Mission): void {
      const [r, g] = [s.coop.room, s.mission.coop];
      if (!r || !g) return;
      region(el, ["duo", currentLang(), m.id, r, g, s.mission.budget, s.coop.link, s.coop.side, error], () => game(s, m, r, g).filter((x): x is HTMLElement => Boolean(x)));
    },
    /** The camp, as the stage shows it outside a game. */
    camp(s: State): Camp {
      const { room, link, side, host } = s.coop;
      const title = s.coop.incident && room ? pick(s.coop.incident.title) : "KubeSouls Co-op";
      if (room) return { host: fellow(s, room, "host"), guest: fellow(s, room, "guest"), knocking: (side === "host" && host.knock) || "", sign: title };
      const alone: Fellow = { side: link && link.status !== "failed" ? "guest" : "host", name: s.coop.name || typed.name || "...", look: myLook(s), roles: [], ready: false, here: true };
      return { host: alone.side === "host" ? alone : null, guest: null, knocking: alone.side === "guest" ? alone.name : "", sign: title };
    },
    duo(s: State): Duo | undefined {
      const [r, g] = [s.coop.room, s.mission.coop];
      if (!r || !g) return undefined;
      const title = g.phases[g.phase - 1];
      return {
        host: fellow(s, r, "host")!,
        guest: r.alone ? null : fellow(s, r, "guest"),
        game: g.game,
        phase: g.phase,
        banner: title ? t("coop.banner", { n: g.phase, title: pick(title) }) : "",
        tasks: g.tasks.map((x) => ({ id: x.id, role: x.role, done: x.done })),
        won: s.mission.phase === "completed",
        victory: t("coop.won"),
      };
    },
    /** What has just happened between the two, as a sound and a sentence. */
    news(a: State, b: State): { sound: Sound; text: string } | null {
      const [x, y] = [a.coop.room, b.coop.room];
      if (!a.coop.host.knock && b.coop.host.knock) return { sound: "knock", text: t("coop.knock", { name: b.coop.host.knock }) };
      if (!y) return x ? { sound: "bad", text: "" } : null;
      const friend = playerOf(y, other(me(b)));
      const was = x && playerOf(x, other(me(b)));
      if (!x) return b.coop.side === "guest" ? { sound: "join", text: t("coop.room", { name: y.host.name }) } : null;
      if (friend?.online && !was?.online) return { sound: "join", text: t(was ? "coop.heard.back" : "coop.heard.join", { name: friend.name }) };
      if (was && !friend) return { sound: "bad", text: t("coop.heard.gone", { name: was.name }) };
      if (was?.online && friend && !friend.online) return { sound: "bad", text: t("coop.lost", { name: friend.name }) };
      const [g, k] = [a.mission.coop, b.mission.coop];
      if (g && k && g.game === k.game && a.mission.phase === "active" && b.mission.phase === "active") {
        if (k.phase > g.phase) return { sound: "phase", text: t("coop.heard.phase", { n: k.phase, title: pick(k.phases[k.phase - 1]!) }) };
        const done = k.tasks.find((n) => n.done && g.tasks.some((o) => o.id === n.id && !o.done));
        if (done) {
          const who = (["host", "guest"] as const).find((side) => rolesOf(y, side).includes(done.role));
          return { sound: "hand", text: t("coop.heard.task", { name: (who && playerOf(y, who)?.name) ?? "?", title: pick(done.title) }) };
        }
      }
      const said = y.said.at(-1);
      if (said && said.id !== x.said.at(-1)?.id) return { sound: "message", text: t("coop.said", { name: playerOf(y, said.from)?.name ?? "?", text: text(said) }) };
      if (friend?.ready && !was?.ready) return { sound: "good", text: t("coop.heard.ready", { name: friend.name }) };
      return null;
    },
  };
}
