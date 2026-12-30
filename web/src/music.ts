import { audio, isMuted } from "./sound";

// Quiet tunes in the style of an 8-bit console, one for each place. They are
// original, and the browser plays them from the notes below: no audio files.

const KEY = "kubesouls.music";

interface Song {
  /** Measured, so that every tune stays a little under the other sounds. */
  level: number;
  /** The length of a beat, in seconds. */
  beat: number;
  beats: number;
  /** One chord for each bar. */
  chords: string;
  /** Notes of the chord for each half beat, from the lowest. A dot is a rest. */
  arp: string;
  /** Bars split by |, notes as pitch/beats, "-" is a rest. It plays every other time. */
  lead: string;
  /** How much of a square wave is up: a small number sounds thinner. */
  duty: number;
  /** How far the echo reaches, from 0 to 1. */
  echo: number;
  /** A soft drum on these half beats. */
  drum?: string;
}

const songs = {
  // Pending Plains: a morning with nothing to do but wait.
  world1: {
    level: 0.38, beat: 0.78, beats: 4, duty: 0.25, echo: 0.32, arp: "0.2.3.2.",
    chords: "G D Em C G Bm C D Em Bm C G Am Em C D",
    lead: "B4/3 A4/1 | F#4/2 -/2 | G4/1 B4/1 E5/2 | D5/1 C5/1 G4/2 | B4/2 D5/2 | F#5/3 D5/1 | E5/1 C5/1 G4/2 | A4/2 -/2 | G4/3 B4/1 | D5/2 B4/2 | C5/1 E5/1 G5/2 | D5/2 -/2 | C5/2 A4/2 | B4/1 G4/1 E4/2 | E4/1 G4/1 C5/2 | A4/2 -/2",
  },
  // Replica Republic: each phrase comes back as a copy of the first.
  world2: {
    level: 0.25, beat: 0.66, beats: 4, duty: 0.5, echo: 0.4, arp: "02.302.3",
    chords: "F Am Bb C F Am Bb C Dm Am Bb F Gm Dm Bb C",
    lead: "A4/1 C5/1 F5/2 | E5/2 -/2 | A4/1 D5/1 F5/2 | E5/2 -/2 | A4/1 C5/1 F5/2 | G5/2 E5/2 | D5/1 F5/1 Bb4/2 | C5/2 -/2 | F5/1 D5/1 A4/2 | C5/2 -/2 | F5/1 D5/1 Bb4/2 | C5/2 -/2 | Bb4/1 D5/1 G5/2 | F5/2 D5/2 | D5/1 C5/1 Bb4/2 | G4/2 -/2",
  },
  // Service Mesh-opotamia: canals, and a scale from the old south-east.
  world3: {
    level: 0.32, beat: 0.7, beats: 4, duty: 0.25, echo: 0.42, arp: "02343432",
    chords: "D D Eb D Gm Gm Eb D D Eb Cm D Gm Cm Eb D",
    lead: "A4/2 Bb4/1 A4/1 | F#4/3 -/1 | G4/1 Bb4/1 Eb5/2 | D5/2 -/2 | D5/2 Bb4/1 G4/1 | A4/1 Bb4/1 D5/2 | C5/1 Bb4/1 G4/2 | A4/2 -/2 | F#4/1 G4/1 A4/2 | Bb4/2 G4/2 | Eb5/1 D5/1 C5/2 | A4/2 -/2 | Bb4/1 D5/1 G5/2 | Eb5/2 C5/2 | Bb4/1 A4/1 G4/2 | F#4/2 -/2",
  },
  // ConfigMap Catacombs: few notes, a lot of echo.
  world4: {
    level: 0.45, beat: 0.95, beats: 4, duty: 0.125, echo: 0.55, arp: "0...3.2.",
    chords: "Cm Ab Cm Gm Fm Cm Ab G Cm Eb Fm G",
    lead: "G4/3 -/1 | Eb4/2 C5/2 | -/2 D5/1 Eb5/1 | D5/2 -/2 | C5/2 Ab4/2 | G4/3 -/1 | -/1 C5/1 Eb5/2 | D5/2 B4/2 | C5/3 -/1 | -/2 Bb4/1 G4/1 | Ab4/2 F4/2 | G4/2 -/2",
  },
  // Quota Dungeon: a slow march, one step for each cell.
  world5: {
    level: 0.38, beat: 0.82, beats: 4, duty: 0.25, echo: 0.45, arp: "0.3.2.3.", drum: "x...x...",
    chords: "Bm Bm G F# Bm D Em F# G D Em Bm G Em F# F#",
    lead: "F#4/2 D4/2 | F#4/1 G4/1 F#4/2 | B4/2 D5/2 | C#5/2 -/2 | D5/2 B4/2 | A4/2 F#4/2 | G4/1 B4/1 E5/2 | C#5/2 -/2 | B4/3 D5/1 | A4/2 -/2 | G4/1 F#4/1 E4/2 | F#4/2 -/2 | D5/2 B4/2 | G4/2 E4/2 | F#4/2 A#4/2 | C#5/2 -/2",
  },
  // RBAC Citadel: wide and solemn, as seen from the gate.
  world6: {
    level: 0.24, beat: 0.88, beats: 4, duty: 0.5, echo: 0.42, arp: "0.23.2..",
    chords: "Em C D Bm Em C Am B C D Em G Am C B Em",
    lead: "E4/2 B4/2 | C5/1 B4/1 G4/2 | A4/2 D5/2 | B4/3 -/1 | G4/2 E5/2 | E5/1 D5/1 C5/2 | C5/2 A4/2 | B4/3 -/1 | G5/2 E5/2 | F#5/2 D5/2 | E5/3 D5/1 | B4/2 -/2 | C5/1 D5/1 E5/2 | G5/2 E5/2 | D#5/2 B4/2 | E5/3 -/1",
  },
  // The camp of the co-op: a waltz next to the fire.
  camp: {
    level: 0.4, beat: 0.72, beats: 3, duty: 0.25, echo: 0.3, arp: "0.2.3.",
    chords: "C Am F G C Em F G Am F C G F Em Dm G",
    lead: "G4/1 C5/2 | B4/1 A4/2 | A4/1 F4/1 A4/1 | G4/2 -/1 | E5/1 D5/1 C5/1 | B4/2 G4/1 | A4/1 C5/2 | D5/2 -/1 | C5/1 E5/2 | F5/1 E5/1 C5/1 | G4/3 | B4/2 -/1 | A4/1 C5/1 F5/1 | E5/2 B4/1 | D5/1 A4/2 | G4/2 -/1",
  },
  // A boss: tense, but the player still has logs to read.
  boss: {
    level: 0.34, beat: 0.5, beats: 4, duty: 0.25, echo: 0.3, arp: "0.0.2.0.", drum: "x..x..x.",
    chords: "Dm Dm Bb Bb Gm Gm A A Dm F Gm Bb Eb Eb A A",
    lead: "D5/3 E5/1 | F5/2 -/2 | D5/3 C5/1 | Bb4/2 -/2 | G4/2 Bb4/2 | D5/2 -/2 | C#5/3 E5/1 | A4/2 -/2 | A5/2 F5/2 | C5/2 -/2 | Bb4/2 G4/2 | F5/2 -/2 | Eb5/3 D5/1 | Bb4/2 -/2 | C#5/2 E5/2 | A4/2 -/2",
  },
} satisfies Record<string, Song>;

type SongName = keyof typeof songs;

/** Where the player is. During a mission the melody is silent, except with a boss: there are logs to read. */
export type Place = "camp" | "boss" | { world: number; busy: boolean };

/** Someone who had already turned off the sounds does not get music by surprise. */
export const hasMusic = (): boolean => {
  const saved = localStorage.getItem(KEY);
  return saved === null ? !isMuted() : saved === "1";
};

export function toggleMusic(): void {
  localStorage.setItem(KEY, hasMusic() ? "0" : "1");
  tick();
}

const steps: Record<string, number> = { C: 0, D: 2, E: 4, F: 5, G: 7, A: 9, B: 11 };
/** The number of a note: 69 is the A at 440 Hz. */
const pitch = (name: string, octave: number): number => 12 * (octave + 1) + steps[name[0]!]! + (name[1] === "#" ? 1 : name[1] === "b" ? -1 : 0);
const hertz = (n: number): number => 440 * 2 ** ((n - 69) / 12);

interface Player {
  name: SongName;
  song: Song;
  out: GainNode;
  /** Goes to the echo too. */
  wet: GainNode;
  /** Only the melody: silent during a mission. */
  melody: GainNode;
  wave: PeriodicWave;
  next: number;
}

/** The bar where each tune goes on when the player comes back. */
const bars = new Map<SongName, number>();
let wanted: { name: SongName; busy: boolean } | null = null;
let changedAt = 0;
let player: Player | null = null;
let timer = 0;

/** A pulse wave with the given part up, as the old sound chips made it. */
function pulse(c: BaseAudioContext, duty: number): PeriodicWave {
  const real = new Float32Array(24);
  const imag = new Float32Array(24);
  for (let n = 1; n < 24; n++) real[n] = (2 / (n * Math.PI)) * Math.sin(n * Math.PI * duty);
  return c.createPeriodicWave(real, imag);
}

function open(c: BaseAudioContext, name: SongName, to: AudioNode): Player {
  const song: Song = songs[name];
  const out = c.createGain();
  const soft = c.createBiquadFilter();
  soft.type = "lowpass";
  soft.frequency.value = 2600;
  out.connect(soft).connect(to);
  const wet = c.createGain();
  const melody = c.createGain();
  const delay = c.createDelay(2);
  const back = c.createGain();
  delay.delayTime.value = song.beat * 0.75;
  back.gain.value = song.echo;
  melody.connect(wet).connect(out);
  wet.connect(delay).connect(back).connect(delay);
  back.connect(out);
  return { name, song, out, wet, melody, wave: pulse(c, song.duty), next: c.currentTime + 0.1 };
}

function tone(c: BaseAudioContext, to: AudioNode, wave: PeriodicWave | null, note: number, at: number, length: number, loud: number, attack: number): void {
  const o = c.createOscillator();
  const g = c.createGain();
  if (wave) o.setPeriodicWave(wave);
  else o.type = "triangle";
  o.frequency.value = hertz(note);
  g.gain.setValueAtTime(0, at);
  g.gain.linearRampToValueAtTime(loud, at + attack);
  g.gain.setTargetAtTime(0, at + Math.max(attack, length * 0.6), length * 0.16);
  o.connect(g).connect(to);
  o.start(at);
  o.stop(at + length * 1.6);
  o.onended = () => g.disconnect();
}

/** Writes one bar of the tune into the future. */
function bar(c: BaseAudioContext, p: Player, n: number): void {
  const { song, next: at } = p;
  const chords = song.chords.split(" ");
  const [, root = "C", minor] = /^([A-G][#b]?)(m?)$/.exec(chords[n % chords.length]!) ?? [];
  const length = song.beat * song.beats;
  const low = pitch(root, 2) < 41 ? pitch(root, 3) : pitch(root, 2);
  const chord = [0, minor ? 3 : 4, 7];
  tone(c, p.out, null, low, at, length, 0.09, 0.05);
  for (const step of chord) tone(c, p.out, p.wave, low + 12 + step, at, length * 1.1, 0.009, length * 0.35);
  [...song.arp].forEach((x, i) => {
    if (x === ".") return;
    const k = Number(x);
    tone(c, p.wet, p.wave, low + 12 + chord[k % 3]! + 12 * Math.floor(k / 3), at + (i * song.beat) / 2, song.beat * 0.9, 0.022, 0.012);
  });
  [...(song.drum ?? "")].forEach((x, i) => x === "x" && tone(c, p.out, null, 33, at + (i * song.beat) / 2, 0.16, 0.13, 0.005));
  if (Math.floor(n / chords.length) % 2 === 0) {
    let on = at;
    for (const note of song.lead.split("|")[n % chords.length]!.trim().split(" ")) {
      const [name = "-", beats] = note.split("/");
      const lasts = Number(beats) * song.beat;
      if (name !== "-") tone(c, p.melody, p.wave, pitch(name.slice(0, -1), Number(name.slice(-1))), on, lasts, 0.034, 0.05);
      on += lasts;
    }
  }
  p.next += length;
}

function close(c: BaseAudioContext, p: Player): void {
  p.out.gain.setTargetAtTime(0, c.currentTime, 0.4);
  setTimeout(() => p.out.disconnect(), 3000);
}

function tick(): void {
  // A browser allows sounds only after the first click or key. A page that
  // nobody is looking at stays silent.
  const quiet = !wanted || !hasMusic() || document.hidden || !navigator.userActivation?.hasBeenActive;
  if (quiet && !player) return;
  const c = audio();
  if (player && (quiet || player.name !== wanted?.name)) {
    // Someone who is only passing by does not start a tune at each step.
    if (!quiet && Date.now() - changedAt < 500) return;
    close(c, player);
    player = null;
  }
  if (quiet || !wanted) return;
  if (c.state !== "running") {
    void c.resume();
    return;
  }
  if (!player) {
    player = open(c, wanted.name, c.destination);
    player.out.gain.value = 0;
    player.melody.gain.value = wanted.busy ? 0 : 1;
  }
  player.out.gain.setTargetAtTime(player.song.level * (wanted.busy ? 0.6 : 1), c.currentTime, 0.8);
  player.melody.gain.setTargetAtTime(wanted.busy ? 0 : 1, c.currentTime, 0.5);
  if (player.next < c.currentTime) player.next = c.currentTime + 0.1; // the page was asleep
  while (player.next < c.currentTime + 1) {
    const n = bars.get(player.name) ?? 0;
    bar(c, player, n);
    bars.set(player.name, n + 1);
  }
}

/** Tells the music where the player is. */
export function listen(place: Place): void {
  const world = typeof place === "string" ? 0 : Math.min(6, Math.max(1, place.world));
  const name = typeof place === "string" ? place : (`world${world}` as SongName);
  if (wanted?.name !== name) changedAt = Date.now();
  wanted = { name, busy: typeof place !== "string" && place.busy };
  timer ||= window.setInterval(tick, 200);
}
