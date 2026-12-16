<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { Gift } from '@lucide/svelte';
  import { onMount } from 'svelte';
  import Brand from '#lib/components/Brand.svelte';
  import SignIn from '#lib/components/SignIn.svelte';
  import Button from '#lib/components/ui/Button.svelte';
  import { api, APIError, message } from '#lib/stash.ts';
  import { applyProfileTheme, type Profile } from '#lib/theme.ts';

  let loading = $state(true);
  let needsSignIn = $state(false);
  let error = $state('');
  let token = $derived(page.params.invite_token ?? '');
  let valid = $derived(/^[A-Z2-7]{26,128}$/.test(token));

  onMount(() => {
    if (valid) void join();
  });

  async function join() {
    loading = true;
    error = '';
    try {
      const user = await api<Profile>('/api/app/me');
      applyProfileTheme(user);
      await api('/api/tracker/join/' + token, 'POST');
      await goto('/tracker', { replaceState: true });
    } catch (cause) {
      if (cause instanceof APIError && cause.status === 401) needsSignIn = true;
      else if (cause instanceof APIError && cause.status === 404) error = 'This tracker invite is no longer available.';
      else error = message(cause);
    } finally {
      loading = false;
    }
  }
</script>

<svelte:head>
  {#if !needsSignIn}
    <title>Join Gift Tracker · Stash</title><meta name="robots" content="noindex, nofollow" />
  {/if}
</svelte:head>

{#if needsSignIn}
  <SignIn redirect={'/tracker/join/' + token} />
{:else}
  <header class="site-header"><div class="shell header-inner"><Brand /></div></header>
  <main class="shell page-shell max-w-lg">
    <section class="login-panel" aria-labelledby="join-title">
      <div class="login-icon"><Gift size={24} /></div>
      <h2 id="join-title">Join Gift Tracker</h2>
      {#if !valid}
        <p class="error" role="alert">This tracker invite is invalid.</p>
      {:else if error}
        <p class="error mt-4" role="alert">{error}</p>
        <div class="mt-5 flex flex-wrap gap-2">
          <Button onclick={join}>Try again</Button>
          <a href="/tracker" class="button button-ghost">Open Gift Tracker</a>
        </div>
      {:else if loading}
        <p class="muted" role="status">Opening your tracker invite…</p>
      {/if}
    </section>
  </main>
{/if}
