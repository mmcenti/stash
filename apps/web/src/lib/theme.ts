export type Theme = 'system' | 'light' | 'dark';
type ExplicitTheme = Exclude<Theme, 'system'>;

export type Profile = {
  id: string;
  name: string;
  email: string;
  default_theme: Theme;
  is_admin: boolean;
};

const browserThemeKey = 'stash_theme';
const profileThemeKey = (id: string) => 'stash_profile_theme:' + id;

export function currentTheme(): Theme {
  const theme = document.documentElement.dataset.theme;
  return theme === 'dark' || theme === 'light' ? theme : 'system';
}

export function setTheme(theme: Theme) {
  if (theme === 'system') delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = theme;
  try { localStorage.setItem(browserThemeKey, theme); } catch { /* The page still uses the selected theme. */ }
}

export function applyProfileTheme(profile: Profile) {
  let theme = profile.default_theme;
  try {
    const key = profileThemeKey(profile.id);
    const saved = localStorage.getItem(key);
    if (saved) {
      const [savedDefault, override] = saved.split(':');
      if (savedDefault === profile.default_theme && (override === 'light' || override === 'dark')) {
        theme = override;
      } else {
        localStorage.removeItem(key);
      }
    }
  } catch { /* Without local storage, use the saved account default. */ }
  setTheme(theme);
}

export function switchProfileTheme(profile: Profile, theme: ExplicitTheme) {
  try {
    localStorage.setItem(profileThemeKey(profile.id), profile.default_theme + ':' + theme);
  } catch { /* The switch still applies to this page. */ }
  setTheme(theme);
}

export function observeBrowserTheme(callback: (theme: Theme) => void) {
  function onStorage(event: StorageEvent) {
    if (event.key !== browserThemeKey && event.key !== null) return;
    const value = event.newValue;
    const theme = value === 'light' || value === 'dark' ? value : 'system';
    if (theme === 'system') delete document.documentElement.dataset.theme;
    else document.documentElement.dataset.theme = theme;
    callback(theme);
  }
  window.addEventListener('storage', onStorage);
  return () => window.removeEventListener('storage', onStorage);
}
