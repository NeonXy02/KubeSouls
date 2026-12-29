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
