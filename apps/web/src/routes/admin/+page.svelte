<script lang="ts">
  import { onMount } from 'svelte';
  import { api, message, APIError } from '#lib/stash.ts';
  import Brand from '#lib/components/Brand.svelte';
  import ThemeSelect from '#lib/components/ThemeSelect.svelte';
  import Button from '#lib/components/ui/Button.svelte';
  import Modal from '#lib/components/ui/Modal.svelte';
  import type { Profile } from '#lib/theme.ts';
  type Account = { id: string; name: string; email: string; created_at: string; last_sign_in_at: string | null; wishlist_count: number };
  let accounts = $state<Account[]>([]);
  let loading = $state(true);
  let error = $state('');
  let admin = $state<Profile>();
  let editing = $state(false);
  let selected = $state<Account>();
  let name = $state('');
  let email = $state('');
  let saving = $state(false);
  let editError = $state('');
  onMount(() => { void (async () => {
    try { [accounts, admin] = await Promise.all([api<Account[]>('/api/app/admin/users'), api<Profile>('/api/app/me')]); }
    catch (cause) { error = cause instanceof APIError && cause.status === 401 ? 'Please sign in to view the admin dashboard.' : message(cause); }
    finally { loading = false; }
  })(); });
  function edit(account: Account) { selected = account; name = account.name; email = account.email; editError = ''; editing = true; }
  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (!selected || saving) return;
    saving = true; editError = '';
    try {
      const updated = await api<Pick<Account, 'id' | 'name' | 'email'>>(`/api/app/admin/users/${selected.id}`, 'PATCH', { name, email });
      accounts = accounts.map(account => account.id === updated.id ? { ...account, ...updated } : account);
      editing = false;
    } catch (cause) { editError = message(cause); }
    finally { saving = false; }
  }
  function date(value: string) { const parsed = new Date(value); return Number.isNaN(parsed.valueOf()) ? value : parsed.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' }); }
</script>
<svelte:head><title>Admin · Stash</title><meta name="robots" content="noindex" /></svelte:head>
<header class="site-header"><div class="shell header-inner"><Brand /><div class="header-actions"><a class="button button-outline" href="/app">Back to wishlists</a><ThemeSelect /></div></div></header>
<main class="shell page-shell admin-page">
  <p class="admin-eyebrow">YOUR STASH</p><h1>People &amp; accounts</h1>
  <p class="muted">A private overview of the people added to your Stash.</p>
  {#if loading}<p class="muted admin-message">Loading accounts…</p>
  {:else if error}<p class="error admin-message" role="alert">{error} <a href="/login">Sign in</a></p>
  {:else}
    <div class="admin-summary"><strong>{accounts.length}</strong><span>{accounts.length === 1 ? 'account' : 'accounts'}</span></div>
    <p class="muted admin-note">Accounts are created when invited. Sign-in activity is recorded starting with this update; earlier activity is unavailable.</p>
    <div class="admin-table-wrap"><table class="admin-table"><thead><tr><th>Name</th><th>Email</th><th>Added</th><th>Last sign-in</th><th>Lists</th><th><span class="sr-only">Actions</span></th></tr></thead><tbody>
      {#each accounts as account (account.id)}<tr><td><strong>{account.name}</strong></td><td>{account.email}</td><td>{date(account.created_at)}</td><td>{account.last_sign_in_at ? date(account.last_sign_in_at) : 'Not recorded'}</td><td>{account.wishlist_count}</td><td><Button onclick={() => edit(account)} aria-label={`Edit ${account.name}`}>Edit</Button></td></tr>{/each}
    </tbody></table></div>
  {/if}
</main>

<Modal bind:open={editing} title="Edit account">
  <form class="stack" onsubmit={save}>
    <label class="field">Name<input bind:value={name} required maxlength="100" autocomplete="name" /></label>
    <label class="field">Sign-in email<input type="email" bind:value={email} required maxlength="254" readonly={selected?.id === admin?.id} /></label>
    {#if selected?.id === admin?.id}<p class="muted">Your admin email is configured in ADMIN_EMAILS.</p>{:else}<p class="muted">Changing the email invalidates any unused sign-in links for this account.</p>{/if}
    {#if editError}<p class="error" role="alert">{editError}</p>{/if}
    <div class="modal-actions"><Button onclick={() => { editing = false; }}>Cancel</Button><Button type="submit" variant="accent" disabled={saving}>{saving ? 'Saving…' : 'Save changes'}</Button></div>
  </form>
</Modal>
