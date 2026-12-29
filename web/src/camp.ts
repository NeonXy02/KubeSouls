import * as Phaser from "phaser";
import { calm, COLS, dungeon, ROWS, TILE, TileScene, town } from "./tiles";
import { type Fellow, Fire, Walker } from "./walker";

/** The room of the co-op mode: a camp in the night, where the two players meet. */
export interface Camp {
  host: Fellow | null;
  guest: Fellow | null;
  /** Who is waiting at the edge of the wood. */
  knocking: string;
  /** What is written on top. */
  sign: string;
}

const NIGHT = 0x5c6cb8;
const seats = { host: { x: 316, y: 356 }, guest: { x: 644, y: 356 } };
const path = { x: 1010, y: 386 };
const door = { x: 850, y: 386 };

export class CampScene extends TileScene {
  private camp: Camp = { host: null, guest: null, knocking: "", sign: "" };
  private readonly players = new Map<"host" | "guest", Walker>();
  private stranger: Walker | null = null;
  private fire!: Fire;
  private sign!: Phaser.GameObjects.Text;
  private homes: { side: "host" | "guest"; light: Phaser.GameObjects.Image }[] = [];
  private flies: { dot: Phaser.GameObjects.Rectangle; x: number; y: number; n: number }[] = [];
  private fresh = true;

  constructor() {
    super("camp");
  }

  create(): void {
    this.players.clear();
    this.stranger = null;
    this.fresh = true;
    const dark = (sheet: "town" | "dungeon", frame: number, c: number, r: number): Phaser.GameObjects.Image => this.tile(sheet, frame, c, r).setTint(NIGHT);
    for (let r = 0; r < ROWS; r++) {
      for (let c = 0; c < COLS; c++) {
        const n = (c * 7 + r * 13) % 11;
        dark("town", n === 0 ? town.flowers : n < 4 ? town.tuft : town.grass, c, r);
      }
    }
    // A clearing, and the path that leads to it.
    for (let r = 5; r <= 9; r++) {
      for (let c = 5; c <= 14; c++) {
        const row = r === 5 ? 12 : r === 9 ? 36 : 24;
        dark("town", row + (c === 5 ? 0 : c === 14 ? 2 : 1), c, r);
      }
    }
    for (let c = 14; c < COLS; c++) {
      dark("town", c === 14 ? 25 : 13, c, 7);
      dark("town", c === 14 ? 25 : 37, c, 8);
    }
    // Each player has a home: their own install of the game.
    const home = (col: number, side: "host" | "guest", roof: number[], low: number[], wall: number[]): void => {
      [roof, low, wall].forEach((tiles, r) => tiles.forEach((f, i) => dark("town", f, col + i, 1 + r)));
      this.add.rectangle((col + 1.5) * TILE, 3.6 * TILE, 26, 34, 0x160d18).setDepth(0);
      const light = this.add.image((col + 1.5) * TILE, 3.6 * TILE, "glow").setBlendMode(Phaser.BlendModes.ADD).setScale(0.75).setDepth(8);
      this.homes.push({ side, light });
    };
    this.homes = [];
    this.fire = new Fire(this, 480, 330, 5);
    home(2, "host", town.redRoof, town.redRoofLow, town.brickWall);
    home(15, "guest", town.blueRoof, town.blueRoofLow, town.stoneWall);
    for (const [c, r] of [[0, 1], [1, 3], [6, 0], [7, 2], [9, 1], [11, 0], [12, 2], [13, 0], [18, 2], [19, 0], [0, 5], [1, 8], [3, 6], [0, 9], [18, 9], [16, 9], [17, 5], [19, 5]] as const) {
      dark("town", town.tree, c, r);
      dark("town", town.treeBase, c, r + 1);
    }
    for (const [c, r] of [[3, 9], [8, 0], [15, 5], [5, 3], [14, 3]] as const) dark("town", town.bush, c, r);
    dark("town", town.mushrooms, 4, 8);
    dark("dungeon", dungeon.barrel, 4, 4);
    dark("dungeon", dungeon.table, 7, 5);
    dark("dungeon", dungeon.stool, 8, 5);
    dark("dungeon", dungeon.chest, 11, 5);
    this.night();
    this.sign = this.label(480, 34, "", 26).setDepth(25);
    this.flies = Array.from({ length: 14 }, (_, i) => ({ dot: this.add.rectangle(0, 0, 5, 5, 0xd6ff8a).setDepth(9), x: 60 + ((i * 193) % 860), y: 170 + ((i * 97) % 330), n: i }));
    this.draw();
  }

  /** The dark around the fire. */
  private night(): void {
    if (!this.textures.exists("night")) {
      const canvas = this.textures.createCanvas("night", COLS * 8, ROWS * 8)!;
      const shade = canvas.context.createRadialGradient(80, 58, 14, 80, 54, 92);
      for (const [at, alpha] of [[0, 0], [0.35, 0.25], [1, 0.86]] as const) shade.addColorStop(at, `rgba(8, 8, 34, ${alpha})`);
      canvas.context.fillStyle = shade;
      canvas.context.fillRect(0, 0, COLS * 8, ROWS * 8);
      canvas.refresh();
    }
    this.add.image(0, 0, "night").setOrigin(0).setDisplaySize(COLS * TILE, ROWS * TILE).setDepth(7);
  }

  update(time: number): void {
    this.fire.update(time);
    for (const w of this.players.values()) w.update(time);
    this.stranger?.update(time);
    for (const f of this.flies) {
      const t = calm ? 0 : time / 1700;
      f.dot.setPosition(f.x + Math.sin(t + f.n * 2) * 40, f.y + Math.cos(t * 1.3 + f.n) * 22).setAlpha(calm ? 0.6 : Math.max(0, Math.sin(time / 600 + f.n * 1.7)));
    }
  }

  set(camp: Camp): void {
    this.camp = camp;
    if (this.sys.isActive()) this.draw();
  }

  private draw(): void {
    const { knocking, sign } = this.camp;
    this.sign.setText(sign).setVisible(sign !== "");
    for (const side of ["host", "guest"] as const) {
      const f = this.camp[side];
      let w = this.players.get(side);
      if (f && !w) {
        // Who has just been let in was already standing on the path.
        const from = side === "guest" ? (this.stranger ? door : path) : { x: 192, y: 230 };
        w = new Walker(this, from.x, from.y, 5);
        this.players.set(side, w);
        const come = !this.fresh;
        if (!come) w.box.setPosition(seats[side].x, seats[side].y);
        const walker = w;
        w.walk(seats[side].x, seats[side].y, () => {
          if (!come) return;
          walker.hop(2);
          this.fire.burst(16);
        });
      } else if (!f && w) {
        w.leave(side === "guest" ? path.x : 192, side === "guest" ? path.y : 230);
        this.players.delete(side);
      }
      if (f) w!.set(f);
    }
    if (knocking && !this.stranger) {
      this.stranger = new Walker(this, path.x, path.y, 5);
      this.stranger.walk(door.x, door.y);
    } else if (!knocking && this.stranger) {
      if (this.camp.guest) this.stranger.box.destroy();
      else this.stranger.leave(path.x, path.y);
      this.stranger = null;
    }
    this.stranger?.set({ side: "guest", name: `${knocking}?`, look: { hero: "", pet: "", bit: false }, roles: [], ready: false, here: true });
    const ready = [this.camp.host, this.camp.guest].filter((f) => f?.ready).length;
    this.fire.grow(5 + ready * 1.2, !this.fresh);
    for (const l of this.homes) l.light.setVisible(this.camp[l.side]?.here ?? false);
    this.fresh = false;
  }
}
