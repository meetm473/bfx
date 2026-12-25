export interface Info {
  version: string;
  advertise_url: string;
  root: string;
  max_upload_bytes: number;
}

export interface Upload {
  name: string;
  size: number;
}

async function requestJson<T>(
  fetchFn: typeof fetch,
  url: string,
  init?: RequestInit
): Promise<T> {
  const res = await fetchFn(url, init);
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

export async function fetchBrowse(
  fetchFn: typeof fetch = fetch
): Promise<Upload[]> {
  return requestJson<Upload[]>(fetchFn, '/api/browse');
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
