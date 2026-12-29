export interface Text {
  it: string;
  en: string;
}

export interface Check {
  type:
    | "podsReady"
    | "endpointsReady"
    | "httpGet"
    | "rolloutComplete"
    | "jobComplete"
    | "claimBound"
    | "claimBindable"
    | "policyAllows"
    | "disruptionsAllowed"
    | "accessAllowed"
    | "serviceRoutes";
  selector?: string;
  service?: string;
  port?: number;
  targetPort?: number;
  expectStatus?: number;
  min?: number;
  deployment?: string;
  claim?: string;
  pdb?: string;
  serviceAccount?: string;
  verb?: string;
  resource?: string;
  allowed?: boolean;
  from?: string;
  to?: string;
}

export interface Mission {
  id: string;
  world: number;
  difficulty: number;
  skills: string[];
  estimatedMinutes: number;
  reward: number;
  requires: Feature[];
  title: Text;
  briefing: Text;
  boss: boolean;
  locked: boolean;
  hintCount: number;
  debrief?: { cause: Text; fix: Text; command: string };
  docs?: string;
  shift?: Shift;
  coop?: { phases: number; minutes: number; goal: Text; result?: { stars: number; bestSeconds: number } };
}

export type Side = "host" | "guest";
export type Role = "dev" | "platform";

/** What a player wears: names of collectibles, or "". */
export interface Look {
  hero: string;
  pet: string;
  bit: boolean;
}

export interface Player {
  name: string;
  look: Look;
  role: Role | "";
  ready: boolean;
  online: boolean;
}

export interface Say {
  id: number;
  from: Side;
  kind: "look" | "turn" | "done";
  pod?: string;
  at: number;
}

export interface Room {
  host: Player;
  guest?: Player;
  incident: string;
  playing: boolean;
  /** The host plays both roles. */
  alone: boolean;
  lostAt?: number;
  /** The host has to decide how to go on without the guest. */
  asking: boolean;
  said: Say[];
}

/** The way to the room of a friend. */
export interface Link {
  status: "checking" | "confirm" | "changed" | "waiting" | "joined" | "lost" | "failed";
  error?: LinkError;
  address: string;
  name: string;
  code?: string;
  oldHost?: string;
  hostVersion?: string;
  myVersion?: string;
  update?: Side;
  retry?: number;
}

export type LinkError =
  | "unreachable" | "noport" | "notgame" | "certificate" | "closed" | "version" | "password" | "throttled"
  | "refused" | "removed" | "busy" | "invalid" | "session" | "ended";

export interface Coop {
  name: string;
  address: string;
  side: Side | "";
  host: { code: string; lan?: string; forward: boolean; knock?: string; players: { name: string; seen: number }[] };
  link?: Link;
  room?: Room;
  incident?: Mission;
}

/** A task of the current phase of a game for two. */
export interface Task {
  id: string;
  role: Role;
  title: Text;
  goals: Check[];
  checks: boolean[];
  done: boolean;
  hints: Text[];
  hintCount: number;
}

export interface CoopGame {
  game: string;
  phase: number;
  phases: Text[];
  total: number;
  tasks: Task[];
  goal: { title: Text; goals: Check[]; checks: boolean[] };
  stableSince?: number;
  stableFor: number;
  held: boolean;
  hints: number;
}

/** What the co-op page asks once. */
export interface CoopPage {
  incidents: Mission[];
  levels: OnCall["levels"];
}

export type Area = "compute" | "config" | "delivery" | "networking" | "security" | "storage";

/** What a mission of the On-Call Mode has more. */
export interface Shift {
  code: string;
  services: string[];
  areas: Area[];
  faults: number;
  liars: number;
  minutes: number;
  result?: { stars: number; bestSeconds: number };
  lessons?: { service: string; fault: string; debrief: NonNullable<Mission["debrief"]>; docs: string }[];
}

export interface OnCall {
  open: boolean;
  levels: { difficulty: number; faults: number; services: number; liars: number; minutes: number }[];
  /** Missing when the player has removed it. */
  daily?: Mission;
  offers: Mission[];
  date?: string;
}

export type Feature = "storageClass" | "metricsServer" | "networkPolicy";

export type PodState =
  | "pending"
  | "imagePull"
  | "running"
  | "notReady"
  | "crashLoop"
  | "oomKilled"
  | "error"
  | "completed"
  | "terminating";

export interface Pod {
  name: string;
  state: PodState;
  reason: string;
  ready: boolean;
  restarts: number;
  warning?: string;
}

export interface Workload {
  name: string;
  kind: string;
  ready: number;
  want: number;
  warning?: string;
}

export interface Power {
  id: "readiness-shield" | "hpa-overdrive" | "liveness-respawn";
  used: boolean;
  until?: number;
  auto: boolean;
}

export interface Signals {
  latencyMs: number;
  perMinute: number;
  errorsPct: number;
  saturation: number;
  samples: number;
}

export interface State {
  now: number;
  mission: {
    phase: "booting" | "idle" | "starting" | "active" | "completed" | "failed" | "stopping";
    notice?: "inactive" | "setupFailed" | "resetFailed";
    missionId?: string;
    startedAt?: number;
    hints: Text[];
    goals: Check[];
    checks: boolean[];
    hidden: number;
    budget?: number;
    powers: Power[];
    simulated?: Feature;
    coop?: CoopGame;
    earned?: {
      stars: number;
      noHints: boolean;
      inTime: boolean;
      seconds: number;
      millicores: number;
      xp: number;
      pack: boolean;
    };
  };
  preflight: Record<Feature, "yes" | "no" | "unknown">;
  world: { pods: Pod[]; services: { name: string; endpoints: number }[]; workloads: Workload[] };
  signals?: Signals;
  shift?: Mission;
  coop: Coop;
  profile: {
    xp: number;
    rank: number;
    nextRankXp: number;
    millicores: number;
    results: Record<string, { stars: number; bestSeconds: number }>;
    upgrades: string[];
    achievements: AchievementId[];
    shifts: number;
    packs: number;
    collection: Record<string, number>;
  };
}

export type SkinId = "skin-crt" | "skin-distroless" | "skin-monolith" | "skin-friday";

export type UpgradeId =
  | "alias-pack"
  | "sidecar-bit"
  | "codex"
  | "diff-lens"
  | "readiness-shield"
  | "liveness-respawn"
  | "event-radar"
  | "hpa-overdrive"
  | "golden-signals"
  | "time-machine"
  | "priority-vip"
  | SkinId;

export type AchievementId =
  | "hello-world"
  | "hydra"
  | "baron"
  | "it-was-dns"
  | "lich"
  | "reaper"
  | "chaos"
  | "no-force"
  | "no-hints"
  | "five-nines"
  | "sub-minute"
  | "world-class"
  | "perfectionist"
  | "first-purchase"
  | "platform-team"
  | "capex"
  | "one-core"
  | "on-call"
  | "daily-standup"
  | "root-cause"
  | "pager-duty"
  | "first-pull"
  | "full-registry"
  | "friday-deployer"
  | "night-shift"
  | "works-on-latest"
  | "one-percent"
  | "second-life"
  | "blameless"
  | "overtime";

export interface Achievement {
  id: AchievementId;
  secret: boolean;
}

export interface Upgrade {
  id: UpgradeId;
  price: number;
}

export interface Change {
  object: string;
  kind: "added" | "removed" | "changed";
  path?: string;
  from?: string;
  to?: string;
}

export type CollectibleId =
  | "floppy"
  | "mug"
  | "cable"
  | "sticky"
  | "pizza"
  | "tab"
  | "plant"
  | "usb"
  | "badge"
  | "pager"
  | "alarm"
  | "runbook"
  | "compass"
  | "crystal"
  | "lava-lamp"
  | "server"
  | "gold-nine"
  | "bonfire"
  | "sword"
  | "gold-yaml"
  | "hero-hoodie"
  | "hero-hiviz"
  | "hero-santa"
  | "hero-wizard"
  | "hero-ninja"
  | "hero-astronaut"
  | "hero-viking"
  | "hero-robot"
  | "hero-knight"
  | "pet-bat-blue"
  | "pet-slime"
  | "pet-ghost"
  | "pet-duck"
  | "pet-crab"
  | "pet-cloud"
  | "pet-bee"
  | "pet-mimic"
  | "pet-dragon";

export interface Collectible {
  id: CollectibleId;
  kind: "relic" | "hero" | "pet";
  rarity: "common" | "rare" | "legendary";
}

/** One of the cards of a pack. */
export interface Card {
  id: CollectibleId;
  new: boolean;
  millicores: number;
}
