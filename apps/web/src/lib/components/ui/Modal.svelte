<script lang="ts">
  import { Dialog } from 'bits-ui';
  import { X } from '@lucide/svelte';
  import type { Snippet } from 'svelte';

  let { open = $bindable(false), title, description, children, canClose }:
    { open?: boolean; title: string; description?: string; children: Snippet; canClose?: () => boolean } = $props();
</script>

<Dialog.Root bind:open={() => open, (value) => { if (value || !canClose || canClose()) open = value; }}>
  <Dialog.Portal>
    <Dialog.Overlay class="modal-overlay" />
    <Dialog.Content class="modal-panel" aria-describedby={description ? undefined : ''}>
      <div class="modal-heading">
        <div>
          <Dialog.Title class="modal-title">{title}</Dialog.Title>
          {#if description}<Dialog.Description class="muted mt-2">{description}</Dialog.Description>{/if}
        </div>
        <Dialog.Close class="icon-button" aria-label="Close dialog"><X size={20} /></Dialog.Close>
      </div>
      {@render children()}
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>
