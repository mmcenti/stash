<script lang="ts">
  import { ChevronDown, Monitor, Moon, Sun } from '@lucide/svelte';
  import { onMount } from 'svelte';
  import { currentTheme, observeBrowserTheme, setTheme, type Theme } from '#lib/theme.ts';

  let theme = $state<Theme>('system');

  onMount(() => {
    theme = currentTheme();
    return observeBrowserTheme((value) => { theme = value; });
  });

  function changeTheme(event: Event & { currentTarget: HTMLSelectElement }) {
    theme = event.currentTarget.value as Theme;
    setTheme(theme);
  }
</script>

<span class="theme-control">
    {#if theme === 'light'}<Sun class="theme-icon" size={15} aria-hidden="true" />
    {:else if theme === 'dark'}<Moon class="theme-icon" size={15} aria-hidden="true" />
    {:else}<Monitor class="theme-icon" size={15} aria-hidden="true" />{/if}
    <select value={theme} onchange={changeTheme} aria-label="Theme">
      <option value="system">System</option>
      <option value="light">Light</option>
      <option value="dark">Dark</option>
    </select>
    <ChevronDown class="theme-chevron" size={14} aria-hidden="true" />
</span>
