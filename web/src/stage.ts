import * as Phaser from "phaser";
import collectiblesURL from "./assets/collectibles.png";
import dungeonURL from "./assets/tiny-dungeon.png";
import townURL from "./assets/tiny-town.png";
import { frame } from "./collectibles";
import { symbols } from "./symbols";
import type { CollectibleId, Pod, PodState } from "./types";
import { worlds } from "./worlds";

// The canvas only shows the game. Everything in it is also in the page as
// text and buttons, so it stays hidden from assistive technology.

const TILE = 48;
const COLS = 20;
const ROWS = 11;
const FONT = "ui-monospace, Menlo, Consolas, monospace";

// Tiles of Kenney's Tiny Town and Tiny Dungeon, numbered from the top left.
const town = {
  grass: 0, tuft: 1, flowers: 2, autumn: 3, autumnBase: 15, tree: 4, treeBase: 16, bush: 28, mushrooms: 29, cobble: 43,
  road: { topLeft: 12, top: 13, topRight: 14, bottomLeft: 36, bottom: 37, bottomRight: 38 },
  blueRoof: [48, 49, 50], blueRoofLow: [60, 61, 62], stoneWall: [76, 89, 79],
  redRoof: [52, 53, 54], redRoofLow: [64, 65, 66], brickWall: [72, 85, 75],
  keepTop: [96, 97, 98], keep: [108, 109, 110], keepLow: [120, 121, 122], gate: [111, 112, 113],
  fence: [80, 81, 82], well: 92, wellLow: 104, sign: 83, coin: 93, target: 95, key: 117, stone: 109, brick: 127,
};
const dungeon = {
  dark: 0, rubble: 12, bones: 24, bars: 28, banner: 29, wall: 40, sand: 48, sand2: 49, cross: 64, grave: 65,
  fence: [76, 77, 78], barrel: 82, chest: 89, table: 72, stool: 73, door: 45, hero: 85, bat: 120,
};
const cast = [86, 88, 98, 99, 100, 111, 112, 84, 87, 96, 97];
/** Slime, cyclops, spider, ghost, crab and mimic: one boss for each world. */
const bosses = [108, 109, 122, 121, 110, 92];

type Sheet = "town" | "dungeon";
type Place = readonly [col: number, row: number];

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

export interface Stage {
  showMap(world: number, nodes: MapNode[], selected: string, party: Party): void;
  showArena(world: number, pods: Pod[], heads: { total: number; alive: number } | null): void;
  setCalm(calm: boolean): void;
}

let calm = false;
const columns = [2, 3, 1, 4, 0, 5];

abstract class TileScene extends Phaser.Scene {
  tile(sheet: Sheet, frame: number, col: number, row: number): Phaser.GameObjects.Image {
    return this.add.image(col * TILE, row * TILE, sheet, frame).setOrigin(0).setScale(3);
  }

  water(col: number, row: number, width: number, height: number): void {
    this.add.rectangle(col * TILE, row * TILE, width * TILE, height * TILE, 0x0095dc).setOrigin(0).setStrokeStyle(6, 0x3f2631);
    for (let i = 0; i < height; i++) this.add.rectangle((col + 0.4 + (i % 2) * 0.7) * TILE, (row + i + 0.5) * TILE, 30, 6, 0x5fd8ff).setOrigin(0);
  }

  protected label(x: number, y: number, text: string, size = 22): Phaser.GameObjects.Text {
    return this.add
      .text(x, y, text, { fontFamily: FONT, fontSize: `${size}px`, color: "#ffffff", backgroundColor: "#0b1020cc", padding: { x: 6, y: 3 } })
      .setOrigin(0.5);
  }
}

class MapScene extends TileScene {
  private world = 1;
  private nodes: MapNode[] = [];
  private selected = "";
  private party: Party = { hero: "", pet: "", bit: false };
  private markers: Phaser.GameObjects.GameObject[] = [];
  private hero!: Phaser.GameObjects.Image;
  private bit!: Phaser.GameObjects.Image;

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
    this.draw(false);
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
    this.tweens.killTweensOf(this.hero);
    this.hero.setAngle(0);
    if (!walk || calm) {
      this.hero.setPosition(x, y);
      return;
    }
    this.hero.setFlipX(x < this.hero.x);
    this.tweens.add({ targets: this.hero, x, y, duration: Math.abs(x - this.hero.x) * 3 + 50 });
    this.tweens.add({ targets: this.hero, angle: { from: -6, to: 6 }, duration: 120, yoyo: true, repeat: 2, onComplete: () => this.hero.setAngle(0) });
  }
}

/** A pod on the stage. */
/** Neighbours must not cover each other. The page has the full name. */
const short = (name: string): string => (name.length > 12 ? `${name.slice(0, 5)}…${name.slice(-5)}` : name);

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

  constructor() {
    super("arena");
  }

  create(): void {
    this.actors.clear(); // the scene starts again for each mission
    this.headImages = [];
    for (let r = 0; r < ROWS; r++) {
      for (let c = 0; c < COLS; c++) {
        const { wall, floor } = look(this.world);
        this.tile("dungeon", r < 3 ? dungeon.wall : (c * 5 + r * 3) % 9 === 0 ? dungeon.sand2 : dungeon.sand, c, r).setTint(r < 3 ? wall : floor);
      }
    }
    this.tile("dungeon", dungeon.door, 1, 2);
    this.tile("dungeon", dungeon.table, 17, 3);
    this.tile("dungeon", dungeon.stool, 18, 3);
    this.draw();
  }

  set(world: number, pods: Pod[], heads: { total: number; alive: number } | null): void {
    this.world = world; // it changes only while the scene is stopped
    this.pods = pods;
    this.heads = heads;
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
  let current = "map";
  return new Promise((resolve) => {
    class Boot extends Phaser.Scene {
      preload(): void {
        this.load.spritesheet("town", townURL, { frameWidth: 16, frameHeight: 16 });
        this.load.spritesheet("collectibles", collectiblesURL, { frameWidth: 16, frameHeight: 16 });
        this.load.spritesheet("dungeon", dungeonURL, { frameWidth: 16, frameHeight: 16 });
      }
      create(): void {
        const show = (name: "map" | "arena"): void => {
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
          showArena(world, pods, heads) {
            arena.set(world, pods, heads);
            show("arena");
          },
          setCalm(value) {
            calm = value;
          },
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
      scene: [new Boot("boot"), map, arena],
    });
    // Phaser follows the window, but here the layout changes without it.
    new ResizeObserver(() => {
      if (game.isBooted && game.scale.getParentBounds()) game.scale.refresh();
    }).observe(parent);
  });
}
