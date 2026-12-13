<script lang="ts">
  import { page } from '$app/state';
  import { Check, Gift, List, LockKeyhole, Plus, RotateCcw, Star } from '@lucide/svelte';
  import Brand from '#lib/components/Brand.svelte';
  import Empty from '#lib/components/Empty.svelte';
  import ItemCard from '#lib/components/ItemCard.svelte';
  import ThemeSelect from '#lib/components/ThemeSelect.svelte';
  import Button from '#lib/components/ui/Button.svelte';
  import Modal from '#lib/components/ui/Modal.svelte';
  import { api, APIError, message, ownerPurchaseVisibility, type Item, type Purchase, type SharedWishlist } from '#lib/stash.ts';

  let list = $state<SharedWishlist>();
  let loading = $state(true);
  let error = $state('');
  let feedback = $state('');
  let filter = $state('all');
  let activeTag = $state('');
  let editor = $state(false);
  let undo = $state(false);
  let active = $state<Item>();
  let buyerName = $state('');
  let quantity = $state<number>();
  let editingPurchase = $state<Purchase>();
  let crossDevice = $state(false);
  let undoID = $state('');
  let undoChoices = $derived((active?.purchases ?? []).filter((purchase) =>
    crossDevice ? purchase.id !== active?.my_purchase_id : purchase.id === active?.my_purchase_id
  ));
  let undoPurchase = $derived(undoChoices.find((purchase) => purchase.id === undoID));
  let maxPurchase = $derived((active?.quantity_remaining ?? 0) + (editingPurchase?.quantity ?? 0));
  const purchaseDate = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'medium' });
  let store = $state('');
  let order = $state('');
  let clearOrder = $state(false);
  let busy = $state(false);
  let formError = $state('');
  let path = $derived('/api/w/' + encodeURIComponent(page.params.slug ?? ''));
  let items = $derived(list?.items ?? []);
  let tags = $derived([...new Set(items.flatMap((item) => item.tags))].sort());
  let visible = $derived(items.filter((item) =>
    (filter !== 'available' || (item.quantity_remaining ?? 0) > 0) &&
    (filter !== 'favorites' || item.is_favorite) &&
    (!activeTag || item.tags.includes(activeTag))
  ));

  $effect(() => {
    const target = path;
    let current = true;
    loading = true;
    list = undefined;
    error = '';
    feedback = '';
    editor = false;
    undo = false;
    filter = 'all';
    activeTag = '';
    api<SharedWishlist>(target).then((result) => { if (current) list = result; })
      .catch((cause) => { if (current) error = message(cause); })
      .finally(() => { if (current) loading = false; });
    return () => { current = false; };
  });

  function startPurchase(item: Item) {
    active = item;
    editingPurchase = item.purchases?.find((purchase) => purchase.id === item.my_purchase_id);
    quantity = editingPurchase?.quantity ?? 1;
    formError = '';
    let savedName = '';
    try { savedName = localStorage.getItem('stash_buyer_name') ?? ''; } catch { /* Storage may be disabled. */ }
    buyerName = editingPurchase ? item.buyer_name ?? '' : savedName;
    store = item.store_name ?? '';
    order = '';
    clearOrder = false;
    editor = true;
  }

  function startUndo(item: Item, otherDevice: boolean) {
    active = item;
    crossDevice = otherDevice;
    const choices = (item.purchases ?? []).filter((purchase) =>
      otherDevice ? purchase.id !== item.my_purchase_id : purchase.id === item.my_purchase_id
    );
    undoID = choices.length === 1 ? choices[0].id ?? '' : '';
    formError = '';
    undo = true;
  }

  async function refresh(target: string) {
    try {
      const updated = await api<SharedWishlist>(target);
      if (target === path) list = updated;
    } catch {
      if (target === path) error = 'Couldn’t refresh the wishlist. Reload this page to see the latest availability.';
    }
  }

  async function handlePurchaseError(cause: unknown, target: string) {
    if (target !== path) return;
    if (cause instanceof APIError && (cause.status === 409 || cause.status === 404)) {
      editor = false;
      undo = false;
      error = message(cause);
      await refresh(target);
    } else {
      formError = message(cause);
    }
  }

  async function savePurchase(event: SubmitEvent) {
    event.preventDefault();
    if (!active || !quantity || busy) return;
    const target = path;
    const item = active;
    const editing = editingPurchase;
    busy = true;
    error = '';
    formError = '';
    try {
      const result = await api<Pick<SharedWishlist, 'show_purchased_status' | 'reveal_buyer_details'> & { quantity: number }>(
        target + '/items/' + item.id + '/purchase', 'POST', {
          quantity, purchase_id: editing?.id, version: editing?.version,
          buyer_name: buyerName.trim(), store_name: store.trim(),
          order_number: !editing || order.trim() ? order.trim() : clearOrder ? '' : undefined
        }
      );
      if (target !== path) return;
      try { localStorage.setItem('stash_buyer_name', buyerName.trim()); } catch { /* Storage may be disabled. */ }
      editor = false;
      feedback = (editing ? 'Updated your purchase for ' : 'Marked purchased for ') + '“' + item.title + '” (' + result.quantity + '). ' +
        'Other gift givers can see availability and purchase quantities. Your name and order details stay private from them. ' +
        ownerPurchaseVisibility(result.show_purchased_status, result.reveal_buyer_details);
      await refresh(target);
    } catch (cause) {
      await handlePurchaseError(cause, target);
    } finally {
      busy = false;
    }
  }

  async function removePurchase() {
    if (!active || !undoPurchase || busy) return;
    const target = path;
    const item = active;
    busy = true;
    error = '';
    formError = '';
    try {
      await api(target + '/items/' + item.id + '/purchase', 'DELETE', {
        purchase_id: undoPurchase.id, version: undoPurchase.version, confirm_override: crossDevice
      });
      if (target !== path) return;
      undo = false;
      feedback = 'Removed the purchase from “' + item.title + '.” The wishlist now reflects the updated availability.';
      await refresh(target);
    } catch (cause) {
      await handlePurchaseError(cause, target);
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

    {#if list.owner_preview}
      <p class="muted shared-guide">You’re previewing your wishlist. {ownerPurchaseVisibility(list.show_purchased_status, list.reveal_buyer_details)}</p>
    {:else}
      <p class="shared-guide">Choose a gift, buy it from the store, then mark it purchased so others know. Marking a gift purchased doesn’t place an order.</p>
    {/if}
    <div role="status" aria-atomic="true">
      {#if feedback}<p class="notice shared-guide">{feedback}</p>{/if}
    </div>

    <div class="section-heading">
      <div><h2>Gift ideas</h2><p class="muted">{items.length} {items.length === 1 ? 'item' : 'items'} on this list</p></div>
      {#if !list.owner_preview || list.show_purchased_status}
        <span class="private-label gift-status"><span class="status-dot"></span> {items.filter((item) => (item.quantity_remaining ?? 0) > 0).length} gift ideas available</span>
      {/if}
    </div>
    <div class="filters" aria-label="Filter gift ideas">
      <button class="pill" aria-pressed={filter === 'all' && !activeTag} onclick={() => { filter = 'all'; activeTag = ''; }}><List size={15} /> All</button>
      {#if !list.owner_preview || list.show_purchased_status}<button class="pill" aria-pressed={filter === 'available' && !activeTag} onclick={() => { filter = 'available'; activeTag = ''; }}>Available</button>{/if}
      <button class="pill" aria-pressed={filter === 'favorites' && !activeTag} onclick={() => { filter = 'favorites'; activeTag = ''; }}><Star size={14} fill="currentColor" /> Top Picks</button>
      {#each tags as tag}
        <button class="pill" aria-pressed={activeTag === tag} onclick={() => { filter = 'all'; activeTag = activeTag === tag ? '' : tag; }}>{tag}</button>
      {/each}
    </div>
    {#if error}<p class="error mb-4" role="alert">{error}</p>{/if}
    {#if visible.length}
      <div class="item-grid">
        {#each visible as item (item.id)}
          <ItemCard {item} owner={list.owner_preview}>
            {#snippet actions()}
              {#if !list?.owner_preview}
                {#if item.is_purchased_by_me}
                  <Button onclick={() => startPurchase(item)}>Edit your purchase</Button>
                  <Button variant="ghost" onclick={() => startUndo(item, false)}><RotateCcw size={15} /> Undo your purchase</Button>
                {:else if (item.quantity_remaining ?? 0) > 0}
                  <Button variant="dark" onclick={() => startPurchase(item)}><Check size={16} /> Mark purchased</Button>
                {/if}
                {#if item.purchases?.some((purchase) => purchase.id !== item.my_purchase_id)}
                  <Button variant="ghost" onclick={() => startUndo(item, true)}>Undo from another device</Button>
                {/if}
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

<Modal bind:open={editor} title={editingPurchase ? 'Edit your purchase' : 'Mark purchased'} description={active?.title} canClose={() => !busy}>
  <form class="stack" onsubmit={savePurchase}>
    <p class="muted">{active?.quantity} wanted · {active?.quantity_remaining} still available. {#if !editingPurchase}Mark the quantity you bought after you order from the store.{/if}</p>
    <label class="field">Quantity purchased<input bind:value={quantity} type="number" min="1" max={maxPurchase} step="1" required /></label>
    <label class="field">Your name (optional)<input bind:value={buyerName} maxlength="100" autocomplete="name" placeholder="Aunt Linda" /></label>
    <details class="details" open={!!editingPurchase}>
      <summary><Plus size={16} /> Store and order details (optional)</summary>
      <div class="stack pt-4">
        <label class="field">Store name<input bind:value={store} maxlength="200" placeholder="Amazon" /></label>
        <label class="field">Order number<input bind:value={order} maxlength="200" placeholder={editingPurchase ? 'Leave blank to keep current number' : '114-…'} /></label>
        {#if editingPurchase}
          <label class="check-field"><input type="checkbox" bind:checked={clearOrder} disabled={!!order.trim()} /> Clear saved order number</label>
        {/if}
      </div>
    </details>
    {#if list}<p class="muted">{ownerPurchaseVisibility(list.show_purchased_status, list.reveal_buyer_details)}</p>{/if}
    {#if formError}<p class="error" role="alert">{formError}</p>{/if}
    <div class="modal-actions">
      <Button onclick={() => { editor = false; }} disabled={busy}>Cancel</Button>
      <Button variant="accent" type="submit" disabled={busy}>{busy ? 'Saving…' : editingPurchase ? 'Save changes' : 'Mark purchased'}</Button>
    </div>
  </form>
</Modal>

<Modal bind:open={undo} title="Undo purchase?" description={active?.title} canClose={() => !busy}>
  <div class="stack">
    {#if crossDevice}<p>Choose your purchase from the other device. Only undo a purchase you know should be removed.</p>{/if}
    {#if undoChoices.length > 1}
      <label class="field">Purchase to undo
        <select bind:value={undoID}>
          <option value="">Choose a purchase</option>
          {#each undoChoices as purchase (purchase.id)}
            <option value={purchase.id}>{purchase.quantity} marked purchased · {purchaseDate.format(new Date(purchase.purchased_at))}</option>
          {/each}
        </select>
      </label>
    {:else if undoPurchase}
      <p class="muted">{undoPurchase.quantity} marked purchased · {purchaseDate.format(new Date(undoPurchase.purchased_at))}</p>
    {/if}
    <p class="notice">Undoing frees up this quantity on the wishlist, up to the amount still wanted. If the gift was already ordered, someone else could buy a duplicate.</p>
    {#if formError}<p class="error" role="alert">{formError}</p>{/if}
    <div class="modal-actions">
      <Button onclick={() => { undo = false; }} disabled={busy}>Cancel</Button>
      <Button variant="accent" onclick={removePurchase} disabled={busy || !undoPurchase}>{busy ? 'Updating…' : 'Undo purchase'}</Button>
    </div>
  </div>
</Modal>
