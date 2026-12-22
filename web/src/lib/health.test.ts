import { describe, expect, it, vi } from 'vitest';
import { fetchHealth } from './health';

describe('fetchHealth', () => {
  it('returns ok status', async () => {
    const fake = vi.fn(
      async () =>
        new Response(JSON.stringify({ status: 'ok' }), { status: 200 })
    );
    await expect(fetchHealth(fake as typeof fetch)).resolves.toBe('ok');
  });

  it('returns unavailable on error status', async () => {
    const fake = vi.fn(async () => new Response('', { status: 500 }));
    await expect(fetchHealth(fake as typeof fetch)).resolves.toBe(
      'unavailable'
    );
  });

  it('returns unavailable on fetch failure', async () => {
    const fake = vi.fn(async () => {
      throw new Error('offline');
    });
    await expect(fetchHealth(fake as typeof fetch)).resolves.toBe(
      'unavailable'
    );
  });
});
