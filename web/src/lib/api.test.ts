import { describe, expect, it, vi } from 'vitest';
import { fetchBrowse, fetchInfo, uploadFile } from './api';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status });
}

describe('fetchInfo', () => {
  it('parses the info response', async () => {
    const fake = vi.fn<typeof fetch>(async () =>
      jsonResponse({
        version: 'dev',
        advertise_url: 'http://192.168.1.10:8080/upload',
        root: '/home/user/bfx/data',
        max_upload_bytes: 20971520
      })
    );
    await expect(fetchInfo(fake as typeof fetch)).resolves.toMatchObject({
      advertise_url: 'http://192.168.1.10:8080/upload',
      max_upload_bytes: 20971520
    });
    expect(fake.mock.calls[0][0]).toBe('/api/info');
  });

  it('throws on error status', async () => {
    const fake = vi.fn(async () => new Response('', { status: 500 }));
    await expect(fetchInfo(fake as typeof fetch)).rejects.toThrow('HTTP 500');
  });
});

describe('fetchBrowse', () => {
  it('lists the files in the stored folder', async () => {
    const fake = vi.fn<typeof fetch>(async () =>
      jsonResponse([
        { name: 'a.txt', size: 1 },
        { name: 'b.txt', size: 2 }
      ])
    );
    await expect(fetchBrowse(fake as typeof fetch)).resolves.toEqual([
      { name: 'a.txt', size: 1 },
      { name: 'b.txt', size: 2 }
    ]);
    expect(fake.mock.calls[0][0]).toBe('/api/browse');
  });
});

describe('uploadFile', () => {
  it('posts the file as multipart form data', async () => {
    const fake = vi.fn<typeof fetch>(async () => jsonResponse({ name: 'a.txt', size: 2 }, 201));
    await expect(
      uploadFile(new File(['hi'], 'a.txt'), fake as typeof fetch)
    ).resolves.toEqual({ name: 'a.txt', size: 2 });
    const init = fake.mock.calls[0][1] as RequestInit;
    const form = init.body as FormData;
    expect(form.get('file')).toBeInstanceOf(File);
  });
});
