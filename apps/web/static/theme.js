(() => {
  try {
    const theme = localStorage.getItem('stash_theme');
    if (theme === 'light' || theme === 'dark') document.documentElement.dataset.theme = theme;
  } catch {
    // Without local storage, use the system theme.
  }
})();
