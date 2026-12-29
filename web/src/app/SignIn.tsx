import { Alert, Anchor, Button, Card, Center, Divider, Group, PasswordInput, Stack, Text, TextInput, Title } from '@mantine/core';
import { useDocumentTitle } from '@mantine/hooks';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState, type FormEvent, type ReactNode } from 'react';
import { api, ApiError, setSession, type Session } from '../api/client';
import { known, t } from '../i18n';
import { HelpLink } from '../help/help';
import { Brand } from '../kit/Brand';
import { PasswordForm } from './PasswordForm';

function Entry({ title, children }: { title: string; children: ReactNode }) {
  useDocumentTitle(`${title} · ${t('app')}`);
  return (
    <Center mih="100dvh" p="md" bg="var(--app-page)">
      <Card withBorder shadow="md" padding="xl" w="100%" maw={400}>
        <Stack><Group justify="space-between" wrap="nowrap"><Brand /><HelpLink icon to="sign-in.md#sign-in" /></Group><Title order={2}>{title}</Title>{children}</Stack>
      </Card>
    </Center>
  );
}

export function SignIn() {
  const qc = useQueryClient();
  const [username, setName] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState(() => {
    const why = new URLSearchParams(location.search).get('signin');
    return why && known(`oidc.failed.${why}`) ? t(`oidc.failed.${why}`) : '';
  });
  const other = useQuery({ queryKey: ['session', 'ways'], queryFn: () => api<{ oidc: string }>('GET', '/sign-in') }).data?.oidc;
  const [busy, setBusy] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const s = await api<Session>('POST', '/session', { username, password });
      setSession(qc, s);
    } catch (x) {
      setError((x as ApiError).message);
      setPassword('');
      setBusy(false);
    }
  };
  return (
    <Entry title={t('signIn.title')}>
      <form onSubmit={(e) => void submit(e)}>
        <Stack gap="sm">
          {error && <Alert color="red" role="alert">{error}</Alert>}
          <TextInput label={t('signIn.name')} value={username} onChange={(e) => setName(e.currentTarget.value)} autoComplete="username" autoCapitalize="none" autoFocus required withAsterisk={false} />
          <PasswordInput label={t('signIn.password')} value={password} onChange={(e) => setPassword(e.currentTarget.value)} autoComplete="current-password" required withAsterisk={false} />
          <Button type="submit" loading={busy} mt="xs">{t('signIn.submit')}</Button>
          <Text size="xs" c="dimmed">{t('signIn.hint')}</Text>
        </Stack>
      </form>
      {other && <><Divider label={t('oidc.or')} /><Button component="a" href="/api/oidc/start" variant="default">{t('oidc.button', { name: other })}</Button></>}
    </Entry>
  );
}

/** Shown until the generated password was replaced. */
export function FirstPassword() {
  const qc = useQueryClient();
  const signOut = async () => { await api('DELETE', '/session').catch(() => {}); setSession(qc, null); };
  return (
    <Entry title={t('password.first')}>
      <Text size="sm" c="dimmed">{t('password.firstHint')}</Text>
      <PasswordForm onDone={() => void qc.invalidateQueries({ queryKey: ['session'] })} />
      <Anchor component="button" type="button" size="sm" onClick={() => void signOut()}>{t('password.signOut')}</Anchor>
    </Entry>
  );
}
