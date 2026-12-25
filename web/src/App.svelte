<script lang="ts">
  import { onMount } from 'svelte';
  import { fetchHealth } from './lib/health';
  import { fetchBrowse, uploadFile, type Upload } from './lib/api';
  import { formatBytes, timestampedName } from './lib/format';

  type Theme = 'light' | 'dark';
  type Health = 'checking' | 'ok' | 'unavailable';

  let health = $state<Health>('checking');
  let theme = $state<Theme>(
    document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light'
  );
  let selectedFile = $state<File | null>(null);
  let previewUrl = $state<string | null>(null);
  let cameraInput = $state<HTMLInputElement | null>(null);
  let galleryInput = $state<HTMLInputElement | null>(null);
  let sending = $state(false);
  let files = $state<Upload[]>([]);
  let expanded = $state(false);
  let loadingFiles = $state(false);
  let status = $state('');
  let statusIsError = $state(false);

  const healthLabel = $derived(
    health === 'ok' ? 'Online' : health === 'checking' ? 'Checking' : 'Offline'
  );

  function storedTheme(): Theme | null {
    try {
      const value = localStorage.getItem('bfx-theme');
      return value === 'dark' || value === 'light' ? value : null;
    } catch {
      return null;
    }
  }

  function applyTheme(next: Theme) {
    theme = next;
    document.documentElement.dataset.theme = next;
  }

  function toggleTheme() {
    const next: Theme = theme === 'dark' ? 'light' : 'dark';
    applyTheme(next);
    try {
      localStorage.setItem('bfx-theme', next);
    } catch {
      return;
    }
  }

  function extensionOf(name: string): string {
    const dot = name.lastIndexOf('.');
    return dot > 0 ? name.slice(dot + 1).toUpperCase().slice(0, 4) : 'FILE';
  }

  function revokePreview() {
    if (previewUrl) {
      URL.revokeObjectURL(previewUrl);
      previewUrl = null;
    }
  }

  function clearSelection() {
    selectedFile = null;
    revokePreview();
    if (cameraInput) {
      cameraInput.value = '';
    }
    if (galleryInput) {
      galleryInput.value = '';
    }
  }

  function onFileChosen(event: Event, source: 'camera' | 'gallery') {
    const input = event.currentTarget as HTMLInputElement;
    const picked = input.files?.[0] ?? null;
    const file =
      picked && source === 'camera'
        ? new File([picked], timestampedName(picked.name), {
            type: picked.type,
            lastModified: picked.lastModified
          })
        : picked;
    revokePreview();
    selectedFile = file;
    if (file && file.type.startsWith('image/')) {
      previewUrl = URL.createObjectURL(file);
    }
    status = '';
    statusIsError = false;
  }

  function storedExpanded(): boolean {
    try {
      return localStorage.getItem('bfx-files-expanded') === 'true';
    } catch {
      return false;
    }
  }

  function persistExpanded(value: boolean) {
    try {
      localStorage.setItem('bfx-files-expanded', String(value));
    } catch {
      return;
    }
  }

  async function loadFiles(showError = true): Promise<boolean> {
    loadingFiles = true;
    try {
      files = await fetchBrowse();
      return true;
    } catch (err) {
      if (showError) {
        status = err instanceof Error ? err.message : 'Could not list files.';
        statusIsError = true;
      }
      return false;
    } finally {
      loadingFiles = false;
    }
  }

  async function toggleFiles() {
    if (expanded) {
      expanded = false;
      persistExpanded(false);
      return;
    }
    if (await loadFiles()) {
      expanded = true;
      persistExpanded(true);
    }
  }

  async function sendUpload() {
    if (!selectedFile || sending) {
      return;
    }
    sending = true;
    status = '';
    statusIsError = false;
    try {
      const upload = await uploadFile(selectedFile);
      status = `Uploaded ${upload.name} (${formatBytes(upload.size)}).`;
      clearSelection();
      if (expanded) {
        await loadFiles();
      }
    } catch (err) {
      status = err instanceof Error ? err.message : 'Upload failed.';
      statusIsError = true;
    } finally {
      sending = false;
    }
  }

  onMount(() => {
    void fetchHealth().then((value) => {
      health = value === 'ok' ? 'ok' : 'unavailable';
    });

    if (storedExpanded()) {
      void loadFiles(false).then((loaded) => {
        expanded = loaded;
      });
    }

    const query = window.matchMedia('(prefers-color-scheme: dark)');
    const onSystemChange = (event: MediaQueryListEvent) => {
      if (!storedTheme()) {
        applyTheme(event.matches ? 'dark' : 'light');
      }
    };
    query.addEventListener('change', onSystemChange);

    return () => {
      query.removeEventListener('change', onSystemChange);
      revokePreview();
    };
  });
</script>

<div class="app">
  <header class="header">
    <div>
      <div class="wordmark">BF<span class="x">X</span></div>
      <div class="tagline">Browser file exchange</div>
    </div>
    <div class="header-actions">
      <span class="health">
        <span class="health-dot {health}" aria-hidden="true"></span>
        {healthLabel}
      </span>
      <button
        type="button"
        class="btn btn-icon"
        onclick={toggleTheme}
        aria-label={theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
      >
        {theme === 'dark' ? '☀' : '☾'}
      </button>
    </div>
  </header>

  <main>
    <section class="card" aria-label="Upload a file">
      <div class="source-row">
        <input
          id="camera-input"
          bind:this={cameraInput}
          class="visually-hidden"
          type="file"
          accept="image/*"
          capture="environment"
          onchange={(event) => onFileChosen(event, 'camera')}
        />
        <label for="camera-input" class="btn choose">
          <span class="visually-hidden">Take photo</span>
          <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path
              d="M23 19a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4l2-3h6l2 3h4a2 2 0 0 1 2 2z"
            />
            <circle cx="12" cy="13" r="4" />
          </svg>
        </label>
        <input
          id="gallery-input"
          bind:this={galleryInput}
          class="visually-hidden"
          type="file"
          accept="image/*"
          onchange={(event) => onFileChosen(event, 'gallery')}
        />
        <label for="gallery-input" class="btn choose">
          <span class="visually-hidden">Choose from gallery</span>
          <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <rect x="3" y="3" width="18" height="18" rx="2" ry="2" />
            <circle cx="8.5" cy="8.5" r="1.5" />
            <polyline points="21 15 16 10 5 21" />
          </svg>
        </label>
      </div>

      {#if selectedFile}
        <div class="preview">
          <button
            type="button"
            class="preview-remove"
            onclick={clearSelection}
            aria-label="Remove selected file">×</button
          >
          {#if previewUrl}
            <img src={previewUrl} alt={selectedFile.name} />
          {:else}
            <div class="file-tile">{extensionOf(selectedFile.name)}</div>
          {/if}
          <div class="preview-meta">
            <span class="preview-name">{selectedFile.name}</span>
            <span class="uploaded-size">{formatBytes(selectedFile.size)}</span>
          </div>
        </div>
      {/if}

      <button
        type="button"
        class="btn btn-primary"
        disabled={!selectedFile || sending}
        onclick={sendUpload}
      >
        {#if sending}
          Uploading…
        {:else}
          <span class="visually-hidden">Upload</span>
          <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
            <polyline points="17 8 12 3 7 8" />
            <line x1="12" y1="3" x2="12" y2="15" />
          </svg>
        {/if}
      </button>

      {#if status}
        <p class="status {statusIsError ? 'error' : ''}" aria-live="polite">{status}</p>
      {/if}
    </section>

    <section class="card" aria-label="Files on the server">
      <h2>Files</h2>
      <button
        type="button"
        class="btn btn-block"
        disabled={loadingFiles}
        onclick={toggleFiles}
      >
        {loadingFiles ? 'Loading…' : expanded ? 'Hide files' : 'Show files'}
      </button>

      {#if expanded}
        {#if files.length === 0}
          <p class="empty">No files yet. Upload one above.</p>
        {:else}
          <ul class="file-list">
            {#each files as file (file.name)}
              <li>
                <span class="file-row">
                  <span class="file-name">{file.name}</span>
                  <span class="file-size">{formatBytes(file.size)}</span>
                </span>
              </li>
            {/each}
          </ul>
          <p class="file-count">
            {files.length}
            {files.length === 1 ? 'file' : 'files'}
          </p>
        {/if}
      {/if}
    </section>
  </main>
</div>
