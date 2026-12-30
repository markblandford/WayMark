// Capturing a page: a small screenshot of the visible part in two sizes (made
// here, so the full screenshot never leaves the browser), its main text via
// Mozilla's Readability, and the upload. Browser-free: the browser parts are
// injected, so every path is tested with node:test.
import type { CaptureUpload, Result } from './api.ts';

export const IMAGE_WIDTH = 500;
export const THUMB_WIDTH = 160;
export const IMAGE_MAX = 200_000;
export const THUMB_MAX = 50_000;
export const TEXT_MAX = 200_000; // bytes of UTF-8
export const QUALITY = 0.8;
export const SMALLER_QUALITY = 0.6;

export type ImageType = 'image/webp' | 'image/jpeg';

/** What runs in the page: its title, and Readability's excerpt and text. */
export type Extracted = { title: string; excerpt: string; text: string };

/** The tab being captured. */
export type CaptureTab = { id: number; windowId: number; url: string; title: string };

export type CaptureDeps = {
  /** The visible part of the window's active tab, as a PNG data URL. */
  screenshot(windowId: number): Promise<string>;
  /** Scales an image to width (keeping its proportions) and encodes it. The
   *  returned Blob's type is what the browser actually produced. */
  encode(dataUrl: string, width: number, type: ImageType, quality: number): Promise<Blob>;
  extract(tabId: number): Promise<Extracted>;
  upload(c: CaptureUpload): Promise<Result<{ pageId: number; kind: string }>>;
};

export type CaptureOutcome =
  | { kind: 'ok'; pageId: number }
  | { kind: 'failed'; message: string; notNeeded?: boolean; noPage?: boolean };

/** Collapses whitespace and cuts to max bytes of UTF-8, at a character boundary. */
export function cutText(s: string, max = TEXT_MAX): string {
  const t = s.replace(/\s+/g, ' ').trim();
  const bytes = new TextEncoder().encode(t);
  if (bytes.length <= max) return t;
  let end = max;
  while (end > 0 && (bytes[end]! & 0xc0) === 0x80) end--; // don't split a character
  return new TextDecoder().decode(bytes.subarray(0, end));
}

/** Both images, as WebP if the browser can encode it (else JPEG for both),
 *  re-encoded once at lower quality if over the limit. */
export async function makeImages(deps: Pick<CaptureDeps, 'encode'>, dataUrl: string): Promise<{ image: Blob; thumb: Blob } | string> {
  let type: ImageType = 'image/webp';
  let image = await deps.encode(dataUrl, IMAGE_WIDTH, type, QUALITY);
  if (image.type !== 'image/webp') {
    type = 'image/jpeg';
    image = await deps.encode(dataUrl, IMAGE_WIDTH, type, QUALITY);
  }
  if (image.size > IMAGE_MAX) image = await deps.encode(dataUrl, IMAGE_WIDTH, type, SMALLER_QUALITY);
  let thumb = await deps.encode(dataUrl, THUMB_WIDTH, type, QUALITY);
  if (thumb.size > THUMB_MAX) thumb = await deps.encode(dataUrl, THUMB_WIDTH, type, SMALLER_QUALITY);
  if (image.type !== type || thumb.type !== type) return 'This browser can’t encode WebP or JPEG images.';
  if (image.size > IMAGE_MAX || thumb.size > THUMB_MAX) return 'The screenshot is too large, even at lower quality.';
  return { image, thumb };
}

/** Captures the tab and uploads it. Never throws. */
export async function capturePage(deps: CaptureDeps, tab: CaptureTab, kind: 'click' | 'auto'): Promise<CaptureOutcome> {
  let dataUrl: string;
  try {
    dataUrl = await deps.screenshot(tab.windowId);
  } catch (err) {
    return { kind: 'failed', message: `Couldn’t take a screenshot (${errMsg(err)}).` };
  }
  let images: { image: Blob; thumb: Blob } | string;
  try {
    images = await makeImages(deps, dataUrl);
  } catch (err) {
    return { kind: 'failed', message: `Couldn’t make the images (${errMsg(err)}).` };
  }
  if (typeof images === 'string') return { kind: 'failed', message: images };

  // Text is best effort: a page Readability can't read still gets its images.
  let ex: Extracted = { title: tab.title, excerpt: '', text: '' };
  try {
    ex = await deps.extract(tab.id);
  } catch {
    // e.g. a page the browser doesn't allow scripts in
  }
  const r = await deps.upload({
    url: tab.url,
    kind,
    title: (ex.title || tab.title).slice(0, 1000),
    excerpt: ex.excerpt.replace(/\s+/g, ' ').trim().slice(0, 2000),
    text: cutText(ex.text),
    ...images,
  });
  switch (r.kind) {
    case 'ok':
      return { kind: 'ok', pageId: r.value.pageId };
    case 'unauthorized':
      return { kind: 'failed', message: 'The device key wasn’t accepted. Create a new key on the Devices page.' };
    case 'rejected':
      return { kind: 'failed', message: r.message, notNeeded: r.status === 409, noPage: r.status === 404 };
    case 'unreachable':
      return { kind: 'failed', message: r.message };
    default:
      return { kind: 'failed', message: 'Unexpected answer from the server.' };
  }
}

function errMsg(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

/** Runs inside the page (injected after Readability.js): its title, and the
 *  main content of a copy of the document. Must be self-contained. */
export function extractInPage(): Extracted {
  const R = (globalThis as unknown as { Readability?: new (doc: Document) => { parse(): { excerpt?: string; textContent?: string } | null } }).Readability;
  let article: { excerpt?: string; textContent?: string } | null = null;
  try {
    if (R) article = new R(document.cloneNode(true) as Document).parse();
  } catch {
    article = null;
  }
  return { title: document.title, excerpt: article?.excerpt ?? '', text: article?.textContent ?? '' };
}
