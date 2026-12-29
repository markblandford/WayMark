// Shared rendering for the popup and options page.
import { describe } from './status.ts';
import type { State } from './sync.ts';

export function $(id: string): HTMLElement {
  const el = document.getElementById(id);
  if (!el) throw new Error(`missing #${id}`);
  return el;
}

/** Fills the status block (#status-headline, #status-detail) and shows the
 *  buttons that apply to the state. */
export function renderStatus(state: State | undefined): void {
  const v = describe(state ?? { status: 'unconfigured' });
  $('status-headline').textContent = v.headline;
  $('status-detail').textContent = v.detail ?? '';
  $('status').dataset.badge = v.badge ? v.badge.text : '';
  $('sync-now').hidden = !v.canSyncNow;
  $('choose-waymark').hidden = !v.canChoose;
  $('choose-mine').hidden = !v.canChoose;
}
