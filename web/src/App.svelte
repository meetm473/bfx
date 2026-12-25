<script lang="ts">
  import { onMount } from 'svelte';
  import { fetchHealth } from './lib/health';
  import {
    fetchBrowse,
    fetchInfo,
    uploadFile,
    type Info,
    type Upload
  } from './lib/api';

  let health = $state('checking');
  let info = $state<Info | null>(null);
  let files = $state<Upload[]>([]);
  let browseLoaded = $state(false);
  let selectedFile = $state<File | null>(null);
  let message = $state('');
  let errorMessage = $state('');

  async function run(action: () => Promise<void>) {
    errorMessage = '';
    try {
      await action();
      message = 'Done.';
    } catch (err) {
      message = '';
      errorMessage = err instanceof Error ? err.message : 'Request failed.';
    }
  }

  async function loadInfo() {
    info = await fetchInfo();
  }

  async function loadFiles() {
    files = await fetchBrowse();
    browseLoaded = true;
  }

  async function sendUpload() {
    if (!selectedFile) {
      errorMessage = 'Choose a file first.';
      return;
    }
    const upload = await uploadFile(selectedFile);
    message = `Uploaded ${upload.name} (${upload.size} bytes).`;
    await loadFiles();
  }

  onMount(async () => {
    health = await fetchHealth();
    await run(loadInfo);
  });
</script>

<main>
  <h1>BFX</h1>
  <p>Browser file exchange. API test panels.</p>
  <p>Server health: {health}</p>

  {#if message}<p>{message}</p>{/if}
  {#if errorMessage}<p>Error: {errorMessage}</p>{/if}

  <section>
    <h2>Info</h2>
    <button onclick={() => run(loadInfo)}>Load info</button>
    {#if info}
      <dl>
        <dt>Version</dt><dd>{info.version}</dd>
        <dt>Advertise URL</dt><dd>{info.advertise_url}</dd>
        <dt>Root</dt><dd>{info.root}</dd>
        <dt>Max upload bytes</dt><dd>{info.max_upload_bytes}</dd>
      </dl>
    {/if}
  </section>

  <section>
    <h2>Upload</h2>
    <label>
      File
      <input
        type="file"
        onchange={(event) =>
          (selectedFile =
            (event.currentTarget as HTMLInputElement).files?.[0] ?? null)}
      />
    </label>
    <button onclick={() => run(sendUpload)}>Upload file</button>
  </section>

  <section>
    <h2>Browse</h2>
    <button onclick={() => run(loadFiles)}>Browse</button>
    {#if browseLoaded && files.length === 0}
      <p>No files yet. Upload a file first.</p>
    {/if}
    <ul>
      {#each files as file (file.name)}
        <li>{file.name} ({file.size} bytes)</li>
      {/each}
    </ul>
  </section>
</main>
