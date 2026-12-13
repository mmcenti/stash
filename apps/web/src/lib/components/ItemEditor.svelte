<script lang="ts">
  import { ChevronDown, RefreshCw, Star, X } from '@lucide/svelte';
  import { untrack } from 'svelte';
  import { api, comparableProductLink, isProductLink, message, productDetailsResult, type Item, type Metadata } from '#lib/stash.ts';
  import Button from './ui/Button.svelte';

  type Initial = Partial<Pick<Item, 'title' | 'url' | 'image_url' | 'price_cents' | 'quantity' | 'notes' | 'tags' | 'is_favorite' | 'is_private'>>;
  let { initial, initialWarning = '', endpoint, editing, position = 1, items = [], dirty = $bindable(false),
    pending = $bindable(false), saved, cancel }: {
    initial: Initial; initialWarning?: string; endpoint: string; editing: boolean; position?: number;
    items?: Item[]; dirty?: boolean; pending?: boolean; saved: () => void | Promise<void>; cancel: () => void;
  } = $props();

  // Each keyed editor owns its draft even when the list reloads.
  const starting = untrack(() => ({
    title: initial.title ?? '', url: initial.url ?? '', image_url: initial.image_url ?? '',
    price: initial.price_cents == null ? undefined : initial.price_cents / 100,
    quantity: initial.quantity ?? 1 as number | undefined, notes: initial.notes ?? '',
    tags: [...(initial.tags ?? [])], is_favorite: initial.is_favorite ?? false, is_private: initial.is_private ?? false,
    position: position as number | undefined
  }));
  const draft = $state({ ...starting, tags: [...starting.tags] });
  const prefix = $props.id();
  let tagText = $state('');
  let error = $state('');
  let warning = $state(untrack(() => initialWarning));
  let scraping = $state(false);
  let saving = $state(false);
  let moreOptions = $state(false);
  let duplicate = $state<{ key: string; title: string }>();
  let configured = $derived([
    draft.image_url && 'image', draft.tags.length && 'tags', draft.is_favorite && 'Top Pick',
    draft.is_private && 'private', editing && draft.position && 'position'
  ].filter(Boolean));

  $effect(() => {
    dirty = JSON.stringify(draft) !== JSON.stringify(starting) || !!tagText.trim();
    pending = saving;
  });

  function addTag() {
    const tag = tagText.trim();
    if (!tag) return true;
    if (draft.tags.some((savedTag) => savedTag.toLowerCase() === tag.toLowerCase())) {
      tagText = '';
      return true;
    }
    if (draft.tags.length >= 20) {
      error = 'Add at most 20 tags.';
      return false;
    }
    draft.tags = [...draft.tags, tag];
    tagText = '';
    error = '';
    return true;
  }

  async function refetch() {
    if (!isProductLink(draft.url)) { warning = 'Enter a product link first.'; return; }
    const { url, title, image_url, price } = draft;
    scraping = true;
    warning = '';
    try {
      const data = await api<Metadata>('/api/app/scrape', 'POST', { url });
      if (draft.url !== url) return;
      if (draft.title === title) {
        if (data.title) draft.title = data.title;
        else if (!draft.title && data.suggested_title) draft.title = data.suggested_title;
      }
      if (data.image_url && draft.image_url === image_url) draft.image_url = data.image_url;
      if (data.price_cents !== null && draft.price === price) draft.price = data.price_cents / 100;
      warning = productDetailsResult(data);
    } catch (cause) {
      warning = message(cause);
    } finally {
      scraping = false;
    }
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (saving || scraping || !addTag()) return;
    if (!editing) {
      const name = (value: string) => value.trim().replace(/\s+/g, ' ').toLowerCase();
      const link = comparableProductLink(draft.url);
      const matching = items.find((item) => name(item.title) === name(draft.title) ||
        (link && comparableProductLink(item.url) === link));
      const key = JSON.stringify([matching?.id, name(draft.title), link]);
      if (matching && duplicate?.key !== key) {
        duplicate = { key, title: matching.title };
        error = '';
        return;
      }
    }
    error = '';
    saving = true;
    try {
      await api(endpoint, editing ? 'PATCH' : 'POST', {
        title: draft.title, url: draft.url, image_url: draft.image_url, notes: draft.notes,
        tags: draft.tags, is_favorite: draft.is_favorite, is_private: draft.is_private, position: draft.position ?? position, quantity: draft.quantity ?? 1,
        price_cents: draft.price == null ? null : Math.round(draft.price * 100)
      });
      await saved();
    } catch (cause) {
      error = message(cause);
    } finally {
      saving = false;
    }
  }
</script>

<form class="stack" onsubmit={submit}>
  <label class="field">Name<input bind:value={draft.title} oninput={() => { duplicate = undefined; }} required maxlength="200" placeholder="What would you like?" /></label>
  <div class="field">
    <label for={prefix + '-url'}>Product link</label>
    <div class="input-row">
      <input id={prefix + '-url'} type="url" bind:value={draft.url} oninput={() => { duplicate = undefined; }} placeholder="https://…" maxlength="4096" />
      <Button onclick={refetch} disabled={scraping || !draft.url}><RefreshCw size={15} class={scraping ? 'spin' : ''} /> {scraping ? 'Fetching…' : 'Get product details'}</Button>
    </div>
  </div>
  {#if warning}<p class="notice" role="status">{warning}</p>{/if}
  <div class="form-grid">
    <label class="field">Price ($)<input type="number" min="0" step="0.01" bind:value={draft.price} placeholder="0.00" /></label>
    <label class="field">Quantity<input type="number" min="1" max="9999" step="1" placeholder="1" bind:value={draft.quantity} /></label>
  </div>
  <label class="field">Notes<textarea rows="3" bind:value={draft.notes} maxlength="4000" placeholder="Size, color, or anything helpful"></textarea></label>
  <details class="details more-options" bind:open={moreOptions}>
    <summary><ChevronDown size={16} /> More options{#if !moreOptions && configured.length}<span class="muted"> · {configured.join(', ')}</span>{/if}</summary>
    <div class="stack pt-4">
      <label class="field">Image link<input type="url" bind:value={draft.image_url} placeholder="https://…" maxlength="4096"
        oninvalid={() => { moreOptions = true; }} /></label>
      <label class="field">Position in list<input type="number" min="1" step="1" bind:value={draft.position}
        oninvalid={() => { moreOptions = true; }} /><span class="muted">Top Picks are listed first. Position 1 is first in its group.</span></label>
      <label class="check-field"><input type="checkbox" bind:checked={draft.is_private} /> Private (only visible to you)</label>
      <div class="field">
        <label for={prefix + '-tags'}>Tags</label>
        {#if draft.tags.length}
          <div class="flex flex-wrap gap-1.5">
            {#each draft.tags as tag (tag)}
              <button class="tag tag-remove" type="button" aria-label={'Remove tag ' + tag} onclick={() => { draft.tags = draft.tags.filter((value) => value !== tag); }}>{tag}<X size={13} /></button>
            {/each}
          </div>
        {/if}
        <div class="input-row">
          <input id={prefix + '-tags'} bind:value={tagText} maxlength="40" placeholder="Add a tag" onkeydown={(event) => {
            if (event.key === 'Enter' || event.key === ',') { event.preventDefault(); addTag(); }
          }} />
          <Button onclick={addTag} disabled={!tagText.trim()}>Add tag</Button>
        </div>
      </div>
      <label class="check-field"><input type="checkbox" bind:checked={draft.is_favorite} /><Star size={16} class="amber-icon" /> Mark as a Top Pick</label>
    </div>
  </details>
  {#if duplicate}<p class="notice" role="alert">“{duplicate.title}” is already on this wishlist. If you want another copy, you can change its quantity or add this as a separate item.</p>{/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <div class="modal-actions">
    <Button onclick={cancel} disabled={saving}>Cancel</Button>
    <Button type="submit" variant="accent" disabled={saving || scraping}>{saving ? 'Saving…' : editing ? 'Save changes' : duplicate ? 'Add anyway' : 'Add item'}</Button>
  </div>
</form>
