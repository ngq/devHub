// Runs synchronously in the document head as well as in the settings store.
// Keep this function self-contained: Vite embeds it before the first paint.
export function loadAppearance(): Appearance {
  const defaults = { uiStyle: 'graphite', colorScheme: 'system', density: 'standard' } as const;
  try {
    const saved = localStorage.getItem('devhub_ui_style_v3');
    const uiStyle = saved ?? (localStorage.getItem('devhub_ui_style_v2') === 'mono' ? 'mono' : 'graphite');
    const colorScheme = localStorage.getItem('devhub_theme');
    const density = localStorage.getItem('devhub_density');
    return {
      uiStyle: uiStyle === 'mono' || uiStyle === 'forest' || uiStyle === 'ocean' ? uiStyle : defaults.uiStyle,
      colorScheme: colorScheme === 'light' || colorScheme === 'dark' ? colorScheme : defaults.colorScheme,
      density: density === 'compact' ? density : defaults.density,
    } as const;
  } catch {
    return defaults;
  }
}

export interface Appearance {
  uiStyle: 'graphite' | 'ocean' | 'forest' | 'mono';
  colorScheme: 'system' | 'light' | 'dark';
  density: 'standard' | 'compact';
}
