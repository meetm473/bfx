export interface Info {
  advertise_url: string;
  root: string;
  max_upload_bytes: number;
  pass_required: boolean;
}

export interface Upload {
  name: string;
  size: number;
}

export interface PassSession {
  token: string;
  expires_at: string;
}

export interface SessionInfo {
  valid: boolean;
  expires_at: string;
}

export interface PassGrant {
  session_token: string;
  expires_at: string;
}

export interface GeneratedPass extends PassGrant {
  passcode: string;
}

export interface GeneratorLease {
  expires_at: string;
}

const SESSION_KEY = 'bfx-pass-session';
const DEVICE_KEY = 'bfx-device-id';
let memoryDeviceId: string | null = null;

function newDeviceId(): string {
  try {
    if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
      return crypto.randomUUID();
    }
  } catch {
    // fall through to random bytes
  }
  const buf = new Uint8Array(16);
  crypto.getRandomValues(buf);
  return [...buf].map((b) => b.toString(16).padStart(2, '0')).join('');
}

export function getDeviceId(): string {
  if (memoryDeviceId) {
    return memoryDeviceId;
  }
  const stored = storage()?.getItem(DEVICE_KEY);
  if (stored && /^[A-Za-z0-9_-]{8,64}$/.test(stored)) {
    memoryDeviceId = stored;
    return stored;
  }
  memoryDeviceId = newDeviceId();
  try {
    storage()?.setItem(DEVICE_KEY, memoryDeviceId);
  } catch {
    return memoryDeviceId;
  }
  return memoryDeviceId;
}

function storage(): Storage | null {
  try {
    return typeof localStorage === 'undefined' ? null : localStorage;
  } catch {
    return null;
  }
}

export function getSession(): PassSession | null {
  const raw = storage()?.getItem(SESSION_KEY);
  if (!raw) {
    return null;
  }
  try {
    const parsed = JSON.parse(raw) as PassSession;
    if (!parsed.token || !parsed.expires_at) {
      return null;
    }
    if (Date.parse(parsed.expires_at) <= Date.now()) {
      return null;
    }
    return parsed;
  } catch {
    return null;
  }
}

export function setSession(session: PassSession): void {
  try {
    storage()?.setItem(SESSION_KEY, JSON.stringify(session));
  } catch {
    return;
  }
}

export function clearSession(): void {
  try {
    storage()?.removeItem(SESSION_KEY);
  } catch {
    return;
  }
}

function onUnauthorized(): void {
  clearSession();
  try {
    if (typeof window !== 'undefined' && typeof window.dispatchEvent === 'function') {
      window.dispatchEvent(new Event('bfx:unauthorized'));
    }
  } catch {
    return;
  }
}

async function requestJson<T>(
  fetchFn: typeof fetch,
  url: string,
  init?: RequestInit
): Promise<T> {
  const headers = new Headers(init?.headers);
  if (!headers.has('X-Device-Id')) {
    headers.set('X-Device-Id', getDeviceId());
  }
  const session = getSession();
  if (session && !headers.has('Authorization')) {
    headers.set('Authorization', `Bearer ${session.token}`);
  }
  const res = await fetchFn(url, { ...init, headers });
  if (res.status === 401) {
    onUnauthorized();
  }
  if (!res.ok) {
    throw new Error(`HTTP ${res.status}`);
  }
  return (await res.json()) as T;
}

export async function fetchInfo(
  fetchFn: typeof fetch = fetch
): Promise<Info> {
  return requestJson<Info>(fetchFn, '/api/info');
}

export async function fetchSession(
  fetchFn: typeof fetch = fetch
): Promise<SessionInfo> {
  return requestJson<SessionInfo>(fetchFn, '/api/session');
}

export async function verifyPasscode(
  code: string,
  fetchFn: typeof fetch = fetch
): Promise<PassGrant> {
  return requestJson<PassGrant>(fetchFn, '/api/passcode/verify', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ passcode: code })
  });
}

export async function generatePasscode(
  fetchFn: typeof fetch = fetch
): Promise<GeneratedPass> {
  return requestJson<GeneratedPass>(fetchFn, '/api/passcode', { method: 'POST' });
}

export async function heartbeatGenerator(
  fetchFn: typeof fetch = fetch
): Promise<GeneratorLease> {
  return requestJson<GeneratorLease>(fetchFn, '/api/passcode/heartbeat', { method: 'POST' });
}

export async function uploadFile(
  file: File,
  fetchFn: typeof fetch = fetch
): Promise<Upload> {
  const form = new FormData();
  form.append('file', file);
  return requestJson<Upload>(fetchFn, '/api/upload', {
    method: 'POST',
    body: form
  });
}
