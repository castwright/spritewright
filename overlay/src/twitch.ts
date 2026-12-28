// The panel's way to the relay when it's a Twitch extension. Its files come from
// Twitch, so the relay is another site: every request carries the token Twitch
// signed, which says who's looking and on which channel.

interface Ext {
  onAuthorized(hear: (auth: { token: string }) => void): void;
  actions: { requestIdShare(): void };
}

export interface Twitch {
  ask(path: string, init?: RequestInit): Promise<Response>;
  /** share opens Twitch's own prompt. A yes reloads the page or brings a new token. */
  share(): void;
}

/** onTwitch connects to Twitch. fresh hears about each token, and there's a new one every so often. */
export function onTwitch(relay: string, fresh: () => void): Twitch {
  const ext = (window as { Twitch?: { ext?: Ext } }).Twitch?.ext;
  if (!ext) throw new Error("Twitch's part of the page didn't load");
  let token = "";
  ext.onAuthorized((auth) => {
    token = auth.token;
    fresh();
  });
  return {
    ask: (path, init = {}) => fetch(`${relay}/ext/${path}`, { ...init, headers: { ...init.headers, Authorization: `Bearer ${token}` } }),
    share: () => ext.actions.requestIdShare(),
  };
}
