<script lang="ts">
  import { ArrowRight, EyeOff, Gift, Mail, Moon, Sparkles, Sun, UserRoundX } from '@lucide/svelte';
  import Brand from './Brand.svelte';
  import { onMount } from 'svelte';
  import { currentTheme, observeBrowserTheme, setTheme, type Theme } from '#lib/theme.ts';
  import Button from './ui/Button.svelte';
  import { api, message } from '#lib/stash.ts';

  let { redirect }: { redirect?: string } = $props();
  let email = $state('');
  let status = $state('');
  let error = $state('');
  let pending = $state(false);
  let theme = $state<Theme>('system');
  let systemDark = $state(false);
  let dark = $derived(theme === 'dark' || (theme === 'system' && systemDark));

  onMount(() => {
    theme = currentTheme();
    const preference = window.matchMedia('(prefers-color-scheme: dark)');
    systemDark = preference.matches;
    function updatePreference(event: MediaQueryListEvent) { systemDark = event.matches; }
    preference.addEventListener('change', updatePreference);
    const stopObserving = observeBrowserTheme((value) => { theme = value; });
    return () => { preference.removeEventListener('change', updatePreference); stopObserving(); };
  });

  function toggleTheme() {
    theme = dark ? 'light' : 'dark';
    setTheme(theme);
  }

  async function signIn(event: SubmitEvent) {
    event.preventDefault();
    if (pending) return;
    error = '';
    status = '';
    pending = true;
    try {
      const result = await api<{ message: string }>('/api/auth/login', 'POST', { email, redirect });
      status = result.message;
    } catch (cause) {
      error = message(cause);
    } finally {
      pending = false;
    }
  }
</script>

<svelte:head>
  <title>{redirect ? 'Join Gift Tracker · Stash' : 'Stash · Shared wishlists'}</title>
  {#if redirect}<meta name="robots" content="noindex, nofollow" />
  {:else}<meta name="description" content="Self-hosted, invite-only wishlists. Gift buyers never need an account." />{/if}
</svelte:head>

<header class="site-header"><div class="shell header-inner"><Brand /><div class="header-actions"><a class="github-link" href="https://github.com/mmcenti/stash" target="_blank" rel="noopener noreferrer"><svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="currentColor"><path d="M12 .9a11.1 11.1 0 0 0-3.51 21.63c.56.1.76-.24.76-.53v-2.06c-3.09.67-3.74-1.31-3.74-1.31-.51-1.29-1.24-1.63-1.24-1.63-1.01-.69.08-.68.08-.68 1.12.08 1.7 1.15 1.7 1.15.99 1.7 2.6 1.21 3.23.93.1-.72.39-1.21.71-1.49-2.47-.28-5.07-1.23-5.07-5.49 0-1.21.43-2.2 1.14-2.98-.11-.28-.49-1.41.11-2.94 0 0 .93-.3 3.05 1.14a10.6 10.6 0 0 1 5.55 0c2.12-1.44 3.05-1.14 3.05-1.14.6 1.53.22 2.66.11 2.94.71.78 1.14 1.77 1.14 2.98 0 4.27-2.6 5.2-5.08 5.48.4.35.75 1.02.75 2.06v3.05c0 .29.2.64.77.53A11.1 11.1 0 0 0 12 .9Z" /></svg> GitHub</a><button type="button" class="landing-theme-toggle" onclick={toggleTheme} aria-label={dark ? 'Switch to light theme' : 'Switch to dark theme'}>{#if dark}<Sun size={17} aria-hidden="true" /> Light{:else}<Moon size={17} aria-hidden="true" /> Dark{/if}</button></div></div></header>
<main class={redirect ? 'shell page-shell max-w-lg' : 'shell landing'}>
  {#if !redirect}
  <section class="landing-hero">
    <div>
      <div class="landing-label"><Gift size={16} /> Self-hosted · Zero-account gifting</div>
      <h1>Wishlists without the <em>bloat.</em></h1>
      <p>Paste a link to add items. Share one URL with family and friends—no accounts required to claim gifts, and surprises stay hidden until you're ready.</p>
      <div class="landing-preview" aria-label="Example wishlist">
        <div class="preview-top"><span>THE WISHLIST</span><span aria-hidden="true">✳</span></div>
        <div class="preview-item"><span><strong>Makita 3×21&quot; Belt Sander</strong><small>Tools · $189</small></span><span class="preview-badge preview-pick">★ Top Pick</span></div>
        <div class="preview-item"><span><strong>Baratza Encore Burr Grinder</strong><small>Coffee · $149</small></span><span class="preview-badge preview-purchased"><EyeOff size={12} /> Purchased</span></div>
      </div>
    </div>
    <div class="landing-features">
      <div><UserRoundX size={17} /> No buyer accounts</div>
      <div><EyeOff size={17} /> Surprise mode</div>
      <div><Sparkles size={17} /> 1-click link scraping</div>
    </div>
  </section>
  {/if}
  <section class="login-panel" aria-labelledby="sign-in-title">
    <div class="login-icon"><Mail size={25} strokeWidth={1.75} /></div>
    <h2 id="sign-in-title">{redirect ? 'Sign in to join Gift Tracker' : 'Owner Sign In'}</h2>
    <p class="muted">{redirect ? 'Use your invited Stash email. The sign-in link will bring you back to this tracker invite.' : 'Enter your invited email for a magic sign-in link.'}</p>
    <form class="stack" onsubmit={signIn}>
      <label class="field">Email address<input type="email" bind:value={email} autocomplete="email" placeholder="you@example.com" required /></label>
      <Button type="submit" variant="accent" disabled={pending} class="w-full">{pending ? 'Sending…' : 'Email me a sign-in link'} <ArrowRight size={17} /></Button>
      {#if status}<p class="notice" role="status">{status}</p>{/if}
      {#if error}<p class="error" role="alert">{error}</p>{/if}
    </form>
    <p class="login-note">Shopping for someone? Use the direct share link they sent you—no login needed.</p>
  </section>
</main>
