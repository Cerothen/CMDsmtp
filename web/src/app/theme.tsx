import { createContext, useContext } from 'react';

export const ThemeCtx = createContext<{ theme: string; set: (id: string) => void; preview: (id: string | null) => void }>({ theme: '', set: () => {}, preview: () => {} });
export const useTheme = () => useContext(ThemeCtx);
