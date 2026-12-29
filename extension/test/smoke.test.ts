import { test } from 'node:test';
import assert from 'node:assert/strict';
import { VERSION } from '../src/version.ts';

test('runs TypeScript sources directly', () => {
  assert.match(VERSION, /^\d+\.\d+\.\d+$/);
});
