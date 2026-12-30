const KEY = "kubesouls.mute";

/** A note: start in seconds, frequency in hertz, length in seconds. */
type Note = [at: number, hertz: number, length: number];

// Short and quiet, made here by the browser: there are no audio files. Every
// sound goes with something that the page also shows.
const sounds = {
  start: [[0, 330, 0.09], [0.1, 440, 0.12]],
  good: [[0, 660, 0.08], [0.08, 880, 0.12]],
  bad: [[0, 300, 0.1], [0.1, 220, 0.16]],
  stumble: [[0, 160, 0.09]],
  confetti: [[0, 1200, 0.05], [0.05, 900, 0.05], [0.1, 1500, 0.05], [0.15, 700, 0.09]],
  win: [[0, 523, 0.12], [0.12, 659, 0.12], [0.24, 784, 0.12], [0.36, 1047, 0.3]],
  lose: [[0, 392, 0.18], [0.18, 330, 0.18], [0.36, 262, 0.36]],
  coin: [[0, 1319, 0.05], [0.04, 1760, 0.07]],
  tear: [[0, 240, 0.05], [0.04, 420, 0.05], [0.08, 700, 0.05], [0.12, 1100, 0.07]],
  knock: [[0, 196, 0.06], [0.12, 196, 0.06], [0.24, 247, 0.12]],
  join: [[0, 392, 0.1], [0.1, 523, 0.1], [0.2, 659, 0.18]],
  message: [[0, 880, 0.05], [0.07, 1175, 0.08]],
  hand: [[0, 523, 0.06], [0.07, 784, 0.06], [0.14, 1175, 0.14]],
  phase: [[0, 330, 0.1], [0.1, 392, 0.1], [0.2, 494, 0.1], [0.3, 659, 0.26]],
  prize: [[0, 988, 0.08], [0.08, 1319, 0.24]],
} satisfies Record<string, Note[]>;

export type Sound = keyof typeof sounds;

let context: AudioContext | null = null;

export const isMuted = (): boolean => localStorage.getItem(KEY) === "1";

export function toggleMute(): void {
  localStorage.setItem(KEY, isMuted() ? "0" : "1");
  if (!isMuted()) play("good");
}

/** The only audio context of the page. The music shares it. */
export const audio = (): AudioContext => (context ??= new AudioContext());

/** A browser allows sounds only after the first click or key. */
function ready(): AudioContext | null {
  if (isMuted() || !navigator.userActivation?.hasBeenActive) return null;
  void audio().resume();
  return audio();
}

export function play(name: Sound): void {
  const context = ready();
  if (!context) return;
  for (const [at, hertz, length] of sounds[name] as Note[]) {
    const from = context.currentTime + at;
    const tone = context.createOscillator();
    const volume = context.createGain();
    tone.type = "square";
    tone.frequency.value = hertz;
    volume.gain.setValueAtTime(0.035, from);
    volume.gain.exponentialRampToValueAtTime(0.0001, from + length);
    tone.connect(volume).connect(context.destination);
    tone.start(from);
    tone.stop(from + length);
  }
}

export type Ground = "dirt" | "sand";

let noise: AudioBuffer | null = null;
let left = false;

/** One step: a short puff of noise, a little different for each foot. */
export function step(ground: Ground): void {
  const context = ready();
  if (!context) return;
  if (!noise) {
    noise = context.createBuffer(1, context.sampleRate * 0.12, context.sampleRate);
    const data = noise.getChannelData(0);
    // The same value for a few samples: the coarse noise of an old console.
    for (let i = 0; i < data.length; i++) data[i] = i % 6 ? data[i - 1]! : Math.random() * 2 - 1;
  }
  left = !left;
  const from = context.currentTime;
  const puff = context.createBufferSource();
  const tone = context.createBiquadFilter();
  const volume = context.createGain();
  puff.buffer = noise;
  puff.playbackRate.value = left ? 1 : 0.86;
  tone.type = "bandpass";
  tone.Q.value = 0.8;
  tone.frequency.value = (ground === "dirt" ? 420 : 1100) * (left ? 1 : 0.88);
  volume.gain.setValueAtTime(ground === "dirt" ? 0.16 : 0.1, from);
  volume.gain.exponentialRampToValueAtTime(0.0001, from + (ground === "dirt" ? 0.09 : 0.07));
  puff.connect(tone).connect(volume).connect(context.destination);
  puff.start(from);
  puff.stop(from + 0.1);
}

/** Follows someone who walks, and plays a step for each stride. */
export function footsteps(ground: Ground, stride = 52): (x: number, y: number) => void {
  let last: [number, number] | null = null;
  let far = stride * 0.6;
  return (x, y) => {
    if (last) far += Math.hypot(x - last[0], y - last[1]);
    last = [x, y];
    if (far < stride) return;
    far %= stride;
    step(ground);
  };
}
