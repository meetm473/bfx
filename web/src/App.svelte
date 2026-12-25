<script lang="ts">
  import { onMount } from 'svelte';
  import { fetchHealth } from './lib/health';
  import {
    fetchInfo,
    fetchSession,
    generatePasscode,
    heartbeatGenerator,
    getSession,
    setSession,
    uploadFile,
    verifyPasscode
  } from './lib/api';
  import { formatBytes, timestampedName } from './lib/format';

  type Theme = 'light' | 'dark';
  type Health = 'checking' | 'ok' | 'unavailable';
  type View = 'pass' | 'upload' | 'notfound';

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
  let view = $state<View>('pass');
  let passCode = $state('');
  let passError = $state('');
  let passNotice = $state('');
  let passSubmitting = $state(false);
  let showPass = $state(false);
  let generatedCode = $state('');
  let passGenerating = $state(false);
  let isGenerator = $state(false);

  const showHostTools = !/Android|iPhone|iPad|Mobile/i.test(navigator.userAgent);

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
      showPass = false;
    }
  }

  async function generateNewPass() {
    if (passGenerating) {
      return;
    }
    passGenerating = true;
    try {
      const grant = await generatePasscode();
      setSession({ token: grant.session_token, expires_at: grant.expires_at });
      generatedCode = grant.passcode;
      showPass = true;
      if (view === 'pass') {
        view = 'upload';
      }
    } catch (err) {
      const busy = err instanceof Error && err.message.includes('409');
      if (busy) {
        isGenerator = false;
      }
      const message = busy
        ? 'Another device is generating pass numbers right now.'
        : 'Could not generate a pass number.';
      if (view === 'pass') {
        passError = message;
      } else {
        status = message;
        statusIsError = true;
      }
    } finally {
      passGenerating = false;
    }
  }

  async function redeemPass(code: string) {
    try {
      const grant = await verifyPasscode(code);
      setSession({ token: grant.session_token, expires_at: grant.expires_at });
      view = 'upload';
    } catch {
      view = 'pass';
      passError = "That pass number isn't valid. Check the host screen and try again.";
      if (getSession()) {
        void fetchSession()
          .then(() => {
            view = 'upload';
            passError = '';
          })
          .catch(() => undefined);
      }
    }
  }

  async function submitPass(event: SubmitEvent) {
    event.preventDefault();
    const code = passCode.trim();
    if (code.length !== 6 || passSubmitting) {
      return;
    }
    passSubmitting = true;
    passError = '';
    passNotice = '';
    try {
      const grant = await verifyPasscode(code);
      setSession({ token: grant.session_token, expires_at: grant.expires_at });
      passCode = '';
      view = 'upload';
    } catch {
      passError = "That pass number isn't valid. Check the host screen and try again.";
    } finally {
      passSubmitting = false;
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

    const onUnauthorized = () => {
      if (view === 'upload') {
        view = 'pass';
        passNotice = 'Your pass session has ended. Enter a new pass number to continue.';
        passError = '';
      }
    };
    window.addEventListener('bfx:unauthorized', onUnauthorized);

    let heartbeatTimer: number | undefined;
    if (showHostTools) {
      const beat = () => {
        void heartbeatGenerator()
          .then(() => {
            isGenerator = true;
          })
          .catch((err) => {
            if (err instanceof Error && err.message.includes('409')) {
              isGenerator = false;
            }
          });
      };
      beat();
      heartbeatTimer = window.setInterval(beat, 15_000);
    }

    const path = window.location.pathname;
    const urlPass = new URLSearchParams(window.location.search).get('pass');
    if (urlPass !== null) {
      window.history.replaceState({}, '', window.location.pathname);
    }
    if (path !== '/' && path !== '/upload') {
      view = 'notfound';
    } else if (urlPass !== null && /^[0-9]{6}$/.test(urlPass)) {
      void redeemPass(urlPass);
    } else if (getSession()) {
      void fetchSession()
        .then(() => {
          view = 'upload';
        })
        .catch(() => {
          view = 'pass';
        });
    }

    return () => {
      query.removeEventListener('change', onSystemChange);
      window.removeEventListener('bfx:unauthorized', onUnauthorized);
      if (heartbeatTimer !== undefined) {
        window.clearInterval(heartbeatTimer);
      }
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
      {#if showHostTools && isGenerator}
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
        <button
          type="button"
          class="btn btn-icon"
          onclick={generateNewPass}
          aria-label="Generate pass number"
          title="Generate pass number"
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
            <path
              d="M2 18v3c0 .6.4 1 1 1h4v-3h3v-3h2l1.4-1.4a6.5 6.5 0 1 0-4-4Z"
            />
            <circle cx="16.5" cy="7.5" r=".5" fill="currentColor" />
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
    {#if view === 'notfound'}
      <section class="card notfound-card" aria-label="Page not found">
        <h2>404: not the files you are looking for.</h2>
        <p class="pass-copy">
          You have reached a page that does not exist — very peaceful, very empty. Uploads live
          behind the pass page, and the pass lives on the host screen. No pass, no upload.
        </p>
        <a class="btn btn-primary" href="/upload">Go to the pass page</a>
      </section>
    {:else if view === 'pass'}
      <section class="card" aria-label="Enter pass number">
        <h2>Enter the pass number</h2>
        <p class="pass-copy">Read the 6-digit number on the host browser and enter it here.</p>
        <form onsubmit={submitPass}>
          <label class="visually-hidden" for="pass-input">Pass number</label>
          <input
            id="pass-input"
            class="pass-input"
            type="text"
            inputmode="numeric"
            autocomplete="one-time-code"
            pattern="{'[0-9]{6}'}"
            maxlength="6"
            required
            bind:value={passCode}
            placeholder="000000"
          />
          <button
            type="submit"
            class="btn btn-primary"
            disabled={passSubmitting || passCode.trim().length !== 6}
          >
            {passSubmitting ? 'Checking…' : 'Continue'}
          </button>
        </form>
        {#if passNotice}
          <p class="status" aria-live="polite">{passNotice}</p>
        {/if}
        {#if passError}
          <p class="status error" aria-live="polite">{passError}</p>
        {/if}
      </section>
    {:else}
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
    {/if}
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
        <img
          class="qr-img"
          src={generatedCode ? `/api/qr.png?pass=${generatedCode}` : '/api/qr.png'}
          alt="QR code for the BFX upload page"
        />
        {#if advertiseUrl}
          <p class="qr-url">{advertiseUrl}</p>
        {/if}
        {#if generatedCode}
          <p class="qr-hint">Scan with your phone — the pass number is included</p>
        {:else}
          <p class="qr-hint">
            Scan with your phone to open the upload page. Generate a pass number with the key
            button to include it in the QR.
          </p>
        {/if}
      </div>
    </div>
  {/if}

  {#if showPass}
    <div class="modal-overlay">
      <button
        type="button"
        class="modal-backdrop"
        aria-label="Close pass number"
        onclick={() => (showPass = false)}
      ></button>
      <div
        class="qr-card"
        role="dialog"
        aria-modal="true"
        aria-label="Pass number for uploading from a phone"
      >
        <button
          type="button"
          class="preview-remove"
          onclick={() => (showPass = false)}
          aria-label="Close pass number">×</button
        >
        <p class="passcode-display" aria-live="polite">{generatedCode}</p>
        <img
          class="qr-img"
          src={`/api/qr.png?pass=${generatedCode}`}
          alt="QR code with pass number included"
        />
        <p class="qr-hint">
          Enter this on the phone, or scan — the pass number is included. Works for 30 minutes,
          one time.
        </p>
        <button
          type="button"
          class="btn btn-block pass-actions"
          disabled={passGenerating}
          onclick={generateNewPass}
        >
          {passGenerating ? 'Generating…' : 'New pass number'}
        </button>
      </div>
    </div>
  {/if}
</div>

<svelte:window onkeydown={onKeydown} />
