<script lang="ts">
  import { ChevronDown, LogOut, Moon, UserRound } from '@lucide/svelte';
  import { Popover, Switch } from 'bits-ui';
  import { onMount } from 'svelte';
  import { api, message } from '#lib/stash.ts';
  import { applyProfileTheme, currentTheme, switchProfileTheme, type Profile, type Theme } from '#lib/theme.ts';
  import Button from './ui/Button.svelte';
  import Modal from './ui/Modal.svelte';

  let { user, onupdate, onsignout }:
    { user: Profile; onupdate: (profile: Profile) => void; onsignout: () => void } = $props();

  let open = $state(false);
  let editing = $state(false);
  let name = $state('');
  let defaultTheme = $state<Theme>('system');
  let theme = $state<Theme>('system');
  let systemDark = $state(false);
  let dark = $derived(theme === 'dark' || (theme === 'system' && systemDark));
  let pending = $state(false);
  let error = $state('');
  let initial = $derived(Array.from(user.name)[0]?.toUpperCase() ?? '');

  onMount(() => {
    theme = currentTheme();
    const preference = window.matchMedia('(prefers-color-scheme: dark)');
    systemDark = preference.matches;
    function update(event: MediaQueryListEvent) { systemDark = event.matches; }
    preference.addEventListener('change', update);
    return () => preference.removeEventListener('change', update);
  });

  function changeTheme(checked: boolean) {
    const next = checked ? 'dark' : 'light';
    switchProfileTheme(user, next);
    theme = next;
  }

  function openProfile() {
    open = false;
    name = user.name;
    defaultTheme = user.default_theme;
    error = '';
    editing = true;
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (pending) return;
    error = '';
    pending = true;
    try {
      const patch: { name?: string; default_theme?: Theme } = {};
      if (name.trim() !== user.name) patch.name = name;
      if (defaultTheme !== user.default_theme) patch.default_theme = defaultTheme;
      if (Object.keys(patch).length) {
        const profile = await api<Profile>('/api/app/me', 'PATCH', patch);
        if (profile.default_theme !== user.default_theme) {
          applyProfileTheme(profile);
          theme = currentTheme();
        }
        onupdate(profile);
      }
      editing = false;
    } catch (cause) {
      error = message(cause);
    } finally {
      pending = false;
    }
  }
</script>

<Popover.Root bind:open>
  <Popover.Trigger class="button button-outline profile-trigger" aria-label="Profile menu">
    <span class="avatar">{initial}</span><span class="profile-trigger-name">{user.name}</span><ChevronDown size={15} />
  </Popover.Trigger>
  <Popover.Portal>
    <Popover.Content class="profile-menu" align="end" sideOffset={8}>
      <div class="profile-identity"><strong>{user.name}</strong><span>{user.email}</span></div>
      <div class="profile-section">
        <Button variant="ghost" class="profile-action" onclick={openProfile}><UserRound size={17} /> Edit profile</Button>
      </div>
      {#if user.is_admin}<div class="profile-section"><a class="button button-ghost profile-action" href="/admin">Admin dashboard</a></div>{/if}
      <div class="profile-section">
        <Switch.Root checked={dark} onCheckedChange={changeTheme} class="profile-theme-switch" aria-label="Dark mode">
          <span><Moon size={17} /> Dark mode</span>
          <span class="switch-track" aria-hidden="true"><Switch.Thumb class="switch-thumb" /></span>
        </Switch.Root>
      </div>
      <div class="profile-section">
        <Button variant="ghost" class="profile-action danger-text" onclick={() => { open = false; onsignout(); }}><LogOut size={17} /> Sign out</Button>
      </div>
    </Popover.Content>
  </Popover.Portal>
</Popover.Root>

<Modal bind:open={editing} title="Edit profile">
  <form class="stack" onsubmit={save}>
    <label class="field">Display name<input bind:value={name} required maxlength="100" autocomplete="name" /></label>
    <label class="field">Sign-in email<input type="email" value={user.email} readonly /></label>
    <label class="field">Default theme
      <select bind:value={defaultTheme}>
        <option value="system">System</option>
        <option value="light">Light</option>
        <option value="dark">Dark</option>
      </select>
    </label>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <div class="modal-actions">
      <Button onclick={() => { editing = false; }}>Cancel</Button>
      <Button type="submit" variant="accent" disabled={pending}>{pending ? 'Saving…' : 'Save profile'}</Button>
    </div>
  </form>
</Modal>
