<script lang="ts">
  import { ArrowUpRight, Box, Check, LockKeyhole, Star } from '@lucide/svelte';
  import type { Snippet } from 'svelte';
  import { price, type Item } from '#lib/stash.ts';

  let { item, actions, owner = false }: { item: Item; actions: Snippet; owner?: boolean } = $props();
  let failedImage = $state('');
</script>

<article class:purchased={item.is_purchased} class="item-card">
  <div class="item-image">
    {#if item.image_url && item.image_url !== failedImage}
      <img src={item.image_url} alt="" loading="lazy" decoding="async" referrerpolicy="no-referrer" onerror={() => { failedImage = item.image_url; }} />
    {:else}
      <div class="image-placeholder"><Box size={29} strokeWidth={1.35} /></div>
    {/if}
    {#if item.is_favorite}<span class="top-pick"><Star size={13} fill="currentColor" /> Top Pick</span>{/if}
  </div>
  <div class="item-content">
    <div class="item-heading">
      <h3>
        {#if item.url}
          <a href={item.url} target="_blank" rel="noopener noreferrer">{item.title}<ArrowUpRight size={14} /></a>
        {:else}
          {item.title}
        {/if}
      </h3>
      {#if item.price_cents !== null}<span class="item-price">{price(item.price_cents)}</span>{/if}
    </div>
    {#if (owner && item.is_private) || item.tags.length}
      <div class="flex flex-wrap gap-1.5">
        {#if owner && item.is_private}<span class="tag"><LockKeyhole size={13} /> Private</span>{/if}
        {#each item.tags as tag}<span class="tag">{tag}</span>{/each}
      </div>
    {/if}
    {#if item.notes}<p class="item-notes">{item.notes}</p>{/if}
    <p class="item-notes">
      {item.quantity} wanted{item.quantity_remaining === undefined ? '' : ' · ' + item.quantity_remaining + ' still available'}
    </p>
    {#if item.is_purchased || item.is_purchased_by_me || (owner && item.purchases?.length)}
      <div class="purchase-details">
        {#if item.is_purchased}<span class="purchase-label"><Check size={14} /> All purchased</span>{/if}
        {#if item.is_purchased_by_me}
          <p>You marked {item.purchases?.find((purchase) => purchase.id === item.my_purchase_id)?.quantity} purchased.</p>
        {/if}
        {#if owner}
          {#each item.purchases ?? [] as purchase}
            {@const details = [purchase.buyer_name, purchase.store_name, purchase.order_number && 'Order #' + purchase.order_number].filter(Boolean)}
            {#if details.length}<p>{purchase.quantity} purchased · {details.join(' · ')}</p>{/if}
          {/each}
        {/if}
      </div>
    {/if}
    <div class="item-actions">{@render actions()}</div>
  </div>
</article>
