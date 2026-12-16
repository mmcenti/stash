<script lang="ts">
  import { beforeNavigate, goto } from '$app/navigation';
  import {
    ArrowDown, ArrowUp, ArrowUpRight, Bookmark, Check, ChevronDown, Copy, Gift, Link2, LockKeyhole, Pencil, Plus,
    RefreshCw, Settings, Share2, Trash2, UserPlus, X
  } from '@lucide/svelte';
  import { onMount, tick } from 'svelte';
  import Brand from '#lib/components/Brand.svelte';
  import Empty from '#lib/components/Empty.svelte';
  import ItemCard from '#lib/components/ItemCard.svelte';
  import ItemEditor from '#lib/components/ItemEditor.svelte';
  import ProfileMenu from '#lib/components/ProfileMenu.svelte';
  import Toast from '#lib/components/Toast.svelte';
  import Button from '#lib/components/ui/Button.svelte';
  import Modal from '#lib/components/ui/Modal.svelte';
  import { api, APIError, isProductLink, message, ownerPurchaseVisibility, productDetailsResult, type DeletedItem, type FullWishlist, type Item, type Metadata, type Wishlist } from '#lib/stash.ts';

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
  let shareModal = $state(false);
  let shareMessage = $state('');
  let shareError = $state('');
  let shareInput = $state<HTMLInputElement>();
  let canNativeShare = $state(false);
  let regenerating = $state(false);
  let origin = $state('');
  let gettingStarted = $state<{ listID: string; shared: boolean }>();
  let checklistKey = $derived(user ? 'stash_first_wishlist:' + user.id : '');
  let hasSharedGift = $derived(!!list?.items.some((item) => !item.is_private));
  let quickInput = $state<HTMLInputElement>();
  let quickEditor = $state<HTMLElement>();
  let now = $state(0);
  let deletedItems = $derived((list?.recently_deleted ?? []).filter((item) => Date.parse(item.deleted_at) + 600_000 > now));
  let restoring = $state('');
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
  let quickDirty = $state(false);
  let quickSaving = $state(false);
  let quickRequest = 0;
  let editDirty = $state(false);
  let editSaving = $state(false);
  let editing = $state<Item>();
  let moving = $state(false);
  let shareURL = $derived(list ? '/w/' + list.share_slug : '');
  let absoluteShareURL = $derived(shareURL && origin + shareURL);
  let listPath = $derived('/api/app/wishlists/' + selected);
  let settingsDirty = $derived(!!list && settings && (title !== list.title || description !== list.description ||
    showPurchased !== list.show_purchased_status || revealDetails !== list.reveal_buyer_details));
  let hasQuickDraft = $derived(quickDirty || !!product.trim() || !!quickDraft?.title || !!quickDraft?.url);
  let listDraftDirty = $derived(listModal && !!(title.trim() || description.trim()));
  let unsaved = $derived(hasQuickDraft || (editModal && editDirty) || settingsDirty || listDraftDirty);

  beforeNavigate(({ willUnload, cancel }) => {
    if (!unsaved) return;
    if (willUnload || !confirmDiscard(true)) cancel();
  });

  $effect(() => {
    if (gettingStarted?.listID && gettingStarted.listID === list?.id && gettingStarted.shared && hasSharedGift) {
      saveChecklist(undefined);
    }
  });

  onMount(() => {
    void bootstrap();
    now = Date.now();
    const clock = window.setInterval(() => { now = Date.now(); }, 1000);
    return () => window.clearInterval(clock);
  });

  function notify(message: string) {
    notice = { message };
  }

  async function bootstrap() {
    loading = true;
    try {
      [user, lists] = await Promise.all([api<Profile>('/api/app/me'), api<Wishlist[]>('/api/app/wishlists')]);
      applyProfileTheme(user);
      let existingChecklist: string | null = null;
      try { existingChecklist = localStorage.getItem(checklistKey); } catch { /* Storage may be disabled. */ }
      if (lists.length) await selectList(lists[0].id);
      if (existingChecklist && existingChecklist !== 'done') {
        let checklist: typeof gettingStarted;
        try { checklist = JSON.parse(existingChecklist); } catch { /* Start fresh if progress cannot be read. */ }
        if (checklist && lists.some((entry) => entry.id === checklist?.listID)) gettingStarted = checklist;
        else if (!lists.length) gettingStarted = { listID: '', shared: false };
      } else if (!existingChecklist && (!lists.length || (lists.length === 1 && !list?.items.length))) {
        gettingStarted = { listID: list?.id ?? '', shared: false };
      }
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
    clearQuickDraft();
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

  function confirmDiscard(dirty: boolean) {
    return !dirty || window.confirm('Discard your unsaved changes?');
  }

  function clearQuickDraft() {
    quickRequest++;
    quickDraft = undefined;
    quickWarning = '';
    quickDirty = false;
    quickPending = false;
    product = '';
  }

  function closeQuickDraft() {
    if (quickSaving || !confirmDiscard(hasQuickDraft)) return;
    clearQuickDraft();
    void focusQuickAdd();
  }

  async function focusQuickAdd() {
    await tick();
    (quickInput ?? quickEditor?.querySelector('input'))?.focus();
  }

  function changeList(event: Event) {
    const select = event.currentTarget as HTMLSelectElement;
    if (quickSaving || !confirmDiscard(hasQuickDraft)) {
      select.value = selected;
      return;
    }
    void selectList(select.value);
  }

  function saveChecklist(progress: typeof gettingStarted) {
    gettingStarted = progress;
    try { localStorage.setItem(checklistKey, progress ? JSON.stringify(progress) : 'done'); } catch { /* Storage may be disabled. */ }
  }

  async function logout() {
    if (quickSaving || !confirmDiscard(unsaved)) return;
    try {
      await api('/api/auth/logout', 'POST');
      clearQuickDraft();
      await goto('/login', { replaceState: true });
    } catch (cause) {
      error = message(cause);
    }
  }

  function createList() {
    if (quickSaving || !confirmDiscard(hasQuickDraft)) return;
    clearQuickDraft();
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
      if (gettingStarted && !gettingStarted.listID) saveChecklist({ listID: created.id, shared: false });
      await selectList(created.id);
      notify('Wishlist created.');
    } catch (cause) {
      formError = message(cause);
    } finally {
      busy = false;
    }
  }

  function openSettings() {
    if (!list) return;
    settings = true;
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
      settings = false;
      await reload(id);
      notify('Wishlist settings saved.');
    } catch (cause) {
      formError = message(cause);
    } finally {
      busy = false;
    }
  }

  function openShare() {
    origin = location.origin;
    canNativeShare = typeof navigator.share === 'function' &&
      (typeof navigator.canShare !== 'function' || navigator.canShare({ url: origin + shareURL }));
    shareMessage = '';
    shareError = '';
    regenerating = false;
    shareModal = true;
  }

  function linkShared(id: string) {
    if (gettingStarted?.listID === id) saveChecklist({ listID: id, shared: true });
  }

  async function copyLink() {
    const id = selected;
    shareError = '';
    try {
      await navigator.clipboard.writeText(absoluteShareURL);
      shareMessage = 'Wishlist link copied.';
      linkShared(id);
    } catch {
      shareMessage = 'Couldn’t copy automatically. The link is selected so you can copy it.';
      shareInput?.focus();
      shareInput?.select();
      shareInput?.setSelectionRange(0, absoluteShareURL.length);
    }
  }

  async function nativeShare() {
    const id = selected;
    shareError = '';
    try {
      await navigator.share({ title: list?.title, url: absoluteShareURL });
      shareMessage = 'Wishlist link sent to your sharing app.';
      linkShared(id);
    } catch (cause) {
      if (!(cause instanceof DOMException && cause.name === 'AbortError')) {
        shareError = 'Couldn’t open sharing. You can copy the link instead.';
      }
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

  async function rotateLink() {
    if (busy || !list) return;
    busy = true;
    shareMessage = '';
    shareError = '';
    const id = selected;
    try {
      const updated = await api<Wishlist>(listPath + '/regenerate-slug', 'POST');
      lists = lists.map((entry) => entry.id === id ? updated : entry);
      if (list?.id === id) list = { ...list, ...updated };
      regenerating = false;
      shareMessage = 'New link ready to share.';
      if (gettingStarted?.listID === id) saveChecklist({ listID: id, shared: false });
    } catch (cause) {
      shareError = message(cause);
    } finally {
      busy = false;
    }
  }

  function removeList() {
    if (!list || quickSaving || !confirmDiscard(settingsDirty || hasQuickDraft)) return;
    const id = selected;
    settings = false;
    ask('Delete this wishlist?', 'All items and purchase records in this list will be deleted, and its share link will stop working.', 'Delete wishlist', true, async () => {
      await api('/api/app/wishlists/' + id, 'DELETE');
      lists = lists.filter((entry) => entry.id !== id);
      if (gettingStarted?.listID === id) saveChecklist(lists.length ? undefined : { listID: '', shared: false });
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
    const request = ++quickRequest;
    quickWarning = '';
    product = '';
    if (!isProductLink(value)) {
      quickDraft = { title: value };
      void focusQuickAdd();
      return;
    }
    product = value;
    quickPending = true;
    try {
      const data = await api<Metadata>('/api/app/scrape', 'POST', { url: value });
      if (request === quickRequest) {
        quickDraft = { url: value, title: data.title || data.suggested_title, image_url: data.image_url, price_cents: data.price_cents };
        quickWarning = productDetailsResult(data);
      }
    } catch (cause) {
      if (request === quickRequest) {
        quickDraft = { url: value };
        quickWarning = message(cause);
      }
    } finally {
      if (request === quickRequest) {
        quickPending = false;
        void focusQuickAdd();
      }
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
    if (edited) {
      editModal = false;
      editDirty = false;
      editing = undefined;
    } else {
      clearQuickDraft();
      quickSaving = false;
      void focusQuickAdd();
    }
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
    ask('Delete item?', '“' + item.title + '” will be removed from this wishlist. You can undo this for 10 minutes.', 'Delete item', true, () => remove(false));
  }
  async function restoreItem(item: DeletedItem) {
    if (restoring) return;
    const listID = selected;
    restoring = item.id;
    error = '';
    try {
      await api('/api/app/items/' + item.id + '/restore', 'POST');
      notify('Item restored.');
      await reload(listID);
    } catch (cause) {
      error = message(cause);
    } finally {
      restoring = '';
    }
  }
</script>

<svelte:head><title>My wishlists · Stash</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

<header class="site-header"><div class="shell header-inner">
  <Brand />
  {#if user}
    <div class="header-actions">
      <a class="button button-ghost px-2" href="/tracker"><span class="hidden min-[400px]:inline-flex"><Gift size={17} /></span> Gift Tracker</a>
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
          <select value={selected} onchange={changeList}>
            {#each lists as entry (entry.id)}<option value={entry.id}>{entry.title}</option>{/each}
          </select>
          <ChevronDown size={15} />
        </label>
      {/if}
      <Button onclick={createList}><Plus size={16} /> New wishlist</Button>
    </div>
    {#if error}<p class="error mb-4" role="alert">{error}</p>{/if}
    {#if gettingStarted && (!gettingStarted.listID || gettingStarted.listID === selected)}
      <section class="checklist" aria-label="First wishlist checklist">
        <h2>Get your first wishlist ready</h2>
        <ol>
          <li>{#if list}<Check size={15} /> Wishlist created{:else}<Button onclick={createList}>Create a wishlist</Button>{/if}</li>
          <li>{#if hasSharedGift}<Check size={15} /> Gift added
            {:else if list}<Button onclick={focusQuickAdd}>Add a gift</Button>
            {:else}Add a gift{/if}</li>
          <li>{#if gettingStarted.shared}<Check size={15} /> Link copied or shared
            {:else if list}<Button onclick={openShare}>Share your list</Button>
            {:else}Share your list{/if}</li>
        </ol>
      </section>
    {/if}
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
          <Button variant="accent" onclick={openShare}><Share2 size={17} /> Share wishlist</Button>
          <Button class="hero-link" onclick={openSettings}><Settings size={17} /> List settings</Button>
        </div>
      </section>

      {#if !quickDraft}<form class="quick-add" onsubmit={(event) => { event.preventDefault(); void quickAdd(product); }}>
        <label class="quick-label" for="quick-product"><span class="quick-icon"><Link2 size={20} /></span><span class="quick-label-text">Quick add</span></label>
        <input id="quick-product" bind:this={quickInput} bind:value={product} onpaste={pasteProduct} placeholder="Paste a product link or type an item name..." disabled={quickPending} />
        <Button variant="accent" type="submit" disabled={quickPending}>
          {#if quickPending}<RefreshCw size={17} class="spin" /> Fetching…{:else}<Plus size={18} /> Add item{/if}
        </Button>
      </form>{/if}
      {#if quickDraft}
        <section class="quick-editor" bind:this={quickEditor}>
          <div class="popover-heading"><h2>New item</h2><button class="icon-button" aria-label="Close item form" onclick={closeQuickDraft} disabled={quickSaving}><X size={19} /></button></div>
          {#key quickDraft}
            <ItemEditor initial={quickDraft} initialWarning={quickWarning} endpoint={listPath + '/items'} editing={false} position={list.items.filter((item) => !item.is_favorite).length + 1}
              items={list.items} bind:dirty={quickDirty} bind:pending={quickSaving} saved={() => itemSaved(false)} cancel={closeQuickDraft} />
          {/key}
        </section>
      {/if}
      {#each deletedItems as item (item.id)}
        <div class="notice restore-row">
          <span>“{item.title}” was deleted.</span>
          <Button onclick={() => restoreItem(item)} disabled={!!restoring} aria-label={'Undo deletion of ' + item.title}>Undo deletion</Button>
        </div>
      {/each}
      <div class="section-heading">
        <div><h2>Gift ideas</h2><p class="muted">{list.items.length} {list.items.length === 1 ? 'item' : 'items'} on this list. Top Picks appear first; use the arrows to arrange each group.</p></div>
        {#if !list.show_purchased_status}<span class="private-label"><LockKeyhole size={14} /> Surprise Mode on</span>{/if}
      </div>
      {#if list.items.length}
        <div class="item-grid">
          {#each list.items as item (item.id)}
            <ItemCard {item} owner>
              {#snippet actions()}
                <Button onclick={() => { editing = item; editDirty = false; editSaving = false; editModal = true; }}><Pencil size={15} /> Edit</Button>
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

<Modal bind:open={listModal} title="New wishlist" canClose={() => !busy && confirmDiscard(listDraftDirty)}>
  <form class="stack" onsubmit={saveList}>
    <label class="field">Wishlist title<input bind:value={title} required maxlength="200" placeholder="Birthday wishlist" /></label>
    <label class="field">Notes for gift givers<textarea bind:value={description} maxlength="4000" rows="3" placeholder="Sizes, preferences, or a little note"></textarea></label>
    {#if formError}<p class="error" role="alert">{formError}</p>{/if}
    <div class="modal-actions"><Button onclick={() => { if (confirmDiscard(listDraftDirty)) listModal = false; }} disabled={busy}>Cancel</Button><Button variant="accent" type="submit" disabled={busy}>Create wishlist</Button></div>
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

<Modal bind:open={editModal} title="Edit item" canClose={() => !editSaving && confirmDiscard(editDirty)}>
  {#if editing}
    {#key editing.id}
      <ItemEditor initial={editing} endpoint={'/api/app/items/' + editing.id} editing={true} position={groupPosition(editing)}
        bind:dirty={editDirty} bind:pending={editSaving} saved={() => itemSaved(true)} cancel={() => { if (confirmDiscard(editDirty)) editModal = false; }} />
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


<Modal bind:open={shareModal} title="Share wishlist" canClose={() => !busy}
  description="Anyone with this link can view the shared wishlist and mark gifts purchased.">
  <div class="stack">
    <label class="field">Wishlist link
      <input type="url" readonly value={absoluteShareURL} bind:this={shareInput} oncopy={() => linkShared(selected)} />
    </label>
    <div class="flex flex-wrap gap-2">
      <Button variant="accent" onclick={copyLink} disabled={busy}><Copy size={16} /> Copy link</Button>
      {#if canNativeShare}<Button onclick={nativeShare} disabled={busy}><Share2 size={16} /> Share…</Button>{/if}
      <a class="button button-outline" href={shareURL} target="_blank" rel="noreferrer">Preview shared wishlist <ArrowUpRight size={16} /></a>
    </div>
    <div role="status" aria-atomic="true">{#if shareMessage}<p class="notice">{shareMessage}</p>{/if}</div>
    {#if shareError}<p class="error" role="alert">{shareError}</p>{/if}
    {#if regenerating}
      <p class="notice">The current link will stop working immediately. Anyone you’ve shared it with will need the new link.</p>
      <div class="modal-actions">
        <Button onclick={() => { regenerating = false; }} disabled={busy}>Cancel</Button>
        <Button variant="danger" onclick={rotateLink} disabled={busy}>Regenerate link</Button>
      </div>
    {:else}
      <div class="modal-actions"><Button variant="ghost" onclick={() => { regenerating = true; }}><RefreshCw size={15} /> Regenerate link</Button></div>
    {/if}
  </div>
</Modal>

<Modal bind:open={settings} title="List settings" canClose={() => !busy && confirmDiscard(settingsDirty)}>
  <form class="stack" onsubmit={saveSettings}>
    <label class="field">Wishlist title<input bind:value={title} required maxlength="200" /></label>
    <label class="field">Notes for gift givers<textarea bind:value={description} rows="2" maxlength="4000"></textarea></label>
    <fieldset class="settings-group">
      <legend><LockKeyhole size={16} /> Surprise Mode</legend>
      <label class="check-field"><input type="radio" bind:group={showPurchased} value={false} /> Keep purchases a surprise</label>
      <label class="check-field"><input type="radio" bind:group={showPurchased} value={true} /> Let me see what’s been purchased</label>
      {#if showPurchased}
        <label class="check-field buyer-setting"><input type="checkbox" bind:checked={revealDetails} /> Also show me buyer, store, and order details</label>
      {/if}
      <p class="muted">Gift givers can see how many are still available. {ownerPurchaseVisibility(showPurchased, revealDetails)}</p>
    </fieldset>
    {#if formError}<p class="error" role="alert">{formError}</p>{/if}
    <div class="modal-actions between">
      <Button variant="ghost" class="danger-text" onclick={removeList} disabled={busy}><Trash2 size={16} /> Delete list</Button>
      <div class="flex flex-wrap gap-2">
        <Button onclick={() => { if (confirmDiscard(settingsDirty)) settings = false; }} disabled={busy}>Cancel</Button>
        <Button type="submit" variant="accent" disabled={busy}>Save settings</Button>
      </div>
    </div>
  </form>
</Modal>
