<script lang="ts">
  import { page } from '$app/state';
  import { Check, Gift, List, LockKeyhole, Plus, RotateCcw, Star } from '@lucide/svelte';
  import Brand from '#lib/components/Brand.svelte';
  import Empty from '#lib/components/Empty.svelte';
  import ItemCard from '#lib/components/ItemCard.svelte';
  import ThemeSelect from '#lib/components/ThemeSelect.svelte';
  import Toast from '#lib/components/Toast.svelte';
  import Button from '#lib/components/ui/Button.svelte';
  import Modal from '#lib/components/ui/Modal.svelte';
  import { api, message, type Item, type SharedWishlist } from '#lib/stash.ts';

  let list = $state<SharedWishlist>();
  let loading = $state(true);
  let error = $state('');
  let notice = $state<{ message: string }>();
  let filter = $state('all');
  let activeTag = $state('');
  let editor = $state(false);
  let undo = $state(false);
  let active = $state<Item>();
  let buyerName = $state('');
  let store = $state('');
  let order = $state('');
  let clearOrder = $state(false);
  let busy = $state(false);
  let formError = $state('');
  let path = $derived('/api/w/' + encodeURIComponent(page.params.slug ?? ''));
  let items = $derived(list?.items ?? []);
  let tags = $derived([...new Set(items.flatMap((item) => item.tags))].sort());
  let visible = $derived(items.filter((item) =>
    (filter !== 'available' || !item.is_purchased) &&
    (filter !== 'favorites' || item.is_favorite) &&
    (!activeTag || item.tags.includes(activeTag))
  ));

  $effect(() => {
    const target = path;
    let current = true;
    loading = true;
    list = undefined;
    error = '';
    notice = undefined;
    filter = 'all';
    activeTag = '';
    api<SharedWishlist>(target).then((result) => { if (current) list = result; })
      .catch((cause) => { if (current) error = message(cause); })
      .finally(() => { if (current) loading = false; });
    return () => { current = false; };
  });

  function notify(message: string) {
    notice = { message };
  }

  function startPurchase(item: Item) {
    active = item;
    formError = '';
    let savedName = '';
    try { savedName = localStorage.getItem('stash_buyer_name') ?? ''; } catch { /* Storage may be disabled. */ }
    buyerName = item.buyer_name ?? savedName;
    store = item.store_name ?? '';
    order = '';
    clearOrder = false;
    editor = true;
  }

  function startUndo(item: Item) {
    active = item;
    formError = '';
    undo = true;
  }

  async function savePurchase(event: SubmitEvent) {
    event.preventDefault();
    if (!active || busy) return;
    const editing = active.is_purchased_by_me;
    busy = true;
    formError = '';
    try {
      await api(path + '/items/' + active.id + '/purchase', 'POST', {
        buyer_name: buyerName.trim(),
        store_name: store.trim(),
        order_number: !editing || order.trim() ? order.trim() : clearOrder ? '' : undefined
      });
      try { localStorage.setItem('stash_buyer_name', buyerName.trim()); } catch { /* Storage may be disabled. */ }
      editor = false;
      notify(editing ? 'Purchase details saved.' : 'Marked as purchased.');
      list = await api<SharedWishlist>(path);
    } catch (cause) {
      if (editor) formError = message(cause);
      else error = message(cause);
    } finally {
      busy = false;
    }
  }

  async function removePurchase() {
    if (!active || busy) return;
    busy = true;
    formError = '';
    try {
      await api(path + '/items/' + active.id + '/purchase', 'DELETE',
        active.is_purchased_by_me ? undefined : { confirm_override: true });
      undo = false;
      notify('Item is available again.');
      list = await api<SharedWishlist>(path);
    } catch (cause) {
      if (undo) formError = message(cause);
      else error = message(cause);
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head>
  <title>{list ? list.title + ' · Stash' : 'Shared wishlist · Stash'}</title>
  <meta name="robots" content="noindex, nofollow" />
</svelte:head>

<header class="site-header"><div class="shell header-inner shared-header">
  <Brand />
  <div class="header-actions"><span class="private-label"><LockKeyhole size={14} /> Unlisted wishlist</span><ThemeSelect /></div>
</div></header>

<main class="shell page-shell">
  {#if loading}
    <p role="status" class="muted">Opening wishlist…</p>
  {:else if !list}
    <Empty title="Wishlist unavailable" description={error} />
  {:else}
    <section class="list-hero">
      <div class="list-hero-copy">
        <div class="hero-kicker"><Gift size={16} /> Gift wishlist</div>
        <h1>{list.title}</h1>
        {#if list.description}<p>{list.description}</p>{/if}
      </div>
      <div class="hero-symbol"><Gift size={64} strokeWidth={1} /></div>
    </section>

    <div class="section-heading">
      <div><h2>Gift ideas</h2><p class="muted">{items.length} {items.length === 1 ? 'item' : 'items'} on this list</p></div>
      <span class="private-label gift-status"><span class="status-dot"></span> {items.filter((item) => !item.is_purchased).length} available</span>
    </div>
    <div class="filters" aria-label="Filter gift ideas">
      <button class="pill" aria-pressed={filter === 'all' && !activeTag} onclick={() => { filter = 'all'; activeTag = ''; }}><List size={15} /> All</button>
      <button class="pill" aria-pressed={filter === 'available' && !activeTag} onclick={() => { filter = 'available'; activeTag = ''; }}>Available</button>
      <button class="pill" aria-pressed={filter === 'favorites' && !activeTag} onclick={() => { filter = 'favorites'; activeTag = ''; }}><Star size={14} fill="currentColor" /> Top Picks</button>
      {#each tags as tag}
        <button class="pill" aria-pressed={activeTag === tag} onclick={() => { filter = 'all'; activeTag = activeTag === tag ? '' : tag; }}>{tag}</button>
      {/each}
    </div>
    {#if error}<p class="error mb-4" role="alert">{error}</p>{/if}
    {#if visible.length}
      <div class="item-grid">
        {#each visible as item (item.id)}
          <ItemCard {item}>
            {#snippet actions()}
              {#if item.is_purchased_by_me}
                <Button onclick={() => startPurchase(item)}>Edit</Button>
                <Button variant="ghost" onclick={() => startUndo(item)}><RotateCcw size={15} /> Undo</Button>
              {:else if item.is_purchased}
                <Button variant="ghost" onclick={() => startUndo(item)}>Undo from another device</Button>
              {:else}
                <Button variant="dark" class="w-full" onclick={() => startPurchase(item)}><Check size={16} /> Mark purchased</Button>
              {/if}
            {/snippet}
          </ItemCard>
        {/each}
      </div>
    {:else}
      <Empty title={items.length ? 'No matching gifts' : 'No gift ideas yet'} description={items.length ? 'Try another filter to see more items.' : 'New ideas will appear here when the list owner adds them.'} />
    {/if}
  {/if}
</main>

<Toast bind:notice />

<Modal bind:open={editor} title={active?.is_purchased_by_me ? 'Edit purchase' : 'Mark purchased'} description={active?.title}>
  <form class="stack" onsubmit={savePurchase}>
    <label class="field">Your Name<input bind:value={buyerName} required maxlength="100" autocomplete="name" placeholder="Aunt Linda" /></label>
    <details class="details" open={active?.is_purchased_by_me}>
      <summary><Plus size={16} /> Add store &amp; order # (optional)</summary>
      <div class="stack pt-4">
        <label class="field">Store name<input bind:value={store} maxlength="200" placeholder="Amazon" /></label>
        <label class="field">Order number<input bind:value={order} maxlength="200" placeholder={active?.is_purchased_by_me ? 'Leave blank to keep current number' : '114-…'} /></label>
        {#if active?.is_purchased_by_me}
          <label class="check-field"><input type="checkbox" bind:checked={clearOrder} disabled={!!order.trim()} /> Clear saved order number</label>
        {/if}
      </div>
    </details>
    {#if formError}<p class="error" role="alert">{formError}</p>{/if}
    <div class="modal-actions">
      <Button onclick={() => { editor = false; }}>Cancel</Button>
      <Button variant="accent" type="submit" disabled={busy}>{busy ? 'Saving…' : active?.is_purchased_by_me ? 'Save changes' : 'Mark purchased'}</Button>
    </div>
  </form>
</Modal>

<Modal bind:open={undo} title="Undo purchase?" description={active?.is_purchased_by_me
  ? 'This item will be available again for anyone with the wishlist link.'
  : 'This purchase was marked on another device. Only undo it if it was a mistake.'}>
  {#if formError}<p class="error" role="alert">{formError}</p>{/if}
  <div class="modal-actions">
    <Button onclick={() => { undo = false; }}>Cancel</Button>
    <Button variant="accent" onclick={removePurchase} disabled={busy}>{busy ? 'Updating…' : 'Undo purchase'}</Button>
  </div>
</Modal>
