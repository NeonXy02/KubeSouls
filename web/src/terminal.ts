import { FitAddon } from "@xterm/addon-fit";
import { type ITheme, Terminal } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";
import { socketURL } from "./api";
import { t } from "./i18n";
import { isCalm } from "./motion";
import { color } from "./skin";

const TOO_MANY = 4001;
const FAILED = 4002;

const names = [
  "black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
  "brightBlack", "brightRed", "brightGreen", "brightYellow", "brightBlue", "brightMagenta", "brightCyan", "brightWhite",
] as const;

/** The 16 colors that the shell, kubectl and vi use, from the skin. */
function theme(): ITheme {
  const ansi = color("--ansi").split(/\s+/);
  return {
    background: color("--term"),
    foreground: color("--term-text"),
    cursor: color("--term-cursor"),
    cursorAccent: color("--term"),
    selectionBackground: `${color("--term-cursor")}55`,
    ...Object.fromEntries(names.map((name, i) => [name, ansi[i]])),
  };
}

/** Opens a terminal connected to the toolbox. F6 leaves it: Tab belongs to the shell. */
export function openTerminal(container: HTMLElement, leave: () => void): { focus(): void; close(): void } {
  const term = new Terminal({
    cursorBlink: !isCalm(),
    fontFamily: "ui-monospace, Menlo, Consolas, monospace",
    fontSize: 14,
    lineHeight: 1.2,
    scrollback: 5000,
    cursorInactiveStyle: "outline",
    // Whatever the theme, the text stays readable.
    minimumContrastRatio: 4.5,
    // Bold black must stay black: it is the mode of vi, on yellow.
    drawBoldTextInBrightColors: false,
    theme: theme(),
  });
  const fit = new FitAddon();
  term.loadAddon(fit);
  term.open(container);

  let ws: WebSocket | null = null;
  const encoder = new TextEncoder();
  const sendSize = (): void => {
    if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ cols: term.cols, rows: term.rows }));
  };
  const connect = (): void => {
    const socket = new WebSocket(socketURL("/ws/terminal"));
    ws = socket;
    socket.binaryType = "arraybuffer";
    socket.onopen = sendSize;
    socket.onmessage = (e: MessageEvent<ArrayBuffer>) => term.write(new Uint8Array(e.data));
    socket.onclose = (e) => {
      ws = null;
      const key = e.code === TOO_MANY ? "terminal.tooMany" : e.code === FAILED ? "terminal.failed" : "terminal.closed";
      term.write(`\r\n\x1b[33m${t(key)}\x1b[0m\r\n`);
    };
  };
  term.onData((data) => {
    if (ws?.readyState === WebSocket.OPEN) ws.send(encoder.encode(data));
    else if (!ws && data === "\r") connect();
  });
  term.onResize(sendSize);
  term.attachCustomKeyEventHandler((e) => {
    if (e.key !== "F6") return true;
    if (e.type === "keydown") {
      e.preventDefault();
      e.stopPropagation();
      leave();
    }
    return false;
  });
  const observer = new ResizeObserver(() => fit.fit());
  observer.observe(container);
  fit.fit();
  connect();
  return {
    focus: () => term.focus(),
    close: () => {
      observer.disconnect();
      if (ws) ws.onclose = null;
      ws?.close();
      term.dispose();
    },
  };
}
