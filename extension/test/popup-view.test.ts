import { test } from 'node:test';
import assert from 'node:assert/strict';
import { editLinks, notePreview, syncLine } from '../src/popup-view.ts';

const t = () => '10:42';

test('sync is one line, expanded only when the user must act', () => {
  assert.deepEqual(syncLine({ status: 'ok', lastSyncAt: '2026-12-31T10:42:00Z', version: 5, bookmarks: 3, folders: 1 }, t),
    { line: 'Up to date · 10:42', expanded: false });
  assert.deepEqual(syncLine({ status: 'ok' }, t), { line: 'Ready', expanded: false });
  assert.deepEqual(syncLine({ status: 'unconfigured' }, t), { line: 'Not set up', expanded: false });
  assert.deepEqual(syncLine({ status: 'choice', reason: 'conflict' }, t), { line: 'Choose which bookmarks to keep', expanded: true });
  assert.deepEqual(syncLine({ status: 'key-rejected' }, t), { line: 'Device key not accepted', expanded: true });
  assert.deepEqual(syncLine({ status: 'error', message: 'down', lastSyncAt: '2026-12-31T10:42:00Z' }, t), { line: 'Sync failed · 10:42', expanded: false });
  assert.deepEqual(syncLine({ status: 'ok', running: true }, t), { line: 'Syncing…', expanded: false });
  assert.deepEqual(syncLine(undefined, t), { line: 'Not set up', expanded: false });
});

test('a long note is cut to its first lines, then at a word', () => {
  assert.deepEqual(notePreview('short note'), { text: 'short note', truncated: false });
  const lines = Array.from({ length: 20 }, (_, i) => `line ${i + 1}`).join('\n');
  assert.deepEqual(notePreview(lines), { text: 'line 1\nline 2\nline 3\nline 4', truncated: true });
  const long = 'word '.repeat(100).trim();
  const p = notePreview(long);
  assert.ok(p.truncated && p.text.length <= 280 && !p.text.endsWith(' ') && p.text.endsWith('word'), p.text);
  assert.deepEqual(notePreview(''), { text: '', truncated: false });
  assert.deepEqual(notePreview('a\nb\nc\nd'), { text: 'a\nb\nc\nd', truncated: false }, 'exactly four lines is whole');
});

test('edit links open the page view, ready to type', () => {
  assert.deepEqual(editLinks('https://wm.example', 7, true), {
    note: { label: 'Edit note', href: 'https://wm.example/pages/7?edit=note' },
    tags: { label: 'Edit tags', href: 'https://wm.example/pages/7?edit=tags' },
  });
  assert.equal(editLinks('https://wm.example', 7, false).note.label, 'Add note');
});
