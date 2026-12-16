<script lang="ts">
  import { ArrowUpRight, RotateCw, Trash2 } from '@lucide/svelte';
  import { api, isProductLink, message } from '#lib/stash.ts';
  import { cents, giftStatusLabels, type GiftStatus, type TrackerGift } from '#lib/tracker.ts';
  import Button from './ui/Button.svelte';

  let { item, onupdate, ondelete }: {
    item: TrackerGift;
    onupdate: (item: TrackerGift) => void;
    ondelete: () => void;
  } = $props();

  const nextStatus: Record<GiftStatus, GiftStatus> = { idea: 'bought', bought: 'wrapped', wrapped: 'idea' };
  let pending = $state(false);
  let error = $state('');
  let saved = $state(false);

  async function update(patch: Partial<TrackerGift>, details = false) {
    if (pending) return;
    pending = true;
    error = '';
    saved = false;
    try {
      onupdate(await api<TrackerGift>('/api/tracker/items/' + item.id, 'PATCH', patch));
      saved = details;
    } catch (cause) {
      error = message(cause);
    } finally {
      pending = false;
    }
  }

  function saveDetails(event: SubmitEvent) {
    event.preventDefault();
    const data = new FormData(event.currentTarget as HTMLFormElement);
    const store = String(data.get('store') ?? '').trim();
    const order_number = String(data.get('order_number') ?? '').trim();
    const price_cents = cents(data.get('price'));
    const patch: Partial<TrackerGift> = {};
    if (store !== item.store) patch.store = store;
    if (order_number !== item.order_number) patch.order_number = order_number;
    if (price_cents !== item.price_cents) patch.price_cents = price_cents;
    if (Object.keys(patch).length) void update(patch, true);
    else saved = true;
  }
</script>

<li class="gift-row">
  <div class="gift-heading">
    <h3>
      {#if isProductLink(item.url)}
        <a href={item.url} target="_blank" rel="noopener noreferrer">{item.title} <ArrowUpRight size={15} aria-hidden="true" /></a>
      {:else}{item.title}{/if}
    </h3>
    <div class="flex items-center gap-2">
      <button type="button" class="gift-state" class:bought={item.status === 'bought'} class:wrapped={item.status === 'wrapped'}
        aria-label={item.title + ': ' + giftStatusLabels[item.status] + '. Mark as ' + giftStatusLabels[nextStatus[item.status]]}
        onclick={() => update({ status: nextStatus[item.status] })} disabled={pending}>
        {giftStatusLabels[item.status]} <RotateCw size={13} aria-hidden="true" />
      </button>
      <button type="button" class="icon-button danger-text" aria-label={'Delete ' + item.title} onclick={ondelete} disabled={pending}><Trash2 size={16} /></button>
    </div>
  </div>
  <form class="gift-details" aria-label={'Details for ' + item.title} onsubmit={saveDetails} oninput={() => { saved = false; }}>
    <label class="field">Store<input name="store" value={item.store} maxlength="200" /></label>
    <label class="field">Order number<input name="order_number" value={item.order_number} maxlength="200" /></label>
    <label class="field">Price ($)<input name="price" type="number" min="0" step="0.01" value={item.price_cents === null ? '' : (item.price_cents / 100).toFixed(2)} /></label>
    <Button type="submit" disabled={pending}>{saved ? 'Saved' : 'Save'}</Button>
  </form>
  {#if saved}<span class="sr-only" role="status">Saved details for {item.title}.</span>{/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</li>

<style>
  .gift-row { display: grid; gap: 10px; padding: 13px 0; border-top: 1px solid var(--line); }
  .gift-heading { display: flex; align-items: start; justify-content: space-between; gap: 8px; }
  h3 { color: var(--ink); font-size: 1rem; font-weight: 720; overflow-wrap: anywhere; }
  h3 a:hover { text-decoration: underline; }
  h3 a :global(svg) { display: inline; vertical-align: text-bottom; color: var(--muted); }
  .gift-state { display: inline-flex; align-items: center; gap: 6px; border-radius: 7px; padding: 5px 9px; background: var(--hover); color: var(--ink); font-size: .81rem; font-weight: 700; }
  .gift-state.bought { background: var(--accent-tint); color: var(--accent-ink); }
  .gift-state.wrapped { background: light-dark(#e7eee4, #294035); color: light-dark(#3d603b, #c0e0c0); }
  .gift-details { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) minmax(75px, .45fr) auto; gap: 8px; align-items: end; }
  .gift-details input { min-height: 39px; padding: .42rem .55rem; }
  @media (max-width: 540px) { .gift-details { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
