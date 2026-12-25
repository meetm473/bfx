<script lang="ts">
  import { onMount } from 'svelte';
  import { fetchHealth } from './lib/health';
  import { fetchInfo, uploadFile } from './lib/api';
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
  let status = $state('');
  let statusIsError = $state(false);
  let showQR = $state(false);
  let advertiseUrl = $state('');

  const showQRButton = !/Android|iPhone|iPad|Mobile/i.test(navigator.userAgent);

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

  function openQR() {
    showQR = true;
    if (!advertiseUrl) {
      void fetchInfo()
        .then((info) => {
          advertiseUrl = info.advertise_url;
        })
        .catch(() => undefined);
    }
  }

  function onKeydown(event: KeyboardEvent) {
    if (event.key === 'Escape') {
      showQR = false;
    }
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
      {#if showQRButton}
        <button
          type="button"
          class="btn btn-icon"
          onclick={openQR}
          aria-label="Show QR code"
          title="Show QR code"
        >
          <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <rect x="3" y="3" width="7" height="7" rx="1" />
            <rect x="14" y="3" width="7" height="7" rx="1" />
            <rect x="3" y="14" width="7" height="7" rx="1" />
            <rect x="14" y="14" width="3" height="3" />
            <rect x="18" y="18" width="3" height="3" />
            <path d="M21 14v3M14 21h3" />
          </svg>
        </button>
      {/if}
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
  </main>

  {#if showQR}
    <div class="modal-overlay">
      <button
        type="button"
        class="modal-backdrop"
        aria-label="Close QR code"
        onclick={() => (showQR = false)}
      ></button>
      <div
        class="qr-card"
        role="dialog"
        aria-modal="true"
        aria-label="QR code for uploading from a phone"
      >
        <button
          type="button"
          class="preview-remove"
          onclick={() => (showQR = false)}
          aria-label="Close QR code">×</button
        >
        <img class="qr-img" src="/api/qr.png" alt="QR code for the BFX upload page" />
        {#if advertiseUrl}
          <p class="qr-url">{advertiseUrl}</p>
        {/if}
        <p class="qr-hint">Scan with your phone to open the upload page</p>
      </div>
    </div>
  {/if}
</div>

<svelte:window onkeydown={onKeydown} />
