<script lang="ts">
  import { onMount } from 'svelte';
  import { fetchHealth } from './lib/health';

  let health = $state('checking');

  onMount(async () => {
    health = await fetchHealth();
  });
</script>

<main>
  <h1>BFX</h1>
  <p>Browser file exchange. Phase 0 scaffold.</p>
  <p>Server health: {health}</p>
</main>
