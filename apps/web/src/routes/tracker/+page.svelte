<script lang="ts">
  import { goto } from '$app/navigation';
  import { Pencil, Plus, Share2, Trash2 } from '@lucide/svelte';
  import { onMount } from 'svelte';
  import Brand from '#lib/components/Brand.svelte';
  import Empty from '#lib/components/Empty.svelte';
  import ProfileMenu from '#lib/components/ProfileMenu.svelte';
  import TrackerGiftRow from '#lib/components/TrackerGiftRow.svelte';
  import Button from '#lib/components/ui/Button.svelte';
  import Modal from '#lib/components/ui/Modal.svelte';
  import { api, APIError, message, price } from '#lib/stash.ts';
  import { cents, needsGift, type Tracker, type TrackerGift, type TrackerRecipient } from '#lib/tracker.ts';
  import { applyProfileTheme, type Profile } from '#lib/theme.ts';

  const filters = ['All', 'Needs Gift', 'My Lead', "Partner's Lead", 'To Buy', 'Wrapped'] as const;
  type Filter = typeof filters[number];
  type Editor = { type: 'recipient' | 'gift'; recipient: TrackerRecipient };
  type Removal = { type: 'recipients' | 'items'; id: string; name: string };

  let user = $state<Profile>();
  let tracker = $state<Tracker>();
  let loading = $state(true);
  let error = $state('');
  let filter = $state<Filter>('All');
  let adding = $state(false);
  let addError = $state('');
  let sharing = $state(false);
  let inviteLink = $state('');
  let copyMessage = $state('');
  let editor = $state<Editor>();
  let editorOpen = $state(false);
  let removal = $state<Removal>();
  let removalOpen = $state(false);
  let pending = $state(false);
  let dialogError = $state('');

  let recipients = $derived(tracker?.recipients ?? []);
  let memberNames = $derived(new Map(tracker?.members.map((member) => [member.id, member.name])));
  let items = $derived(recipients.flatMap((recipient) => recipient.items));
  let openCount = $derived(recipients.filter(needsGift).length);
  let boughtCount = $derived(items.filter((item) => item.status === 'bought').length);
  let wrappedCount = $derived(items.filter((item) => item.status === 'wrapped').length);
  let spent = $derived(items.reduce((total, item) => total + (item.status === 'idea' ? 0 : item.price_cents ?? 0), 0));
  let visible = $derived(recipients.filter((recipient) => {
    switch (filter) {
      case 'Needs Gift': return needsGift(recipient);
      case 'My Lead': return recipient.lead_user_id === user?.id;
      case "Partner's Lead": return recipient.lead_user_id !== null && recipient.lead_user_id !== user?.id;
      case 'To Buy': return recipient.items.some((item) => item.status === 'idea');
      case 'Wrapped': return recipient.items.some((item) => item.status === 'wrapped');
      default: return true;
    }
  }));

  onMount(() => { void load(); });

  async function load() {
    loading = true;
    error = '';
    try {
      user = await api<Profile>('/api/app/me');
      applyProfileTheme(user);
      tracker = await api<Tracker>('/api/tracker');
    } catch (cause) {
      if (cause instanceof APIError && cause.status === 401) await goto('/login', { replaceState: true });
      else error = message(cause);
    } finally {
      loading = false;
    }
  }

  async function logout() {
    try {
      await api('/api/auth/logout', 'POST');
      await goto('/login');
    } catch (cause) {
      error = message(cause);
    }
  }

  async function shareTracker() {
    if (!tracker) return;
    inviteLink = new URL('/tracker/join/' + tracker.invite_token, window.location.origin).href;
    copyMessage = '';
    sharing = true;
    try {
      await navigator.clipboard.writeText(inviteLink);
      copyMessage = 'Invite link copied.';
    } catch {
      copyMessage = 'Select and copy the invite link below.';
    }
  }

  function shownGifts(recipient: TrackerRecipient) {
    if (filter === 'To Buy') return recipient.items.filter((item) => item.status === 'idea');
    if (filter === 'Wrapped') return recipient.items.filter((item) => item.status === 'wrapped');
    return recipient.items;
  }

  function updateGift(item: TrackerGift) {
    const recipient = tracker?.recipients.find((entry) => entry.id === item.recipient_id);
    if (!recipient) return;
    const index = recipient.items.findIndex((entry) => entry.id === item.id);
    if (index >= 0) recipient.items[index] = item;
    else recipient.items.push(item);
  }

  async function addRecipient(event: SubmitEvent) {
    event.preventDefault();
    if (adding || !tracker) return;
    const form = event.currentTarget as HTMLFormElement;
    const data = new FormData(form);
    adding = true;
    addError = '';
    try {
      const recipient = await api<TrackerRecipient>('/api/tracker/recipients', 'POST', {
        name: data.get('name'), lead_user_id: data.get('lead') || null
      });
      tracker.recipients.push(recipient);
      tracker.recipients.sort((left, right) => left.name.localeCompare(right.name));
      filter = 'All';
      form.reset();
    } catch (cause) {
      addError = message(cause);
    } finally {
      adding = false;
    }
  }

  function openEditor(type: Editor['type'], recipient: TrackerRecipient) {
    editor = { type, recipient };
    dialogError = '';
    editorOpen = true;
  }

  async function saveEditor(event: SubmitEvent) {
    event.preventDefault();
    if (!editor || !tracker || pending) return;
    const { type, recipient } = editor;
    const data = new FormData(event.currentTarget as HTMLFormElement);
    pending = true;
    dialogError = '';
    try {
      if (type === 'recipient') {
        const values = {
          name: String(data.get('name') ?? '').trim(),
          lead_user_id: String(data.get('lead') || '') || null,
          budget_cents: cents(data.get('budget')),
          notes: String(data.get('notes') ?? '').trim()
        };
        const patch = Object.fromEntries(Object.entries(values).filter(([key, value]) => value !== recipient[key as keyof typeof values]));
        if (Object.keys(patch).length) {
          const updated = await api<TrackerRecipient>('/api/tracker/recipients/' + recipient.id, 'PATCH', patch);
          Object.assign(recipient, { ...updated, items: recipient.items });
          tracker.recipients.sort((left, right) => left.name.localeCompare(right.name));
        }
      } else {
        const item = await api<TrackerGift>('/api/tracker/items', 'POST', {
          recipient_id: recipient.id, title: data.get('title'), url: data.get('url'),
          store: data.get('store'), order_number: data.get('order_number'),
          price_cents: cents(data.get('price')), status: data.get('status')
        });
        updateGift(item);
        if ((filter === 'To Buy' && item.status !== 'idea') || (filter === 'Wrapped' && item.status !== 'wrapped') ||
          (filter === 'Needs Gift' && !needsGift(recipient))) filter = 'All';
      }
      editorOpen = false;
    } catch (cause) {
      dialogError = message(cause);
    } finally {
      pending = false;
    }
  }

  function confirmRemoval(type: Removal['type'], id: string, name: string) {
    removal = { type, id, name };
    dialogError = '';
    removalOpen = true;
  }

  async function remove() {
    if (!removal || !tracker || pending) return;
    const { type, id } = removal;
    pending = true;
    dialogError = '';
    try {
      await api('/api/tracker/' + type + '/' + id, 'DELETE');
      if (type === 'recipients') tracker.recipients = tracker.recipients.filter((recipient) => recipient.id !== id);
      else {
        const recipient = tracker.recipients.find((entry) => entry.items.some((item) => item.id === id));
        if (recipient) recipient.items = recipient.items.filter((item) => item.id !== id);
      }
      removalOpen = false;
    } catch (cause) {
      dialogError = message(cause);
    } finally {
      pending = false;
    }
  }
</script>

<svelte:head><title>Gift Tracker · Stash</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#snippet leadOptions()}
  <option value="">Unassigned</option>
  {#each tracker?.members ?? [] as member (member.id)}<option value={member.id}>{member.name}{member.id === user?.id ? ' (you)' : ''}</option>{/each}
{/snippet}

<header class="site-header"><div class="shell header-inner">
  <Brand />
  {#if user}
    <div class="header-actions">
      <a class="button button-ghost" href="/app">My Wishlists</a>
      <ProfileMenu {user} onupdate={(profile) => {
        user = profile;
        const member = tracker?.members.find((entry) => entry.id === profile.id);
        if (member) member.name = profile.name;
      }} onsignout={logout} />
    </div>
  {/if}
</div></header>

<main class="shell page-shell tracker">
  {#if loading}
    <p class="muted" role="status">Opening your Gift Tracker…</p>
  {:else if error && !tracker}
    <p class="error" role="alert">{error}</p>
    <Button class="mt-3" onclick={load}>Try again</Button>
  {:else if tracker}
    <div class="tracker-heading">
      <h1>Gift Tracker</h1>
      <Button variant="accent" onclick={shareTracker}><Share2 size={17} /> Share Tracker</Button>
    </div>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <dl class="tracker-summary" aria-label="Gift Tracker summary">
      <div><dt>Open recipients</dt><dd>{openCount}</dd></div>
      <div><dt>Bought</dt><dd>{boughtCount}</dd></div>
      <div><dt>Wrapped</dt><dd>{wrappedCount}</dd></div>
      <div><dt>Total spent</dt><dd>{price(spent)}</dd></div>
    </dl>

    <form class="recipient-add" onsubmit={addRecipient} aria-label="Add recipient">
      <label class="field">Recipient name<input name="name" placeholder="e.g. Aunt Linda" required maxlength="100" /></label>
      <label class="field">Lead<select name="lead">{@render leadOptions()}</select></label>
      <Button type="submit" variant="dark" disabled={adding}><Plus size={17} /> {adding ? 'Adding…' : 'Add recipient'}</Button>
    </form>
    {#if addError}<p class="error" role="alert">{addError}</p>{/if}

    <div class="filters tracker-filters" role="group" aria-label="Filter Gift Tracker">
      {#each filters as option}
        <button type="button" class="pill" aria-pressed={filter === option} onclick={() => { filter = option; }}>{option}</button>
      {/each}
    </div>

    {#if visible.length}
      <div class="recipient-list">
        {#each visible as recipient (recipient.id)}
          <section class="recipient-card" aria-label={recipient.name}>
            <div class="recipient-heading">
              <div class="recipient-copy">
                <div class="recipient-title"><h2>{recipient.name}</h2>
                  {#if needsGift(recipient)}<span class="needs-gift">Needs Gift</span>{/if}
                </div>
                <div class="recipient-meta">
                  <span>Lead · {memberNames.get(recipient.lead_user_id ?? '') ?? 'Unassigned'}</span>
                  {#if recipient.budget_cents !== null}<span>Budget · {price(recipient.budget_cents)}</span>{/if}
                </div>
              </div>
              <div class="recipient-actions">
                <Button onclick={() => openEditor('gift', recipient)}><Plus size={16} /> Add gift</Button>
                <button type="button" class="icon-button" aria-label={'Edit ' + recipient.name} onclick={() => openEditor('recipient', recipient)}><Pencil size={17} /></button>
                <button type="button" class="icon-button danger-text" aria-label={'Delete ' + recipient.name} onclick={() => confirmRemoval('recipients', recipient.id, recipient.name)}><Trash2 size={17} /></button>
              </div>
            </div>
            {#if recipient.notes}<p class="item-notes mt-2">{recipient.notes}</p>{/if}
            {#if recipient.items.length}
              <ul class="gift-list">
                {#each shownGifts(recipient) as item (item.id)}
                  <TrackerGiftRow {item} onupdate={updateGift} ondelete={() => confirmRemoval('items', item.id, item.title)} />
                {/each}
              </ul>
            {:else}
              <p class="muted mt-3">No gifts yet.</p>
            {/if}
          </section>
        {/each}
      </div>
    {:else if recipients.length}
      <Empty title="No matches" description="Try another filter." />
    {:else}
      <Empty title="No recipients yet" description="Add someone to start planning their gifts." />
    {/if}
  {/if}
</main>

<Modal bind:open={sharing} title="Share Tracker" description="Send this link to someone with a Stash account so they can join your tracker.">
  <div class="stack">
    {#if copyMessage}<p class="notice" role="status">{copyMessage}</p>{/if}
    <label class="field">Invite link<input readonly value={inviteLink} onclick={(event) => event.currentTarget.select()} /></label>
    <div>
      <h3 class="font-semibold">Tracker members</h3>
      <ul class="mt-2 grid gap-1">
        {#each tracker?.members ?? [] as member (member.id)}
          <li>{member.name}{member.id === user?.id ? ' (you)' : ''}</li>
        {/each}
      </ul>
    </div>
    <div class="modal-actions"><Button onclick={() => { sharing = false; }}>Done</Button></div>
  </div>
</Modal>

{#if editor}
  <Modal bind:open={editorOpen} title={editor.type === 'recipient' ? 'Edit recipient' : 'Add gift for ' + editor.recipient.name} canClose={() => !pending}>
    <form class="stack" onsubmit={saveEditor}>
      {#if editor.type === 'recipient'}
        <label class="field">Name<input name="name" value={editor.recipient.name} required maxlength="100" /></label>
        <div class="form-grid">
          <label class="field">Lead
            <select name="lead" value={editor.recipient.lead_user_id ?? ''}>{@render leadOptions()}</select>
          </label>
          <label class="field">Budget ($)<input name="budget" type="number" min="0" step="0.01" value={editor.recipient.budget_cents === null ? '' : (editor.recipient.budget_cents / 100).toFixed(2)} /></label>
        </div>
        <label class="field">Notes<textarea name="notes" rows="3" maxlength="4000" value={editor.recipient.notes}></textarea></label>
      {:else}
        <label class="field">Gift name<input name="title" required maxlength="200" /></label>
        <label class="field">Link<input name="url" type="url" maxlength="4096" /></label>
        <div class="form-grid">
          <label class="field">Store<input name="store" maxlength="200" /></label>
          <label class="field">Order number<input name="order_number" maxlength="200" /></label>
          <label class="field">Price ($)<input name="price" type="number" min="0" step="0.01" /></label>
          <label class="field">Status<select name="status"><option value="idea">Idea</option><option value="bought">Bought</option><option value="wrapped">Wrapped</option></select></label>
        </div>
      {/if}
      {#if dialogError}<p class="error" role="alert">{dialogError}</p>{/if}
      <div class="modal-actions">
        <Button onclick={() => { editorOpen = false; }} disabled={pending}>Cancel</Button>
        <Button type="submit" variant="accent" disabled={pending}>{pending ? 'Saving…' : editor.type === 'recipient' ? 'Save recipient' : 'Add gift'}</Button>
      </div>
    </form>
  </Modal>
{/if}

{#if removal}
  <Modal bind:open={removalOpen} title={'Delete ' + removal.name + '?'} description={removal.type === 'recipients' ? 'This will also delete their gifts from the tracker.' : undefined} canClose={() => !pending}>
    {#if dialogError}<p class="error" role="alert">{dialogError}</p>{/if}
    <div class="modal-actions">
      <Button onclick={() => { removalOpen = false; }} disabled={pending}>Cancel</Button>
      <Button variant="danger" onclick={remove} disabled={pending}>{pending ? 'Deleting…' : 'Delete'}</Button>
    </div>
  </Modal>
{/if}

<style>
  .tracker { max-width: 930px; }
  .tracker-heading { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 20px; }
  h1 { font-size: clamp(2rem, 5vw, 3.35rem); line-height: 1.07; font-weight: 770; letter-spacing: -.05em; }
  .tracker-summary { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px; margin: 0 0 20px; }
  .tracker-summary > div { min-width: 0; padding: 13px 15px; background: var(--surface); border: 1px solid var(--line); border-radius: 12px; }
  dt { font-size: .79rem; font-weight: 650; color: var(--muted); }
  dd { font-size: clamp(1.15rem, 4vw, 1.65rem); font-weight: 740; letter-spacing: -.035em; overflow-wrap: anywhere; }
  .recipient-add { display: grid; grid-template-columns: minmax(0, 2fr) minmax(110px, 1fr) auto; gap: 10px; align-items: end; padding: 14px; border: 1px solid var(--line); border-radius: 13px; background: var(--surface); margin-bottom: 12px; }
  .tracker-filters { margin-top: 23px; }
  .recipient-list { display: grid; gap: 14px; }
  .recipient-card { min-width: 0; padding: 15px 18px; border: 1px solid var(--line); border-radius: 14px; background: var(--surface); }
  .recipient-heading, .recipient-title, .recipient-meta, .recipient-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; }
  .recipient-heading { justify-content: space-between; }
  .recipient-copy, .recipient-title h2 { min-width: 0; overflow-wrap: anywhere; }
  .recipient-title h2 { font-size: 1.25rem; font-weight: 750; letter-spacing: -.025em; }
  .recipient-meta { color: var(--muted); font-size: .82rem; margin-top: 3px; }
  .needs-gift { display: inline-flex; padding: 3px 8px; border-radius: 99px; background: var(--accent-tint); color: var(--accent-ink); font-size: .74rem; font-weight: 750; }
  .gift-list { margin-top: 13px; }
  .gift-list :global(li:last-child) { padding-bottom: 0; }
  @media (max-width: 540px) {
    .tracker-summary, .recipient-add { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .recipient-add > label:first-child { grid-column: 1 / -1; }
    .recipient-card { padding-inline: 12px; }
  }
</style>
