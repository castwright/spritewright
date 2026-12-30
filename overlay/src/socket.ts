import { parseCommand, type Command } from "./wire";

/** The socket's URL for a page served by spritewright: same host, /ws unless told otherwise. */
export function socketURL(loc: { protocol: string; host: string }, path = "/ws"): string {
  return `${loc.protocol === "https:" ? "wss:" : "ws:"}//${loc.host}${path}`;
}

/** Wait before reconnect attempt n: 1 s doubling, at most 10 s. */
export function backoff(attempt: number): number {
  return Math.min(1000 * 2 ** attempt, 10_000);
}

export interface SocketOptions {
  url: string;
  onCommand: (cmd: Command) => void;
  /** The server has newer pages or packs than this page loaded. */
  onStale?: () => void;
  onOpen?: () => void;
  onClose?: () => void;
  // Seams for tests.
  WebSocket?: new (url: string) => WebSocket;
  backoff?: (attempt: number) => number;
  setTimeout?: (fn: () => void, ms: number) => unknown;
}

/**
 * connect keeps a socket open to the server, reconnecting on its own. Every
 * connection starts with a snapshot, so nothing is lost across a drop.
 * close() stops it for good.
 */
export function connect(opts: SocketOptions): { close(): void } {
  const WS = opts.WebSocket ?? WebSocket;
  const wait = opts.backoff ?? backoff;
  const later = opts.setTimeout ?? ((fn: () => void, ms: number) => setTimeout(fn, ms));
  let attempt = 0;
  let closed = false;
  let ws: WebSocket | null = null;
  let build: string | undefined; // what this page was loaded from

  const open = () => {
    if (closed) return;
    ws = new WS(opts.url);
    ws.onopen = () => {
      attempt = 0;
      opts.onOpen?.();
    };
    ws.onmessage = (ev: MessageEvent) => {
      const cmd = parseCommand(ev.data);
      if (!cmd) return;
      if (cmd.type === "snapshot" && cmd.build) {
        build ??= cmd.build;
        if (cmd.build !== build) opts.onStale?.();
      }
      opts.onCommand(cmd);
    };
    ws.onclose = () => {
      ws = null;
      opts.onClose?.();
      if (closed) return;
      later(open, wait(attempt++));
    };
  };
  open();

  return {
    close() {
      closed = true;
      ws?.close();
    },
  };
}
