import type { PodState } from "./types";

/** One symbol for each state, so that color is never the only signal. */
export const symbols: Record<PodState, string> = {
  pending: "z",
  imagePull: "?",
  running: "»",
  notReady: "…",
  crashLoop: "↻",
  oomKilled: "✸",
  error: "✕",
  completed: "✓",
  terminating: "~",
};

/** The name of a pod on the stage, where neighbours must not cover each other. The page has the full name. */
export const short = (name: string): string => (name.length > 12 ? `${name.slice(0, 5)}…${name.slice(-5)}` : name);
