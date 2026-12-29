// Validation of the options page's server URL and device key.

export type Settings = { origin: string; key: string };

export type Parsed<T> = { ok: true; value: T } | { ok: false; error: string };

const LOCAL_HOSTS = new Set(['localhost', '127.0.0.1']);

/** Accepts https URLs, or http for localhost/127.0.0.1. Returns the origin only. */
export function parseServerUrl(input: string): Parsed<string> {
  let url: URL;
  try {
    url = new URL(input.trim());
  } catch {
    return { ok: false, error: 'Enter the full address of your WayMark server, for example https://waymark.example.com' };
  }
  if (url.protocol === 'https:' || (url.protocol === 'http:' && LOCAL_HOSTS.has(url.hostname))) {
    return { ok: true, value: url.origin };
  }
  if (url.protocol === 'http:') {
    return { ok: false, error: 'Remote servers must use https://. Only localhost and 127.0.0.1 may use http://.' };
  }
  return { ok: false, error: 'The server address must start with https://' };
}

const KEY_RE = /^wm_[A-Za-z0-9_-]{43}$/;

export function parseKey(input: string): Parsed<string> {
  const key = input.trim();
  return KEY_RE.test(key)
    ? { ok: true, value: key }
    : { ok: false, error: 'That is not a WayMark device key. Keys start with wm_ and are 46 characters long; create one on the Devices page.' };
}

/**
 * The host permission pattern for an origin. Ports are left out: Firefox does
 * not accept them in match patterns, and a pattern without a port matches any
 * port in both browsers.
 */
export function originPattern(origin: string): string {
  const u = new URL(origin);
  return `${u.protocol}//${u.hostname}/*`;
}
