<script lang="ts">
  import { clsx } from 'clsx';
  import { twMerge } from 'tailwind-merge';
  import type { Snippet } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';

  let { children, variant = 'outline', class: className, type = 'button', ...props }:
    HTMLButtonAttributes & { children?: Snippet; variant?: 'outline' | 'accent' | 'dark' | 'ghost' | 'danger' } = $props();
</script>

<button {type} class={twMerge(clsx('button', 'button-' + variant, className))} {...props}>
  {@render children?.()}
</button>
