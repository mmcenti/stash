<script lang="ts">
  import { Bookmark } from '@lucide/svelte';
  import type { Snippet } from 'svelte';
  let { title, description, children }: { title: string; description?: string; children?: Snippet } = $props();
</script>

<section class="empty">
  <div class="empty-icon"><Bookmark size={24} strokeWidth={1.6} /></div>
  <h2>{title}</h2>
  {#if description}<p>{description}</p>{/if}
  {@render children?.()}
</section>
