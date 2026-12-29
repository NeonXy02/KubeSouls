import { callShifts, getOnCall, openShift, removeShift } from "./api";
import { h, region, rich } from "./dom";
import { icon } from "./icons";
import { currentLang, type Key, pick, t } from "./i18n";
import type { Mission, OnCall, State } from "./types";

const LEVEL = "kubesouls.oncall.level";

/** The page of the On-Call Mode: the challenge of the day, new shifts and shared codes. */
export function createOnCall(start: (m: Mission) => void, render: () => void, stars: (n: number) => HTMLElement) {
  let data: OnCall | null = null;
  let level = Number(localStorage.getItem(LEVEL)) || 1;
  let code = "";
  let wrong = false;
  let copied = "";
  let notice: Key | "" = "";

  const load = (): void => {
    void getOnCall()
      .then((x) => {
        data = x;
        render();
      })
      .catch(() => undefined); // the page already says that the connection is lost
  };
  const show = (page: OnCall, text: Key | "" = ""): void => {
    data = page;
    wrong = false;
    notice = text;
    render();
  };
  const ask = (): void => {
    void callShifts(level)
      .then(show)
      .catch(() => undefined);
  };
  const open = (e: Event): void => {
    e.preventDefault();
    openShift(code)
      .then(show)
      .catch(() => {
        wrong = true;
        render();
      });
  };
  /** Makes room for a new shift, and moves the focus to it. */
  const remove = (m: Mission): void => {
    const at = data?.offers.findIndex((x) => x.id === m.id) ?? -1;
    removeShift(m.shift!.code)
      .then((page) => {
        show(page, at < 0 ? "oncall.tomorrow" : "oncall.removed");
        const next = page.offers[at]?.shift?.code;
        document.querySelector<HTMLElement>(`[data-focus="${next ? `start-${next}` : "offers"}"]`)?.focus();
      })
      .catch(load); // someone has already removed it in another tab
  };

  /** The code, with a button to share it. */
  const shareable = (c: string): HTMLElement =>
    h(
      "p",
      { class: "actions" },
      h("span", {}, `${t("oncall.code")}: `, h("code", {}, c)),
      h(
        "button",
        {
          "data-focus": `copy-${c}`,
          click: () => {
            void navigator.clipboard?.writeText(c).then(() => {
              copied = c;
              render();
            });
          },
        },
        icon(copied === c ? "check" : "copy"),
        t(copied === c ? "oncall.copied" : "oncall.copy"),
      ),
    );

  const card = (m: Mission, idle: boolean, extra: HTMLElement[] = []): HTMLElement => {
    const x = m.shift!;
    return h(
      "article",
      { class: "card" },
      ...extra,
      h("h3", {}, pick(m.title), " ", x.result ? stars(x.result.stars) : null),
      h("p", {}, rich(pick(m.briefing))),
      h("p", { class: "muted meta" }, icon("clock"), t("missions.meta", { min: m.estimatedMinutes, d: m.difficulty, m: m.reward })),
      h("p", { class: "muted" }, t("oncall.areas", { a: x.areas.map((a) => t(`area.${a}`)).join(", ") })),
      x.liars > 0 && h("p", { class: "muted" }, icon("warning-diamond"), t("oncall.liars", { n: x.liars })),
      shareable(x.code),
      (x.result?.stars ?? 0) < 3 && h("p", { class: "muted" }, icon("gift"), t("pack.promise")),
      h(
        "div",
        { class: "actions" },
        h("button", { class: "primary", "data-focus": `start-${x.code}`, disabled: !idle, click: () => start(m) }, icon(x.result ? "reload" : "play"), t(x.result ? "missions.replay" : "missions.start")),
        x.result && h("button", { "data-focus": `remove-${x.code}`, "aria-label": `${t("oncall.remove")}: ${pick(m.title)}, ${x.code}`, click: () => remove(m) }, icon("trash"), t("oncall.remove")),
      ),
    );
  };

  return {
    load,
    shareable,
    /** What the page shows, for the key of the region. */
    key: () => [copied],
    draw(el: HTMLElement, s: State): void {
      const idle = s.mission.phase === "idle";
      const vip = s.profile.upgrades.includes("priority-vip");
      region(el, ["oncall", currentLang(), data, level, notice, wrong, copied, idle, vip, s.profile.shifts], () => {
        if (!data) return [];
        if (!data.open) return [h("h2", {}, icon("siren"), t("oncall.title")), h("p", {}, t("oncall.text")), h("p", { class: "note" }, icon("lock"), t("oncall.locked"))];
        const now = data.levels.find((x) => x.difficulty === level) ?? data.levels[0]!;
        const input = h("input", { id: "code", "data-focus": "code", autocomplete: "off", spellcheck: "false", required: true });
        input.value = code;
        input.addEventListener("input", () => {
          code = input.value;
        });
        return [
          h("h2", {}, icon("siren"), t("oncall.title")),
          h("p", { class: "muted" }, t("oncall.text")),
          h("p", {}, t("oncall.solved", { n: s.profile.shifts })),
          h("p", { class: "ok", role: "status" }, notice ? t(notice) : ""),
          data.daily &&
            card(data.daily, idle, [h("div", { class: "eyebrow" }, icon("calendar"), `${t("oncall.daily")}, ${data.date ?? ""}`), h("p", { class: "muted" }, t("oncall.daily.text"))]),
          h("h3", {}, t("oncall.new")),
          h(
            "div",
            { class: "nodes", role: "group", "aria-label": t("oncall.difficulty") },
            ...data.levels.map((x) =>
              h(
                "button",
                {
                  "data-focus": `level-${x.difficulty}`,
                  "aria-pressed": x.difficulty === level ? "true" : "false",
                  "aria-label": `${t("oncall.difficulty")} ${x.difficulty}`,
                  click: () => {
                    level = x.difficulty;
                    localStorage.setItem(LEVEL, String(level));
                    render();
                  },
                },
                String(x.difficulty),
              ),
            ),
          ),
          h("p", { class: "muted" }, t("oncall.level", { ...now })),
          h("button", { class: "primary", "data-focus": "offers", disabled: !idle, click: ask }, icon("siren"), t(vip ? "oncall.offers" : "oncall.offer")),
          h(
            "form",
            { class: "actions", submit: open },
            h("label", { for: "code" }, t("oncall.code")),
            input,
            h("button", { "data-focus": "open-code" }, t("oncall.code.open")),
          ),
          h("p", { class: "error", role: "alert" }, wrong ? t("oncall.code.wrong") : ""),
          ...data.offers.map((m) => card(m, idle)),
        ];
      });
    },
  };
}
