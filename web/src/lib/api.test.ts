import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  clearSession,
  fetchInfo,
  generatePasscode,
  heartbeatGenerator,
  getSession,
  setSession,
  uploadFile,
  verifyPasscode
} from './api';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status });
}

describe('fetchInfo', () => {
  it('parses the info response', async () => {
    const fake = vi.fn<typeof fetch>(async () =>
      jsonResponse({
        advertise_url: 'http://192.168.1.10:6173/upload',
        root: '/home/user/bfx/data',
        max_upload_bytes: 20971520,
        pass_required: true
      })
    );
    await expect(fetchInfo(fake as typeof fetch)).resolves.toMatchObject({
      advertise_url: 'http://192.168.1.10:6173/upload',
      max_upload_bytes: 20971520,
      pass_required: true
    });
    expect(fake.mock.calls[0][0]).toBe('/api/info');
  });

  it('throws on error status', async () => {
    const fake = vi.fn(async () => new Response('', { status: 500 }));
    await expect(fetchInfo(fake as typeof fetch)).rejects.toThrow('HTTP 500');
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

function stubStorage(): void {
  const data = new Map<string, string>();
  vi.stubGlobal('localStorage', {
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => data.set(key, value),
    removeItem: (key: string) => data.delete(key)
  });
}

function futureISO(): string {
  return new Date(Date.now() + 30 * 60 * 1000).toISOString();
}

describe('pass session', () => {
  afterEach(() => {
    clearSession();
    vi.unstubAllGlobals();
  });

  it('sends the session token as a Bearer header', async () => {
    stubStorage();
    setSession({ token: 'tok123', expires_at: futureISO() });
    const fake = vi.fn<typeof fetch>(async () => jsonResponse({ status: 'ok' }));
    await fetchInfo(fake as typeof fetch);
    const init = fake.mock.calls[0][1] as RequestInit;
    expect((init.headers as Headers).get('Authorization')).toBe('Bearer tok123');
  });

  it('sends nothing for an expired stored session', async () => {
    stubStorage();
    setSession({
      token: 'tok123',
      expires_at: new Date(Date.now() - 1000).toISOString()
    });
    expect(getSession()).toBeNull();
    const fake = vi.fn<typeof fetch>(async () => jsonResponse({ status: 'ok' }));
    await fetchInfo(fake as typeof fetch);
    const init = fake.mock.calls[0][1] as RequestInit;
    expect((init.headers as Headers).get('Authorization')).toBeNull();
  });

  it('clears the session and dispatches unauthorized on 401', async () => {
    stubStorage();
    const dispatch = vi.fn<(event: Event) => boolean>(() => true);
    vi.stubGlobal('window', { dispatchEvent: dispatch });
    setSession({ token: 'tok123', expires_at: futureISO() });
    const fake = vi.fn(async () => new Response('', { status: 401 }));
    await expect(fetchInfo(fake as typeof fetch)).rejects.toThrow('HTTP 401');
    expect(getSession()).toBeNull();
    expect(dispatch).toHaveBeenCalledTimes(1);
    expect((dispatch.mock.calls[0][0] as Event).type).toBe('bfx:unauthorized');
  });

  it('verifyPasscode posts the 6-digit code as JSON', async () => {
    const fake = vi.fn<typeof fetch>(async () =>
      jsonResponse({ session_token: 'tok123', expires_at: futureISO() })
    );
    await expect(verifyPasscode('012345', fake as typeof fetch)).resolves.toMatchObject({
      session_token: 'tok123'
    });
    expect(fake.mock.calls[0][0]).toBe('/api/passcode/verify');
    const init = fake.mock.calls[0][1] as RequestInit;
    expect(init.method).toBe('POST');
    expect(JSON.parse(init.body as string)).toEqual({ passcode: '012345' });
  });

  it('sends a stable X-Device-Id header on every request', async () => {
    const fake = vi.fn<typeof fetch>(async () => jsonResponse({ status: 'ok' }));
    await fetchInfo(fake as typeof fetch);
    await fetchInfo(fake as typeof fetch);
    const first = (fake.mock.calls[0][1] as RequestInit).headers as Headers;
    const second = (fake.mock.calls[1][1] as RequestInit).headers as Headers;
    const deviceId = first.get('X-Device-Id');
    expect(deviceId).toMatch(/^[A-Za-z0-9_-]{8,64}$/);
    expect(second.get('X-Device-Id')).toBe(deviceId);
  });

  it('generatePasscode posts to the passcode endpoint', async () => {
    const fake = vi.fn<typeof fetch>(async () =>
      jsonResponse({ passcode: '012345', session_token: 'tok123', expires_at: futureISO() })
    );
    await expect(generatePasscode(fake as typeof fetch)).resolves.toMatchObject({
      passcode: '012345'
    });
    expect(fake.mock.calls[0][0]).toBe('/api/passcode');
    expect((fake.mock.calls[0][1] as RequestInit).method).toBe('POST');
  });

  it('heartbeatGenerator posts to the heartbeat endpoint', async () => {
    const fake = vi.fn<typeof fetch>(async () =>
      jsonResponse({ expires_at: futureISO() })
    );
    await expect(heartbeatGenerator(fake as typeof fetch)).resolves.toMatchObject({
      expires_at: expect.any(String)
    });
    expect(fake.mock.calls[0][0]).toBe('/api/passcode/heartbeat');
    expect((fake.mock.calls[0][1] as RequestInit).method).toBe('POST');
  });
});
