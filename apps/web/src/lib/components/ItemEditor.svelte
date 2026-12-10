<script lang="ts">
  import { RefreshCw, Star, X } from '@lucide/svelte';
  import { untrack } from 'svelte';
  import { api, isProductLink, message, type Item, type Metadata } from '#lib/stash.ts';
  import Button from './ui/Button.svelte';

  type Initial = Partial<Pick<Item, 'title' | 'url' | 'image_url' | 'price_cents' | 'notes' | 'tags' | 'is_favorite' | 'sort_order' | 'is_private'>>;
  let { initial, initialWarning = '', endpoint, editing, position = 1, saved, cancel }:
    { initial: Initial; initialWarning?: string; endpoint: string; editing: boolean; position?: number; saved: () => void | Promise<void>; cancel: () => void } = $props();

  // The parent keys the editor by item or quick-add action so each draft starts fresh.
  const draft = $state({
    title: '', url: '', image_url: '', price: undefined as number | undefined,
    notes: '', tags: [] as string[], is_favorite: false, sort_order: 0, is_private: false
  });
  let prefix = $props.id();
  $effect.pre(() => {
    draft.title = initial.title ?? '';
    draft.url = initial.url ?? '';
    draft.image_url = initial.image_url ?? '';
    draft.price = initial.price_cents == null ? undefined : initial.price_cents / 100;
    draft.notes = initial.notes ?? '';
    draft.tags = [...(initial.tags ?? [])];
    draft.is_favorite = initial.is_favorite ?? false;
    draft.is_private = initial.is_private ?? false;
    draft.sort_order = initial.sort_order ?? 0;
  });
  let tagText = $state('');
  let error = $state('');
  let warning = $state(untrack(() => initialWarning));
  let scraping = $state(false);
  let saving = $state(false);
  let listPosition = $state(untrack(() => position));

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
    const url = draft.url;
    scraping = true;
    warning = '';
    try {
      const data = await api<Metadata>('/api/app/scrape', 'POST', { url });
      if (draft.url !== url) return;
      if (data.title) draft.title = data.title;
      else if (!draft.title && data.suggested_title) draft.title = data.suggested_title;
      if (data.image_url) draft.image_url = data.image_url;
      if (data.price_cents !== null) draft.price = data.price_cents / 100;
      warning = data.warning ?? '';
    } catch (cause) {
      warning = message(cause);
    } finally {
      scraping = false;
    }
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (saving || !addTag()) return;
    error = '';
    saving = true;
    try {
      await api(endpoint, editing ? 'PATCH' : 'POST', {
        title: draft.title, url: draft.url, image_url: draft.image_url, notes: draft.notes,
        tags: draft.tags, is_favorite: draft.is_favorite, is_private: draft.is_private, position: listPosition,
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
  <label class="field">Title<input bind:value={draft.title} required maxlength="200" placeholder="What would you like?" /></label>
  <label class="check-field"><input type="checkbox" bind:checked={draft.is_private} /> Private (only visible to you)</label>
  <div class="field">
    <label for={prefix + '-url'}>Product URL</label>
    <div class="input-row">
      <input id={prefix + '-url'} type="url" bind:value={draft.url} placeholder="https://…" maxlength="4096" />
      <Button onclick={refetch} disabled={scraping || !draft.url}><RefreshCw size={15} class={scraping ? 'spin' : ''} /> {scraping ? 'Fetching…' : 'Re-fetch metadata'}</Button>
    </div>
  </div>
  {#if warning}<p class="notice" role="status">{warning}</p>{/if}
  <label class="field">Image URL<input type="url" bind:value={draft.image_url} placeholder="https://…" maxlength="4096" /></label>
  <div class="form-grid">
    <label class="field">Price ($)<input type="number" min="0" step="0.01" bind:value={draft.price} placeholder="0.00" /></label>
    <label class="field">Position in list<input type="number" min="1" step="1" required bind:value={listPosition} /><span class="muted">1 appears first. Top Picks are listed before other items.</span></label>
  </div>
  <label class="field">Notes<textarea rows="3" bind:value={draft.notes} maxlength="4000" placeholder="Size, color, or anything helpful"></textarea></label>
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
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <div class="modal-actions">
    <Button onclick={cancel}>Cancel</Button>
    <Button type="submit" variant="accent" disabled={saving || scraping}>{saving ? 'Saving…' : editing ? 'Save changes' : 'Add item'}</Button>
  </div>
</form>
