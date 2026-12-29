import type { Achievement, Card, Change, Collectible, CoopPage, Mission, OnCall, State, Upgrade } from "./types";

export class Unauthorized extends Error {}

export async function login(token: string): Promise<boolean> {
  const res = await fetch("/api/login", { method: "POST", body: JSON.stringify({ token }) });
  if (res.status === 401) return false;
  if (!res.ok) throw new Error(res.statusText);
  return true;
}

async function get<T>(path: string): Promise<T> {
  const res = await fetch(path);
  if (res.status === 401) throw new Unauthorized();
  if (!res.ok) throw new Error(res.statusText);
  return (await res.json()) as T;
}

export const getMissions = (): Promise<Mission[]> => get("/api/missions");
export const getShop = (): Promise<Upgrade[]> => get("/api/shop");
export const getAchievements = (): Promise<Achievement[]> => get("/api/achievements");
export const getOnCall = (): Promise<OnCall> => get("/api/oncall");
export const getCollectibles = (): Promise<Collectible[]> => get("/api/collectibles");
export const getDiff = (): Promise<Change[]> => get("/api/diff");

/** Sends a command. The outcome arrives through the state socket. */
export async function post(path: string): Promise<void> {
  const res = await fetch(path, { method: "POST" });
  if (!res.ok) throw new Error(await res.text());
}

async function send<T>(path: string): Promise<T> {
  const res = await fetch(path, { method: "POST" });
  if (!res.ok) throw new Error(await res.text());
  return (await res.json()) as T;
}

export const openPack = (): Promise<Card[]> => send("/api/packs/open");

// Each change to the page of the On-Call Mode answers with the new page.
const shiftPath = (code: string): string => `/api/oncall/${encodeURIComponent(code.trim())}`;
export const callShifts = (difficulty: number): Promise<OnCall> => send(`/api/oncall/offers?difficulty=${difficulty}`);
export const openShift = (code: string): Promise<OnCall> => send(`${shiftPath(code)}/open`);
export const removeShift = (code: string): Promise<OnCall> => send(`${shiftPath(code)}/remove`);

export const getCoop = (): Promise<CoopPage> => get("/api/coop");

/** The server said no, and the message is the code of the reason. */
export class Refused extends Error {}

async function coop(path: string, body: object): Promise<Response> {
  const res = await fetch(`/api/coop/${path}`, { method: "POST", body: JSON.stringify(body) });
  if (!res.ok) throw new Refused((await res.text()).trim());
  return res;
}
export const sendCoop = async (path: string, body: object): Promise<void> => void (await coop(path, body));
export const askCoop = async <T>(path: string, body: object): Promise<T> => (await (await coop(path, body)).json()) as T;

export function socketURL(path: string): string {
  return `${location.protocol === "https:" ? "wss" : "ws"}://${location.host}${path}`;
}

/** Follows the state of the game, and reconnects by itself. */
export function watchState(onState: (s: State) => void, onConnection: (up: boolean) => void): void {
  let delay = 500;
  const connect = (): void => {
    const ws = new WebSocket(socketURL("/ws/state"));
    ws.onmessage = (e: MessageEvent<string>) => {
      delay = 500;
      onConnection(true);
      onState(JSON.parse(e.data) as State);
    };
    ws.onclose = () => {
      onConnection(false);
      setTimeout(connect, delay);
      delay = Math.min(delay * 2, 8000);
    };
  };
  connect();
}
