import * as Phaser from "phaser";
import collectiblesURL from "./assets/collectibles.png";
import dungeonURL from "./assets/tiny-dungeon.png";
import townURL from "./assets/tiny-town.png";
import { type Camp, CampScene } from "./camp";
import { frame } from "./collectibles";
import { footsteps } from "./sound";
import { short, symbols } from "./symbols";
import { calm, COLS, dungeon, FONT, type Place, ROWS, setCalm, type Sheet, TILE, TileScene, town } from "./tiles";
import type { CollectibleId, Pod, PodState, Role } from "./types";
import { type Fellow, Fire, handOver, roleColor, Walker } from "./walker";
import { worlds } from "./worlds";

// The canvas only shows the game. Everything in it is also in the page as
// text and buttons, so it stays hidden from assistive technology.

const cast = [86, 88, 98, 99, 100, 111, 112, 84, 87, 96, 97];
/** Slime, cyclops, spider, ghost, crab and mimic: one boss for each world. */
const bosses = [108, 109, 122, 121, 110, 92];

interface Look {
  /** Picks a tile of the ground. n is a number from 0 to 10, scattered but fixed. */
  ground(n: number): [Sheet, number];
  road: "dirt" | "sand";
  decorate(s: TileScene): void;
  /** Tints for the walls and the floor of the arena. */
  wall: number;
  floor: number;
}

const meadow = (n: number): [Sheet, number] => ["town", n === 0 ? town.flowers : n < 4 ? town.tuft : town.grass];
const crypt = (n: number): [Sheet, number] => ["dungeon", n === 0 ? dungeon.rubble : n === 1 ? dungeon.bones : dungeon.dark];

function house(s: TileScene, col: number, roof: number[], low: number[], wall: number[]): void {
  [roof, low, wall].forEach((tiles, r) => tiles.forEach((f, i) => s.tile("town", f, col + i, 2 + r)));
}

function trees(s: TileScene, top: number, base: number, at: readonly Place[]): void {
  for (const [c, r] of at) {
    s.tile("town", top, c, r);
    s.tile("town", base, c, r + 1);
  }
}

function put(s: TileScene, sheet: Sheet, frame: number, at: readonly Place[]): void {
  for (const [c, r] of at) s.tile(sheet, frame, c, r);
}

/** A row of wall along the top, with a few special tiles in it. */
function rampart(s: TileScene, special: number, every: number): void {
  for (let c = 0; c < COLS; c++) {
    s.tile("dungeon", dungeon.wall, c, 2);
    s.tile("dungeon", c % every === 2 ? special : dungeon.wall, c, 3);
  }
}

const looks: Look[] = [
  {
    ground: meadow, road: "dirt", wall: 0xffffff, floor: 0xffffff,
    decorate(s) {
      for (const c of [2, 9]) house(s, c, town.redRoof, town.redRoofLow, town.brickWall);
      trees(s, town.tree, town.treeBase, [[6, 3], [7, 2], [13, 3], [14, 2], [0, 2], [0, 9], [4, 9], [11, 8], [15, 9]]);
      put(s, "town", town.bush, [[7, 9], [18, 9], [16, 2]]);
      put(s, "town", town.mushrooms, [[10, 9]]);
    },
  },
  {
    // Every house is a copy of the same house.
    ground: (n) => ["town", n < 3 ? town.cobble : town.grass], road: "dirt", wall: 0xffd9c2, floor: 0xffe9d6,
    decorate(s) {
      for (const c of [0, 4, 8, 12, 16]) house(s, c, town.blueRoof, town.blueRoofLow, town.stoneWall);
      trees(s, town.autumn, town.autumnBase, [[3, 3], [7, 3], [11, 3], [15, 3], [1, 9], [9, 9], [17, 9]]);
    },
  },
  {
    ground: meadow, road: "dirt", wall: 0xb7e3ff, floor: 0xd6f1ff,
    decorate(s) {
      for (const c of [3, 10, 17]) {
        s.water(c, 2, 2, 4);
        s.water(c, 8, 2, 3);
        town.fence.slice(0, 2).forEach((f, i) => s.tile("town", f, c + i, 5));
      }
      put(s, "town", town.well, [[7, 3]]);
      put(s, "town", town.wellLow, [[7, 4]]);
      trees(s, town.tree, town.treeBase, [[1, 3], [8, 9], [13, 2], [15, 9]]);
      put(s, "town", town.bush, [[6, 9], [13, 9], [0, 9]]);
    },
  },
  {
    ground: crypt, road: "sand", wall: 0xc9b8ff, floor: 0xd9c9f0,
    decorate(s) {
      rampart(s, dungeon.door, 7);
      put(s, "dungeon", dungeon.cross, [[1, 5], [6, 4], [11, 5], [4, 9], [14, 9]]);
      put(s, "dungeon", dungeon.grave, [[4, 5], [9, 4], [14, 4], [18, 5], [8, 9], [17, 9]]);
    },
  },
  {
    ground: crypt, road: "sand", wall: 0xffb8b8, floor: 0xe8c3b0,
    decorate(s) {
      rampart(s, dungeon.bars, 3);
      for (const c of [2, 8, 14]) dungeon.fence.forEach((f, i) => s.tile("dungeon", f, c + i, 9));
      put(s, "dungeon", dungeon.barrel, [[6, 5], [12, 5]]);
      put(s, "dungeon", dungeon.chest, [[18, 5]]);
    },
  },
  {
    ground: () => ["town", town.stone], road: "sand", wall: 0xffe08a, floor: 0xfff2cc,
    decorate(s) {
      for (let c = 0; c < COLS; c++) s.tile("town", town.brick, c, 3);
      rampart(s, dungeon.banner, 4);
      for (const c of [0, 8, 16]) {
        [town.keepTop, town.keep, town.keepLow].forEach((tiles, r) => tiles.forEach((f, i) => s.tile("town", f, c + i, 2 + r)));
      }
      town.gate.forEach((f, i) => s.tile("town", f, 8 + i, 4));
      put(s, "dungeon", dungeon.cross, [[3, 9], [16, 9]]);
    },
  },
];

const look = (world: number): Look => looks[world - 1] ?? looks[0]!;

export type NodeState = "done" | "open" | "locked";
export interface MapNode {
  id: string;
  state: NodeState;
  boss: boolean;
}

/** Who walks on the map. "" is the original look. */
export interface Party {
  hero: CollectibleId | "";
  pet: CollectibleId | "";
  /** The companion flies only after the player has bought Bit. */
  bit: boolean;
}

/** What a game for two shows on top of the arena. */
export interface Duo {
  host: Fellow;
  /** Missing while the host plays alone. */
  guest: Fellow | null;
  /** Different for each game. */
  game: string;
  phase: number;
  /** The title of the phase, already with its number. */
  banner: string;
  tasks: { id: string; role: Role; done: boolean }[];
  won: boolean;
  victory: string;
}

export interface Stage {
  showMap(world: number, nodes: MapNode[], selected: string, party: Party): void;
  showArena(world: number, pods: Pod[], heads: { total: number; alive: number } | null, duo?: Duo): void;
  showCamp(camp: Camp): void;
  setCalm(calm: boolean): void;
}

const columns = [2, 3, 1, 4, 0, 5];

class MapScene extends TileScene {
  private world = 1;
  private nodes: MapNode[] = [];
  private selected = "";
  private party: Party = { hero: "", pet: "", bit: false };
  private markers: Phaser.GameObjects.GameObject[] = [];
  private hero!: Phaser.GameObjects.Image;
  private bit!: Phaser.GameObjects.Image;
  /** The player has just come from another world, and walks in from the edge. */
  private arriving = false;
  /** Where the player is going. */
  private goal = 0;

  constructor(private readonly onPick: (id: string) => void) {
    super("map");
  }

  create(): void {
    const l = look(this.world);
    for (let r = 0; r < ROWS; r++) {
      for (let c = 0; c < COLS; c++) this.tile(...l.ground((c * 7 + r * 13) % 11), c, r);
    }
    l.decorate(this);
    for (let c = 0; c < COLS; c++) {
      if (l.road === "sand") {
        this.tile("dungeon", dungeon.sand, c, 6);
        this.tile("dungeon", c % 5 === 0 ? dungeon.sand2 : dungeon.sand, c, 7);
        continue;
      }
      const [top, bottom] = c === 0 ? (["topLeft", "bottomLeft"] as const) : c === COLS - 1 ? (["topRight", "bottomRight"] as const) : (["top", "bottom"] as const);
      this.tile("town", town.road[top], c, 6);
      this.tile("town", town.road[bottom], c, 7);
    }
    this.label(480, 30, `${this.world}. ${worlds[this.world - 1]}`, 28);
    const next = worlds[this.world];
    if (next) this.label(800, 72, `${next} >`, 18);
    if (this.world > 1) this.label(160, 72, `< ${worlds[this.world - 2]}`, 18);
    this.hero = this.add.image(0, 0, "dungeon", dungeon.hero).setScale(3.5).setDepth(10);
    this.bit = this.add.image(0, 0, "dungeon", dungeon.bat).setScale(2).setDepth(10);
    this.markers = []; // a restart has destroyed the old ones
    this.draw(this.arriving);
    this.arriving = false;
  }

  update(time: number): void {
    const hover = calm ? 0 : Math.sin(time / 200) * 4;
    this.bit.setPosition(this.hero.x - 40, this.hero.y - 34 + hover);
  }

  private x(i: number): number {
    return 100 + i * Math.min(180, 720 / Math.max(1, this.nodes.length - 1));
  }

  set(world: number, nodes: MapNode[], selected: string, party: Party): void {
    const moved = world !== this.world;
    if (moved) this.arriving = this.selected !== "";
    const walk = !moved && this.selected !== "" && selected !== this.selected;
    this.world = world;
    this.nodes = nodes;
    this.selected = selected;
    this.party = party;
    if (!this.sys.isActive()) return;
    if (moved) this.scene.restart();
    else this.draw(walk);
  }

  private draw(walk: boolean): void {
    for (const m of this.markers) m.destroy();
    this.markers = this.nodes.flatMap((n, i) => {
      const [sheet, frame] = n.state === "done" ? (["town", town.coin] as const) : n.state === "locked" ? (["town", town.key] as const) : n.boss ? (["dungeon", bosses[this.world - 1] ?? bosses[0]!] as const) : (["town", town.target] as const);
      const image = this.add.image(this.x(i), 336, sheet, frame).setScale(n.boss ? 4 : 3).setInteractive({ useHandCursor: true });
      image.on("pointerdown", () => this.onPick(n.id));
      if (n.state === "locked") image.setAlpha(0.65);
      return [image, this.label(this.x(i), 410, n.boss ? "BOSS" : `${this.world}-${i + 1}`, n.id === this.selected ? 26 : 18)];
    });
    const i = Math.max(0, this.nodes.findIndex((n) => n.id === this.selected));
    const [x, y] = [this.x(i), 292];
    const { hero, pet, bit } = this.party;
    if (hero) this.hero.setTexture("collectibles", frame(hero));
    else this.hero.setTexture("dungeon", dungeon.hero);
    if (pet) this.bit.setTexture("collectibles", frame(pet)).setScale(2.5);
    else this.bit.setTexture("dungeon", dungeon.bat).setScale(2);
    this.bit.setVisible(bit);
    // News from the cluster do not stop a walk.
    if (!walk && !calm && this.goal === x && this.tweens.isTweening(this.hero)) return;
    this.goal = x;
    this.tweens.killTweensOf(this.hero);
    this.hero.setAngle(0);
    if (!walk || calm) {
      this.hero.setPosition(x, y);
      return;
    }
    if (this.arriving) this.hero.setPosition(x < 480 ? -30 : 990, y);
    this.hero.setFlipX(x < this.hero.x);
    const duration = Math.abs(x - this.hero.x) * 3 + 50;
    const steps = footsteps(look(this.world).road);
    this.tweens.add({ targets: this.hero, x, y, duration, onUpdate: () => steps(this.hero.x, this.hero.y) });
    this.tweens.add({ targets: this.hero, angle: { from: -6, to: 6 }, duration: 120, yoyo: true, repeat: Math.floor(duration / 240), onComplete: () => this.hero.setAngle(0) });
  }
}

/** A pod on the stage. */
class Actor {
  readonly box: Phaser.GameObjects.Container;
  private readonly body: Phaser.GameObjects.Image;
  private readonly emblem: Phaser.GameObjects.Text;
  private readonly bubble: Phaser.GameObjects.Text;
  private state: PodState | "" = "";
  private restarts = -1;
  private wasCalm = calm;

  constructor(private readonly scene: ArenaScene, name: string, frame: number, x: number, y: number) {
    this.body = scene.add.image(0, 0, "dungeon", frame).setScale(5);
    this.emblem = scene.add.text(40, -60, "", { fontFamily: FONT, fontSize: "30px", fontStyle: "bold", color: "#ffffff", backgroundColor: "#0b1020cc", padding: { x: 6, y: 2 } }).setOrigin(0.5);
    const label = scene.add.text(0, 62, short(name), { fontFamily: FONT, fontSize: "20px", color: "#ffffff", backgroundColor: "#0b1020cc", padding: { x: 5, y: 2 } }).setOrigin(0.5);
    // The Event Radar: the reason of the last warning. The page has the text.
    this.bubble = scene.add.text(0, -96, "", { fontFamily: FONT, fontSize: "18px", color: "#1c1500", backgroundColor: "#ffd166", padding: { x: 5, y: 2 } }).setOrigin(0.5);
    this.box = scene.add.container(x, y, [this.body, this.emblem, label, this.bubble]);
  }

  set(pod: Pod): void {
    const reason = pod.warning?.split(":")[0] ?? "";
    this.bubble.setText(reason).setVisible(reason !== "");
    if (pod.state === this.state && pod.restarts === this.restarts && this.wasCalm === calm) return;
    const exploded = pod.state === "oomKilled" && this.state !== "oomKilled";
    this.state = pod.state;
    this.restarts = pod.restarts;
    this.wasCalm = calm;
    this.scene.tweens.killTweensOf([this.body, this.emblem]);
    this.body.setPosition(0, 0).setAngle(0).setAlpha(1).setFlipX(false);
    this.emblem.setText(symbols[pod.state]).setY(-60);
    const lying = pod.state === "pending" || pod.state === "error" || pod.state === "oomKilled";
    if (lying || (calm && pod.state === "crashLoop")) this.body.setAngle(90);
    if (pod.state === "oomKilled") this.body.setAlpha(0.5);
    if (calm) return;
    const tw = this.scene.tweens;
    switch (pod.state) {
      case "running":
        tw.add({ targets: this.body, x: { from: -22, to: 22 }, duration: 1600, yoyo: true, repeat: -1, onYoyo: () => this.body.setFlipX(true), onRepeat: () => this.body.setFlipX(false) });
        tw.add({ targets: this.body, y: -7, duration: 200, yoyo: true, repeat: -1 });
        break;
      case "pending":
        tw.add({ targets: this.emblem, y: -74, duration: 1200, yoyo: true, repeat: -1 });
        break;
      case "crashLoop":
        // Each restart keeps the pod on the ground a little longer.
        tw.add({ targets: this.body, angle: 90, duration: 350, ease: "Bounce.easeOut", hold: Math.min(1 + pod.restarts, 8) * 700, yoyo: true, repeat: -1, repeatDelay: 700 });
        break;
      case "terminating":
        tw.add({ targets: this.body, angle: { from: -14, to: 14 }, duration: 180, yoyo: true, repeat: -1 });
        break;
      case "oomKilled":
        if (exploded) this.scene.confetti(this.box.x, this.box.y);
        break;
    }
  }

  leave(): void {
    this.scene.tweens.killTweensOf([this.body, this.emblem]);
    if (calm) this.box.destroy();
    else this.scene.tweens.add({ targets: this.box, alpha: 0, y: this.box.y - 40, duration: 500, onComplete: () => this.box.destroy() });
  }
}

class ArenaScene extends TileScene {
  private world = 1;
  private pods: Pod[] = [];
  private heads: { total: number; alive: number } | null = null;
  private readonly actors = new Map<string, { actor: Actor; slot: number }>();
  private headImages: Phaser.GameObjects.Image[] = [];
  private duo: Duo | undefined;
  private shown: Duo | undefined;
  private players: { host: Walker; guest: Walker } | null = null;
  private fire: Fire | null = null;
  private banner: Phaser.GameObjects.Text | null = null;

  constructor() {
    super("arena");
  }

  create(): void {
    this.actors.clear(); // the scene starts again for each mission
    this.headImages = [];
    this.players = this.fire = this.banner = null;
    this.shown = undefined;
    for (let r = 0; r < ROWS; r++) {
      for (let c = 0; c < COLS; c++) {
        const { wall, floor } = look(this.world);
        this.tile("dungeon", r < 3 ? dungeon.wall : (c * 5 + r * 3) % 9 === 0 ? dungeon.sand2 : dungeon.sand, c, r).setTint(r < 3 ? wall : floor);
      }
    }
    this.tile("dungeon", dungeon.door, 1, 2);
    if (!this.duo) {
      this.tile("dungeon", dungeon.table, 17, 3);
      this.tile("dungeon", dungeon.stool, 18, 3);
    }
    this.draw();
  }

  update(time: number): void {
    this.fire?.update(time);
    this.players?.host.update(time);
    this.players?.guest.update(time);
  }

  set(world: number, pods: Pod[], heads: { total: number; alive: number } | null, duo?: Duo): void {
    this.world = world; // it changes only while the scene is stopped
    this.pods = pods;
    this.heads = heads;
    this.duo = duo;
    if (this.sys.isActive()) this.draw();
  }

  private draw(): void {
    const names = new Set(this.pods.map((p) => p.name));
    for (const [name, a] of this.actors) {
      if (!names.has(name)) {
        a.actor.leave();
        this.actors.delete(name);
      }
    }
    for (const p of this.pods) {
      let a = this.actors.get(p.name);
      if (!a) {
        const taken = new Set([...this.actors.values()].map((v) => v.slot));
        let slot = 0;
        while (taken.has(slot)) slot++;
        // The arena holds 12 pods at most: two rows of six, filled from the middle.
        const hash = [...p.name].reduce((n, ch) => (n * 31 + ch.charCodeAt(0)) >>> 0, 7);
        const actor = new Actor(this, p.name, cast[(hash + slot) % cast.length]!, 90 + columns[slot % 6]! * 156, slot < 6 ? 260 : 430);
        a = { actor, slot };
        this.actors.set(p.name, a);
      }
      a.actor.set(p);
    }
    this.drawHeads();
    if (this.duo) this.drawDuo(this.duo);
  }

  /** The two players, between the columns of the pods, the fire that grows with the phases, and what they hand over. */
  private drawDuo(d: Duo): void {
    const old = this.shown?.game === d.game ? this.shown : undefined;
    this.shown = d;
    this.fire ??= new Fire(this, 480, 96, 3);
    this.fire.grow(d.won ? 5 : 2.4 + d.phase * 0.6, old !== undefined);
    this.players ??= { host: new Walker(this, 168, 106, 4, 5), guest: new Walker(this, 792, 106, 4, 5) };
    const { host, guest } = this.players;
    guest.box.setVisible(d.guest !== null);
    for (const [walker, fellow] of [[host, d.host], [guest, d.guest]] as const) {
      if (fellow && walker.set(fellow) && fellow.said?.pod) this.point(fellow.said.pod, fellow.roles[0]);
    }
    if (!old) {
      this.announce(d.banner);
      return;
    }
    for (const task of d.tasks) {
      if (!task.done || old.phase !== d.phase || old.tasks.find((x) => x.id === task.id)?.done) continue;
      const from = d.host.roles.includes(task.role) ? host : guest;
      const to = from === host ? guest : host;
      const waiting = d.guest && d.tasks.some((x) => !x.done && x.role !== task.role);
      from.hop();
      handOver(this, from, waiting ? to : this.fire, roleColor[task.role], () => (waiting ? to.hop() : this.fire?.burst(14)));
    }
    if (d.phase > old.phase) {
      this.announce(d.banner);
      host.hop(2);
      guest.hop(2);
    }
    if (d.won && !old.won) {
      this.announce(d.victory);
      host.walk(330, 106, () => host.hop(4));
      guest.walk(630, 106, () => guest.hop(4));
      for (const x of [200, 480, 760]) this.confetti(x, 250);
    }
  }

  /** Shows a pod to the other player. */
  private point(name: string, role?: Role): void {
    const a = this.actors.get(name);
    if (!a) return;
    const { x, y } = a.actor.box;
    const ring = this.add.rectangle(x, y + 4, 140, 160).setStrokeStyle(6, role ? roleColor[role] : 0xffd166).setDepth(15);
    if (!calm) this.tweens.add({ targets: ring, scale: { from: 1.25, to: 1 }, duration: 380, yoyo: true, repeat: 5 });
    this.time.delayedCall(4600, () => ring.destroy());
  }

  private announce(text: string): void {
    this.banner?.destroy();
    const banner = this.label(480, 466, text, 34).setDepth(40).setStroke("#1c1500", 4).setColor("#ffd166").setPadding(24, 14, 24, 14);
    this.banner = banner;
    if (banner.width > 920) banner.setScale(920 / banner.width);
    if (!calm) this.tweens.add({ targets: banner, scaleX: { from: 0, to: banner.scaleX }, duration: 320, ease: "Back.easeOut" });
    this.time.delayedCall(3400, () => {
      if (calm) banner.destroy();
      else if (banner.active) this.tweens.add({ targets: banner, alpha: 0, y: 490, duration: 400, onComplete: () => banner.destroy() });
    });
  }

  private drawHeads(): void {
    const { total, alive } = this.heads ?? { total: 0, alive: 0 };
    if (this.headImages.length !== total) {
      for (const h of this.headImages) h.destroy();
      this.headImages = Array.from({ length: total }, (_, i) => this.add.image(480 + (i - (total - 1) / 2) * 120, 84, "dungeon", bosses[this.world - 1] ?? bosses[0]!).setScale(7));
    }
    this.headImages.forEach((h, i) => {
      const dead = i < total - alive;
      h.setFlipY(dead).setAlpha(dead ? 0.35 : 1);
      this.tweens.killTweensOf(h);
      h.setAngle(0);
      if (!dead && !calm) this.tweens.add({ targets: h, angle: { from: -5, to: 5 }, duration: 700 + i * 130, yoyo: true, repeat: -1 });
    });
  }

  confetti(x: number, y: number): void {
    for (let i = 0; i < 28; i++) {
      const bit = this.add.rectangle(x, y, 9, 9, [0xffd166, 0x7ee2a8, 0xff8fa3, 0x7cc4ff][i % 4]!);
      const angle = (i / 28) * Math.PI * 2;
      this.tweens.add({
        targets: bit, x: x + Math.cos(angle) * (60 + (i % 5) * 18), y: y + Math.sin(angle) * 80 + 60, angle: 360, alpha: 0,
        duration: 1100, ease: "Cubic.easeOut", onComplete: () => bit.destroy(),
      });
    }
  }
}

export function createStage(parent: HTMLElement, onPick: (id: string) => void): Promise<Stage> {
  const map = new MapScene(onPick);
  const arena = new ArenaScene();
  const camp = new CampScene();
  let current = "map";
  return new Promise((resolve) => {
    class Boot extends Phaser.Scene {
      preload(): void {
        this.load.spritesheet("town", townURL, { frameWidth: 16, frameHeight: 16 });
        this.load.spritesheet("collectibles", collectiblesURL, { frameWidth: 16, frameHeight: 16 });
        this.load.spritesheet("dungeon", dungeonURL, { frameWidth: 16, frameHeight: 16 });
      }
      create(): void {
        const show = (name: "map" | "arena" | "camp"): void => {
          if (name === current) return;
          this.scene.stop(current);
          this.scene.run(name);
          current = name;
        };
        this.scene.run("map");
        resolve({
          showMap(world, nodes, selected, party) {
            map.set(world, nodes, selected, party);
            show("map");
          },
          showArena(world, pods, heads, duo) {
            arena.set(world, pods, heads, duo);
            show("arena");
          },
          showCamp(view) {
            camp.set(view);
            show("camp");
          },
          setCalm,
        });
      }
    }
    const game = new Phaser.Game({
      type: Phaser.AUTO,
      parent,
      width: COLS * TILE,
      height: ROWS * TILE,
      pixelArt: true,
      backgroundColor: "#0b1020",
      banner: false,
      audio: { noAudio: true },
      // The keyboard belongs to the page and to the terminal.
      input: { keyboard: false },
      fps: { limit: 30 },
      loader: { imageLoadType: "HTMLImageElement" },
      scale: { mode: Phaser.Scale.FIT, autoCenter: Phaser.Scale.CENTER_BOTH },
      scene: [new Boot("boot"), map, arena, camp],
    });
    // Phaser follows the window, but here the layout changes without it.
    new ResizeObserver(() => {
      if (game.isBooted && game.scale.getParentBounds()) game.scale.refresh();
    }).observe(parent);
  });
}
