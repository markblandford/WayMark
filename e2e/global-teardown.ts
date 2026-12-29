import { rmSync } from 'node:fs';
import { join } from 'node:path';

// Removes the run's test database (and its -wal/-shm files) once all tests
// and the web server have finished.
export default function globalTeardown(): void {
  rmSync(join(import.meta.dirname, '.data'), { recursive: true, force: true });
}
