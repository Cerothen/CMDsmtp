import '@mantine/core/styles.css';
import '@mantine/notifications/styles.css';
import 'mantine-datatable/styles.css';
import '@fontsource/outfit/600.css';
import './app.css';
import { MantineProvider } from '@mantine/core';
import { Notifications } from '@mantine/notifications';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { useEffect, useMemo, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { Root } from './app/Root';
import { ThemeCtx } from './app/theme';
import { ABOVE_WINDOWS, applyThemeVars, mantineTheme, themeById } from './app/themes';
import { rememberedLanguage, setLanguage, useLanguage } from './i18n';
import { HelpProvider } from './help/help';
import { ConfirmProvider } from './kit/Confirm';

const queries = new QueryClient({ defaultOptions: { queries: { staleTime: 10_000, retry: (n, e) => n < 2 && (e as { status?: number }).status === 0 } } });

function App() {
  // The browser remembers the theme too, so that the page doesn't change colour while it loads.
  const [chosen, setChosen] = useState(() => localStorage.getItem('theme') ?? '');
  const [shown, preview] = useState<string | null>(null);
  const th = themeById(shown ?? chosen);
  const theme = useMemo(() => mantineTheme(th), [th]);
  useEffect(() => applyThemeVars(th), [th]);
  const ctx = useMemo(() => ({ theme: themeById(chosen).id, set: (id: string) => { localStorage.setItem('theme', id); setChosen(id); }, preview }), [chosen]);
  return (
    <MantineProvider theme={theme} forceColorScheme={th.scheme}>
      <Notifications position="top-right" zIndex={ABOVE_WINDOWS + 100} />
      <ThemeCtx.Provider value={ctx}><ConfirmProvider key={useLanguage()}><HelpProvider><Root /></HelpProvider></ConfirmProvider></ThemeCtx.Provider>
    </MantineProvider>
  );
}

const start = () => createRoot(document.getElementById('root')!).render(<QueryClientProvider client={queries}><App /></QueryClientProvider>);
// Without its texts the page still works, in English.
setLanguage(rememberedLanguage()).then(start, start);
