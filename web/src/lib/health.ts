export async function fetchHealth(
  fetchFn: typeof fetch = fetch
): Promise<string> {
  try {
    const res = await fetchFn('/healthz');
    if (!res.ok) {
      return 'unavailable';
    }
    const data = (await res.json()) as { status?: string };
    return data.status ?? 'unavailable';
  } catch {
    return 'unavailable';
  }
}
