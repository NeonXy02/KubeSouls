import * as Phaser from "phaser";

// What every scene shares: the tiles, and a few ways to draw them.

export const TILE = 48;
export const COLS = 20;
export const ROWS = 11;
export const FONT = "ui-monospace, Menlo, Consolas, monospace";

// Tiles of Kenney's Tiny Town and Tiny Dungeon, numbered from the top left.
export const town = {
  grass: 0, tuft: 1, flowers: 2, autumn: 3, autumnBase: 15, tree: 4, treeBase: 16, bush: 28, mushrooms: 29, cobble: 43,
  road: { topLeft: 12, top: 13, topRight: 14, bottomLeft: 36, bottom: 37, bottomRight: 38 },
  blueRoof: [48, 49, 50], blueRoofLow: [60, 61, 62], stoneWall: [76, 89, 79],
  redRoof: [52, 53, 54], redRoofLow: [64, 65, 66], brickWall: [72, 85, 75],
  keepTop: [96, 97, 98], keep: [108, 109, 110], keepLow: [120, 121, 122], gate: [111, 112, 113],
  fence: [80, 81, 82], well: 92, wellLow: 104, sign: 83, coin: 93, target: 95, key: 117, stone: 109, brick: 127,
};
export const dungeon = {
  dark: 0, rubble: 12, bones: 24, bars: 28, banner: 29, wall: 40, sand: 48, sand2: 49, cross: 64, grave: 65,
  fence: [76, 77, 78], barrel: 82, chest: 89, table: 72, stool: 73, door: 45, hero: 85, bat: 120,
};
export type Sheet = "town" | "dungeon";
export type Place = readonly [col: number, row: number];

/** True when nothing should move. */
export let calm = false;
export const setCalm = (value: boolean): void => {
  calm = value;
};

export abstract class TileScene extends Phaser.Scene {
  tile(sheet: Sheet, frame: number, col: number, row: number): Phaser.GameObjects.Image {
    return this.add.image(col * TILE, row * TILE, sheet, frame).setOrigin(0).setScale(3);
  }

  water(col: number, row: number, width: number, height: number): void {
    this.add.rectangle(col * TILE, row * TILE, width * TILE, height * TILE, 0x0095dc).setOrigin(0).setStrokeStyle(6, 0x3f2631);
    for (let i = 0; i < height; i++) this.add.rectangle((col + 0.4 + (i % 2) * 0.7) * TILE, (row + i + 0.5) * TILE, 30, 6, 0x5fd8ff).setOrigin(0);
  }

  label(x: number, y: number, text: string, size = 22): Phaser.GameObjects.Text {
    return this.add
      .text(x, y, text, { fontFamily: FONT, fontSize: `${size}px`, color: "#ffffff", backgroundColor: "#0b1020cc", padding: { x: 6, y: 3 } })
      .setOrigin(0.5);
  }
}
