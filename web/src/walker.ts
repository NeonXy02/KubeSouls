import * as Phaser from "phaser";
import logoSVG from "./assets/logo.svg?raw";
import { frame } from "./collectibles";
import { footsteps } from "./sound";
import { calm, dungeon, FONT, type TileScene } from "./tiles";
import type { CollectibleId, Look, Role, Side } from "./types";

// The two players of the co-op mode, and the fire between them.

/** The looks without a skin. The guest has another one, to tell the two apart. */
const plain: Record<Side, number> = { host: dungeon.hero, guest: 99 };
export const roleColor: Record<Role, number> = { dev: 0x7cc4ff, platform: 0xff9d5c };
const css = (color: number): string => `#${color.toString(16).padStart(6, "0")}`;

/** A player as the scenes draw them. The words are already in the right language. */
export interface Fellow {
  side: Side;
  name: string;
  look: Look;
  roles: Role[];
  ready: boolean;
  here: boolean;
  said?: { id: number; text: string; pod?: string };
}

/** A player on the stage, with name, role and what they say. */
export class Walker {
  readonly box: Phaser.GameObjects.Container;
  private readonly hero: Phaser.GameObjects.Image;
  private readonly pet: Phaser.GameObjects.Image;
  private readonly tag: Phaser.GameObjects.Text;
  private readonly badges: Phaser.GameObjects.Text[];
  private readonly mark: Phaser.GameObjects.Text;
  private readonly bubble: Phaser.GameObjects.Text;
  private readonly size: number;
  private heard = -1;
  private hush = 0;
  private fellow: Fellow | null = null;

  constructor(private readonly scene: TileScene, public x: number, public y: number, scale: number, private readonly big = 0) {
    this.size = scale * 16;
    const text = (y: number, size: number, color: string, back: string): Phaser.GameObjects.Text =>
      scene.add.text(0, y, "", { fontFamily: FONT, fontSize: `${size}px`, fontStyle: "bold", color, backgroundColor: back, padding: { x: 7, y: 3 } }).setOrigin(0.5);
    const shadow = scene.add.ellipse(0, this.size * 0.46, this.size * 0.8, this.size * 0.2, 0x000000, 0.35);
    this.hero = scene.add.image(0, 0, "dungeon", dungeon.hero).setScale(scale);
    this.pet = scene.add.image(0, 0, "dungeon", dungeon.bat).setScale(scale * 0.55);
    this.tag = text(-this.size * 0.5 - 20, 21 + big, "#ffffff", "#0b1020dd");
    this.badges = [text(0, 16 + big, "#0b1020", css(roleColor.dev)).setText("DEV"), text(0, 16 + big, "#0b1020", css(roleColor.platform)).setText("PLATFORM")];
    this.mark = text(-this.size * 0.5 - 54, 24, "#0b1020", "#7ee2a8").setText("✓");
    this.bubble = text(-this.size * 0.5 - 58 + big * 6, 19 + big, "#1c1500", "#fff3b0");
    this.box = scene.add.container(x, y, [shadow, this.hero, this.pet, ...this.badges, this.tag, this.mark, this.bubble]).setDepth(20);
  }

  /** Follows the clock of the scene: breath, the flight of the companion, the end of a message. */
  update(time: number): void {
    const phase = this.x / 90;
    this.hero.y = calm ? 0 : Math.abs(Math.sin(time / 420 + phase)) * -3;
    const out = this.fellow?.side === "guest" ? 1 : -1;
    this.pet.setPosition(out * this.size * 0.72, -this.size * 0.3 + (calm ? 0 : Math.sin(time / 210 + phase) * 5));
    if (this.hush && time > this.hush) {
      this.hush = 0;
      this.bubble.setVisible(false);
      this.mark.setVisible(this.fellow?.ready ?? false);
    }
  }

  /** Answers true when the player says something new. */
  set(f: Fellow): boolean {
    const before = this.fellow;
    this.fellow = f;
    const { hero, pet, bit } = f.look;
    if (hero) this.hero.setTexture("collectibles", frame(hero as CollectibleId));
    else this.hero.setTexture("dungeon", plain[f.side]);
    if (pet) this.pet.setTexture("collectibles", frame(pet as CollectibleId));
    else this.pet.setTexture("dungeon", dungeon.bat);
    this.pet.setVisible(bit);
    this.tag.setText(f.name);
    const shown = this.badges.filter((b, i) => {
      const on = f.roles.includes(i === 0 ? "dev" : "platform");
      b.setVisible(on);
      return on;
    });
    const width = shown.reduce((n, b) => n + b.width + 6, -6);
    let at = -width / 2;
    for (const b of shown) {
      b.setPosition(at + b.width / 2, this.size * 0.5 + 20 + this.big / 2);
      at += b.width + 6;
    }
    this.box.setAlpha(f.here ? 1 : 0.4);
    this.mark.setVisible(f.ready && !this.hush);
    if (f.ready && before && !before.ready) this.hop(2);
    const fresh = f.said !== undefined && f.said.id !== this.heard && before !== null;
    this.heard = f.said?.id ?? -1;
    if (fresh) this.say(f.said!.text);
    if (!before) this.bubble.setVisible(false);
    return fresh;
  }

  private say(text: string): void {
    this.bubble.setText(text).setVisible(true);
    this.mark.setVisible(false);
    // The whole message stays on the stage.
    const half = this.bubble.width / 2 + 8;
    this.bubble.x = Math.max(half - this.x, Math.min(960 - half - this.x, 0));
    this.hush = this.scene.time.now + 5000;
    if (!calm) this.scene.tweens.add({ targets: this.bubble, scale: { from: 0.4, to: 1 }, duration: 220, ease: "Back.easeOut" });
  }

  hop(times = 1): void {
    if (calm) return;
    this.scene.tweens.add({ targets: this.box, y: this.y - 26, duration: 150, ease: "Quad.easeOut", yoyo: true, repeat: times - 1, onComplete: () => this.box.setY(this.y) });
  }

  /** Walks to a place, or is there at once. */
  walk(x: number, y: number, done: () => void = () => undefined): void {
    const far = Math.hypot(x - this.box.x, y - this.box.y);
    [this.x, this.y] = [x, y];
    this.scene.tweens.killTweensOf([this.box, this.hero]);
    this.hero.setAngle(0);
    if (calm || far < 2) {
      this.box.setPosition(x, y);
      done();
      return;
    }
    const duration = far * 4;
    this.scene.tweens.add({ targets: this.hero, angle: { from: -7, to: 7 }, duration: 130, yoyo: true, repeat: Math.floor(duration / 260), onComplete: () => this.hero.setAngle(0) });
    const steps = footsteps("dirt", 44);
    this.scene.tweens.add({ targets: this.box, x, y, duration, onUpdate: () => steps(this.box.x, this.box.y), onComplete: done });
  }

  leave(x: number, y: number): void {
    this.fellow = null;
    this.mark.setVisible(false);
    this.walk(x, y, () => this.box.destroy());
  }
}

/** Draws the two frames of the bonfire of the logo, once for each game. */
function bonfire(scene: Phaser.Scene): void {
  if (scene.textures.exists("fire-a")) return;
  const doc = new DOMParser().parseFromString(logoSVG, "image/svg+xml");
  for (const [name, other] of [["fire-a", "flame-b"], ["fire-b", "flame-a"]] as const) {
    const canvas = scene.textures.createCanvas(name, 24, 24)!;
    for (const path of doc.querySelectorAll("path")) {
      if (path.closest(`.${other}`)) continue;
      canvas.context.fillStyle = path.getAttribute("fill") ?? "#000";
      for (const [, x, y, w, h] of path.getAttribute("d")!.matchAll(/M(\d+) (\d+)h(\d+)v(\d+)/g)) canvas.context.fillRect(Number(x), Number(y), Number(w), Number(h));
    }
    canvas.refresh();
  }
  const glow = scene.textures.createCanvas("glow", 256, 256)!;
  const light = glow.context.createRadialGradient(128, 128, 4, 128, 128, 128);
  for (const [at, alpha] of [[0, 0.55], [0.3, 0.24], [0.65, 0.07], [1, 0]] as const) light.addColorStop(at, `rgba(255, 150, 60, ${alpha})`);
  glow.context.fillStyle = light;
  glow.context.fillRect(0, 0, 256, 256);
  glow.refresh();
}

/** The bonfire: it grows when things go well. */
export class Fire {
  private readonly flame: Phaser.GameObjects.Image;
  private readonly glow: Phaser.GameObjects.Image;
  private scale = 0;
  private ember = 0;

  constructor(private readonly scene: TileScene, readonly x: number, readonly y: number, scale: number) {
    bonfire(scene);
    this.glow = scene.add.image(x, y, "glow").setBlendMode(Phaser.BlendModes.ADD).setDepth(9);
    // It stands on its base, so that it grows upwards.
    this.flame = scene.add.image(x, y + scale * 9, "fire-a").setOrigin(0.5, 0.86).setDepth(11);
    this.grow(scale, false);
  }

  grow(scale: number, burst = true): void {
    if (scale === this.scale) return;
    this.scale = scale;
    if (calm || !burst) {
      this.flame.setScale(scale);
      return;
    }
    this.scene.tweens.add({ targets: this.flame, scale, duration: 700, ease: "Back.easeOut" });
    this.burst(18);
  }

  update(time: number): void {
    this.flame.setTexture(calm || Math.floor(time / 380) % 2 ? "fire-a" : "fire-b");
    this.glow.setScale(this.scale * (0.72 + (calm ? 0 : Math.sin(time / 130) * 0.015 + Math.sin(time / 47) * 0.01)));
    if (calm || time < this.ember) return;
    this.ember = time + 260;
    this.spark(this.x + (Math.random() - 0.5) * this.scale * 8, this.y, (Math.random() - 0.5) * 50, -70 - Math.random() * 60);
  }

  burst(n: number): void {
    if (calm) return;
    for (let i = 0; i < n; i++) {
      const angle = (i / n) * Math.PI * 2;
      this.spark(this.x, this.y, Math.cos(angle) * (90 + (i % 3) * 40), Math.sin(angle) * 80 - 50);
    }
  }

  private spark(x: number, y: number, dx: number, dy: number): void {
    const bit = this.scene.add.rectangle(x, y, 6, 6, [0xffc93c, 0xff7a1a, 0xfff3b0][Math.floor(Math.random() * 3)]!).setDepth(12);
    this.scene.tweens.add({ targets: bit, x: x + dx, y: y + dy, alpha: 0, duration: 900 + Math.random() * 600, ease: "Quad.easeOut", onComplete: () => bit.destroy() });
  }
}

/** Something handed over: a light that flies from one place to another. */
export function handOver(scene: TileScene, from: { x: number; y: number }, to: { x: number; y: number }, color: number, landed: () => void): void {
  if (calm) {
    landed();
    return;
  }
  const light = scene.add.star(from.x, from.y, 4, 7, 17, color).setStrokeStyle(3, 0xffffff).setDepth(30);
  const way = { at: 0 };
  scene.tweens.add({
    targets: way, at: 1, duration: 850, ease: "Sine.easeInOut",
    onUpdate: () => {
      const [x, y] = [from.x + (to.x - from.x) * way.at, from.y + (to.y - from.y) * way.at - Math.sin(way.at * Math.PI) * 90];
      light.setPosition(x, y).setAngle(way.at * 540);
      const trail = scene.add.rectangle(x, y, 7, 7, color).setDepth(29);
      scene.tweens.add({ targets: trail, alpha: 0, scale: 0.2, duration: 420, onComplete: () => trail.destroy() });
    },
    onComplete: () => {
      light.destroy();
      landed();
    },
  });
}
