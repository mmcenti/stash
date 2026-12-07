<script lang="ts">
  import { goto } from '$app/navigation';
  import { Popover } from 'bits-ui';
  import {
    ArrowDown, ArrowUp, ArrowUpRight, Bookmark, ChevronDown, Copy, Gift, Link2, LockKeyhole, Pencil, Plus,
    RefreshCw, Settings, Trash2, UserPlus, X
  } from '@lucide/svelte';
  import { onMount } from 'svelte';
  import Brand from '#lib/components/Brand.svelte';
  import Empty from '#lib/components/Empty.svelte';
  import ItemCard from '#lib/components/ItemCard.svelte';
  import ItemEditor from '#lib/components/ItemEditor.svelte';
  import ProfileMenu from '#lib/components/ProfileMenu.svelte';
  import Toast from '#lib/components/Toast.svelte';
  import Button from '#lib/components/ui/Button.svelte';
  import Modal from '#lib/components/ui/Modal.svelte';
  import { api, APIError, isProductLink, message, type FullWishlist, type Item, type Metadata, type Wishlist } from '#lib/stash.ts';

  import { applyProfileTheme, type Profile } from '#lib/theme.ts';

  let user = $state<Profile>();
  let lists = $state<Wishlist[]>([]);
  let list = $state<FullWishlist>();
  let selected = $state('');
  let loading = $state(true);
  let loadingList = $state(false);
  let error = $state('');
  let notice = $state<{ message: string }>();
  let settings = $state(false);
  let listModal = $state(false);
  let inviteModal = $state(false);
  let editModal = $state(false);
  let confirmation = $state(false);
  let confirmAction: (() => Promise<void>) | undefined;
  let confirmTitle = $state('');
  let confirmDescription = $state('');
  let confirmLabel = $state('');
  let danger = $state(false);
  let busy = $state(false);
  let formError = $state('');
  let title = $state('');
  let description = $state('');
  let showPurchased = $state(false);
  let revealDetails = $state(false);
  let inviteName = $state('');
  let inviteEmail = $state('');
  let product = $state('');
  let quickPending = $state(false);
  let quickWarning = $state('');
  let quickDraft = $state<Partial<Item>>();
  let editing = $state<Item>();
  let moving = $state(false);
  let shareURL = $derived(list ? '/w/' + list.share_slug : '');
  let listPath = $derived('/api/app/wishlists/' + selected);

  onMount(() => { void bootstrap(); });

  function notify(message: string) {
    notice = { message };
  }

  async function bootstrap() {
    loading = true;
    try {
      [user, lists] = await Promise.all([api<Profile>('/api/app/me'), api<Wishlist[]>('/api/app/wishlists')]);
      applyProfileTheme(user);
      if (lists.length) await selectList(lists[0].id);
    } catch (cause) {
      if (cause instanceof APIError && cause.status === 401) await goto('/login', { replaceState: true });
      else error = message(cause);
    } finally {
      loading = false;
    }
  }

  async function reload(id: string) {
    const data = await api<FullWishlist>('/api/app/wishlists/' + id);
    if (selected === id) list = data;
  }

  async function selectList(id: string) {
    selected = id;
    list = undefined;
    quickDraft = undefined;
    quickWarning = '';
    product = '';
    notice = undefined;
    error = '';
    loadingList = true;
    try {
      if (id) await reload(id);
    } catch (cause) {
      if (selected === id) error = message(cause);
    } finally {
      if (selected === id) loadingList = false;
    }
  }

  async function logout() {
    try {
      await api('/api/auth/logout', 'POST');
      await goto('/login', { replaceState: true });
    } catch (cause) {
      error = message(cause);
    }
  }

  function createList() {
    title = '';
    description = '';
    formError = '';
    listModal = true;
  }

  async function saveList(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    busy = true;
    formError = '';
    try {
      const created = await api<Wishlist>('/api/app/wishlists', 'POST', { title, description });
      lists = [created, ...lists];
      listModal = false;
      await selectList(created.id);
      notify('Wishlist created.');
    } catch (cause) {
      formError = message(cause);
    } finally {
      busy = false;
    }
  }

  function settingsChanged(open: boolean) {
    settings = open;
    if (!open || !list) return;
    title = list.title;
    description = list.description;
    showPurchased = list.show_purchased_status;
    revealDetails = list.reveal_buyer_details;
    formError = '';
  }

  async function saveSettings(event: SubmitEvent) {
    event.preventDefault();
    if (!list || busy) return;
    const id = selected;
    busy = true;
    formError = '';
    try {
      const updated = await api<Wishlist>(listPath, 'PATCH', {
        title, description, show_purchased_status: showPurchased, reveal_buyer_details: revealDetails
      });
      lists = lists.map((entry) => entry.id === id ? updated : entry);
      await reload(id);
      settings = false;
      notify('Wishlist settings saved.');
    } catch (cause) {
      formError = message(cause);
    } finally {
      busy = false;
    }
  }

  async function copyLink() {
    if (!shareURL) return;
    try {
      await navigator.clipboard.writeText(location.origin + shareURL);
      notify('Share link copied.');
      formError = '';
    } catch {
      formError = 'Your browser blocked copying. Open the share page and copy its address.';
    }
  }

  function ask(title: string, description: string, label: string, destructive: boolean, action: () => Promise<void>) {
    formError = '';
    confirmTitle = title;
    confirmDescription = description;
    confirmLabel = label;
    danger = destructive;
    confirmAction = action;
    confirmation = true;
  }

  async function confirm() {
    if (busy || !confirmAction) return;
    busy = true;
    formError = '';
    try {
      await confirmAction();
    } catch (cause) {
      formError = message(cause);
    } finally {
      busy = false;
    }
  }

  function rotateLink() {
    settings = false;
    const id = selected;
    ask('Regenerate share link?', 'The current link will stop working immediately. Anyone you’ve shared it with will need the new link.', 'Regenerate link', false, async () => {
      const updated = await api<Wishlist>('/api/app/wishlists/' + id + '/regenerate-slug', 'POST');
      lists = lists.map((entry) => entry.id === id ? updated : entry);
      await reload(id);
      confirmation = false;
      notify('New share link ready.');
    });
  }

  function removeList() {
    if (!list) return;
    const id = selected;
    settings = false;
    ask('Delete this wishlist?', 'All items and purchase records in this list will be deleted, and its share link will stop working.', 'Delete wishlist', true, async () => {
      await api('/api/app/wishlists/' + id, 'DELETE');
      lists = lists.filter((entry) => entry.id !== id);
      confirmation = false;
      await selectList(lists[0]?.id ?? '');
      notify('Wishlist deleted.');
    });
  }

  function openInvite() {
    inviteName = '';
    inviteEmail = '';
    formError = '';
    inviteModal = true;
  }

  async function invite(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    busy = true;
    formError = '';
    try {
      await api('/api/app/invites', 'POST', { email: inviteEmail, name: inviteName });
      inviteModal = false;
      notify('Invitation sent.');
    } catch (cause) {
      formError = message(cause);
    } finally {
      busy = false;
    }
  }

  async function quickAdd(raw: string) {
    const value = raw.trim();
    if (quickPending || !list) return;
    const id = selected;
    quickDraft = undefined;
    quickWarning = '';
    product = '';
    if (!isProductLink(value)) {
      quickDraft = { title: value };
      return;
    }
    product = value;
    quickPending = true;
    try {
      const data = await api<Metadata>('/api/app/scrape', 'POST', { url: value });
      if (id === selected) {
        quickDraft = { url: value, title: data.title, image_url: data.image_url, price_cents: data.price_cents };
        quickWarning = data.warning ?? '';
      }
    } catch (cause) {
      if (id === selected) {
        quickDraft = { url: value };
        quickWarning = message(cause);
      }
    } finally {
      quickPending = false;
    }
  }

  function pasteProduct(event: ClipboardEvent) {
    const value = event.clipboardData?.getData('text').trim() ?? '';
    if (!isProductLink(value)) return;
    event.preventDefault();
    void quickAdd(value);
  }

  async function itemSaved(edited: boolean) {
    const id = selected;
    quickDraft = undefined;
    product = '';
    editModal = false;
    notify(edited ? 'Item updated.' : 'Item added to your wishlist.');
    try { await reload(id); } catch (cause) { error = message(cause); }
  }

  function groupPosition(item: Item) {
    return (list?.items.filter((entry) => entry.is_favorite === item.is_favorite).findIndex((entry) => entry.id === item.id) ?? -1) + 1;
  }

  async function moveItem(item: Item, direction: number) {
    if (moving) return;
    const id = selected;
    moving = true;
    error = '';
    try {
      await api('/api/app/items/' + item.id, 'PATCH', { position: groupPosition(item) + direction });
      await reload(id);
      notify('Item moved.');
    } catch (cause) {
      error = message(cause);
    } finally {
      moving = false;
    }
  }

  function removeItem(item: Item) {
    const id = selected;
    async function remove(force: boolean) {
      try {
        await api('/api/app/items/' + item.id + (force ? '?force=true' : ''), 'DELETE');
      } catch (cause) {
        if (cause instanceof APIError && cause.code === 'ITEM_SECRETLY_PURCHASED') {
          ask('This gift was already purchased', cause.message, 'Delete anyway', true, () => remove(true));
          return;
        }
        throw cause;
      }
      confirmation = false;
      notify('Item deleted.');
      await reload(id);
    }
    ask('Delete item?', '“' + item.title + '” will be removed from this wishlist.', 'Delete item', true, () => remove(false));
  }
</script>

<svelte:head><title>My wishlists · Stash</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

<header class="site-header"><div class="shell header-inner">
  <Brand />
  {#if user}
    <div class="header-actions">
      <Button variant="ghost" aria-label="Invite someone" onclick={openInvite}><UserPlus size={17} /> <span class="desktop-label">Invite someone</span></Button>
      <ProfileMenu {user} onupdate={(profile) => { user = profile; notify('Profile saved.'); }} onsignout={logout} />
    </div>
  {/if}
</div></header>

<main class="shell page-shell">
  {#if loading}
    <p class="muted" role="status">Opening your wishlists…</p>
  {:else}
    <div class="workspace-bar">
      <div class="workspace-title"><Bookmark size={18} /> My wishlists</div>
      {#if lists.length}
        <label class="list-select"><span class="sr-only">Select wishlist</span>
          <select value={selected} onchange={(event) => { void selectList(event.currentTarget.value); }}>
            {#each lists as entry (entry.id)}<option value={entry.id}>{entry.title}</option>{/each}
          </select>
          <ChevronDown size={15} />
        </label>
      {/if}
      <Button onclick={createList}><Plus size={16} /> New wishlist</Button>
    </div>
    {#if error}<p class="error mb-4" role="alert">{error}</p>{/if}
    {#if loadingList}
      <p class="muted" role="status">Opening wishlist…</p>
    {:else if list}
      <section class="list-hero owner-hero">
        <div class="list-hero-copy">
          <div class="hero-kicker"><Gift size={16} /> Your wishlist</div>
          <h1>{list.title}</h1>
          {#if list.description}<p>{list.description}</p>{/if}
        </div>
        <div class="hero-actions">
          <a class="button hero-link" href={shareURL} target="_blank" rel="noreferrer">View share page <ArrowUpRight size={16} /></a>
          <Popover.Root open={settings} onOpenChange={settingsChanged}>
            <Popover.Trigger class="button hero-settings"><Settings size={17} /> List settings</Popover.Trigger>
            <Popover.Portal>
              <Popover.Content class="settings-panel" align="end" sideOffset={8}>
                <div class="popover-heading"><h2>List settings</h2><Popover.Close class="icon-button" aria-label="Close list settings"><X size={19} /></Popover.Close></div>
                <form class="stack" onsubmit={saveSettings}>
                  <label class="field">Wishlist title<input bind:value={title} required maxlength="200" /></label>
                  <label class="field">Notes for gift givers<textarea bind:value={description} rows="2" maxlength="4000"></textarea></label>
                  <div class="settings-group">
                    <h3><Link2 size={16} /> Share link</h3>
                    <div class="flex flex-wrap gap-2">
                      <Button onclick={copyLink}><Copy size={15} /> Copy share link</Button>
                      <Button variant="ghost" onclick={rotateLink}><RefreshCw size={15} /> Regenerate link</Button>
                    </div>
                  </div>
                  <div class="settings-group">
                    <h3><LockKeyhole size={16} /> Surprise Mode</h3>
                    <label class="check-field"><input type="checkbox" bind:checked={showPurchased} /> Show purchased items</label>
                    <label class="check-field"><input type="checkbox" bind:checked={revealDetails} disabled={!showPurchased} /> Reveal buyer &amp; order details</label>
                  </div>
                  {#if formError}<p class="error" role="alert">{formError}</p>{/if}
                  <div class="modal-actions between">
                    <Button variant="ghost" class="danger-text" onclick={removeList}><Trash2 size={16} /> Delete list</Button>
                    <Button variant="accent" disabled={busy} type="submit">Save settings</Button>
                  </div>
                </form>
              </Popover.Content>
            </Popover.Portal>
          </Popover.Root>
        </div>
      </section>

      <form class="quick-add" onsubmit={(event) => { event.preventDefault(); void quickAdd(product); }}>
        <label class="quick-label" for="quick-product"><span class="quick-icon"><Link2 size={20} /></span><span class="quick-label-text">Quick add</span></label>
        <input id="quick-product" bind:value={product} onpaste={pasteProduct} placeholder="Paste a product link or type an item name..." disabled={quickPending} />
        <Button variant="accent" type="submit" disabled={quickPending}>
          {#if quickPending}<RefreshCw size={17} class="spin" /> Fetching…{:else}<Plus size={18} /> Add item{/if}
        </Button>
      </form>
      {#if quickDraft}
        <section class="quick-editor">
          <div class="popover-heading"><h2>New item</h2><button class="icon-button" aria-label="Close item form" onclick={() => { quickDraft = undefined; product = ''; }}><X size={19} /></button></div>
          {#if quickWarning}<p class="notice mb-4" role="status">{quickWarning}</p>{/if}
          {#key quickDraft}
            <ItemEditor initial={quickDraft} endpoint={listPath + '/items'} editing={false} position={list.items.filter((item) => !item.is_favorite).length + 1}
              saved={() => itemSaved(false)} cancel={() => { quickDraft = undefined; product = ''; }} />
          {/key}
        </section>
      {/if}
      <div class="section-heading">
        <div><h2>Gift ideas</h2><p class="muted">{list.items.length} {list.items.length === 1 ? 'item' : 'items'} on this list. Top Picks appear first; use the arrows to arrange each group.</p></div>
        {#if !list.show_purchased_status}<span class="private-label"><LockKeyhole size={14} /> Surprise Mode on</span>{/if}
      </div>
      {#if list.items.length}
        <div class="item-grid">
          {#each list.items as item (item.id)}
            <ItemCard {item} owner>
              {#snippet actions()}
                <Button onclick={() => { editing = item; editModal = true; }}><Pencil size={15} /> Edit</Button>
                <Button aria-label={'Move ' + item.title + ' up'} disabled={moving || groupPosition(item) === 1} onclick={() => moveItem(item, -1)}><ArrowUp size={15} /> Move up</Button>
                <Button aria-label={'Move ' + item.title + ' down'} disabled={moving || groupPosition(item) === list?.items.filter((entry) => entry.is_favorite === item.is_favorite).length} onclick={() => moveItem(item, 1)}><ArrowDown size={15} /> Move down</Button>
                <Button variant="ghost" aria-label={'Delete ' + item.title} onclick={() => removeItem(item)}><Trash2 size={16} /></Button>
              {/snippet}
            </ItemCard>
          {/each}
        </div>
      {:else}
        <Empty title="Add your first gift idea" description="Paste a product link or give your item a name to start." />
      {/if}
    {:else if !error}
      <Empty title="Make your first wishlist" description="Give your list a name, add a few gift ideas, and share the link.">
        <Button variant="accent" onclick={createList}><Plus size={16} /> Create a wishlist</Button>
      </Empty>
    {/if}
  {/if}
</main>

<Toast bind:notice />

<Modal bind:open={listModal} title="New wishlist">
  <form class="stack" onsubmit={saveList}>
    <label class="field">Wishlist title<input bind:value={title} required maxlength="200" placeholder="Birthday wishlist" /></label>
    <label class="field">Notes for gift givers<textarea bind:value={description} maxlength="4000" rows="3" placeholder="Sizes, preferences, or a little note"></textarea></label>
    {#if formError}<p class="error" role="alert">{formError}</p>{/if}
    <div class="modal-actions"><Button onclick={() => { listModal = false; }}>Cancel</Button><Button variant="accent" type="submit" disabled={busy}>Create wishlist</Button></div>
  </form>
</Modal>

<Modal bind:open={inviteModal} title="Invite someone" description="They’ll get an invitation to create and share their own wishlists.">
  <form class="stack" onsubmit={invite}>
    <label class="field">Name<input bind:value={inviteName} required maxlength="100" autocomplete="name" /></label>
    <label class="field">Email address<input bind:value={inviteEmail} type="email" required maxlength="254" autocomplete="email" /></label>
    {#if formError}<p class="error" role="alert">{formError}</p>{/if}
    <div class="modal-actions"><Button onclick={() => { inviteModal = false; }}>Cancel</Button><Button variant="accent" type="submit" disabled={busy}>Send invitation</Button></div>
  </form>
</Modal>

<Modal bind:open={editModal} title="Edit item">
  {#if editing}
    {#key editing.id}
      <ItemEditor initial={editing} endpoint={'/api/app/items/' + editing.id} editing={true} position={groupPosition(editing)}
        saved={() => itemSaved(true)} cancel={() => { editModal = false; }} />
    {/key}
  {/if}
</Modal>

<Modal bind:open={confirmation} title={confirmTitle} description={confirmDescription}>
  {#if formError}<p class="error" role="alert">{formError}</p>{/if}
  <div class="modal-actions">
    <Button onclick={() => { confirmation = false; }}>Cancel</Button>
    <Button variant={danger ? 'danger' : 'accent'} onclick={confirm} disabled={busy}>{confirmLabel}</Button>
  </div>
</Modal>
