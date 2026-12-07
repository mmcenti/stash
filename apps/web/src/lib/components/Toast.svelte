<script lang="ts">
  import { CircleCheck, X } from '@lucide/svelte';

  let { notice = $bindable() }: { notice?: { message: string } } = $props();
  let focused = $state(false);
  let hovered = $state(false);

  $effect(() => {
    if (!notice || focused || hovered) return;
    const timeout = window.setTimeout(() => { notice = undefined; }, 5000);
    return () => window.clearTimeout(timeout);
  });
</script>

<div class="toast-region" role="region" aria-label="Notifications">
  <div role="status" aria-atomic="true" class="sr-only">{notice?.message ?? ''}</div>
  {#if notice}
    <div class="toast" role="group" aria-label={notice.message}
      onmouseenter={() => { hovered = true; }} onmouseleave={() => { hovered = false; }}
      onfocusin={() => { focused = true; }} onfocusout={() => { focused = false; }}>
      <CircleCheck size={20} class="toast-icon" aria-hidden="true" />
      <span>{notice.message}</span>
      <button class="icon-button" aria-label="Dismiss notification" onclick={() => {
        focused = false;
        hovered = false;
        notice = undefined;
      }}><X size={17} /></button>
    </div>
  {/if}
</div>
