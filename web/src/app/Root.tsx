import { Alert, Button, Center, Loader, Stack } from '@mantine/core';
import { RouterProvider } from '@tanstack/react-router';
import { useEffect } from 'react';
import { useSession } from '../api/client';
import { GuestHelp, isHelp } from '../help/HelpPage';
import { setLanguage, t } from '../i18n';
import { FirstPassword, SignIn } from './SignIn';
import { RETURN_PATH, SignInReturn } from './SignInReturn';
import { router } from './router';
import { useTheme } from './theme';
import { failed } from '../kit/useForm';

/** Shows the app to people who are signed in, and the way in to everybody else. */
export function Root() {
  const { data, error, refetch, isFetching } = useSession();
  const { set } = useTheme();
  const theme = data?.preferences.theme;
  const language = data?.preferences.language;
  useEffect(() => { if (theme) set(theme); }, [theme, set]);
  useEffect(() => { if (language !== undefined) void setLanguage(language).catch(failed); }, [language]);
  if (data === undefined) {
    return (
      <Center mih="100dvh" p="md" bg="var(--app-page)">
        {error ? <Alert color="red"><Stack gap="sm">{error.message}<Button variant="light" loading={isFetching} onClick={() => void refetch()}>{t('common.retry')}</Button></Stack></Alert> : <Loader type="dots" />}
      </Center>
    );
  }
  if (location.pathname === RETURN_PATH) return <SignInReturn signedIn={!!data && !data.mustChangePassword} />;
  if (data === null) return isHelp() ? <GuestHelp /> : <SignIn />;
  if (data.mustChangePassword) return <FirstPassword />;
  return <RouterProvider router={router} />;
}
