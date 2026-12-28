import { Alert, Button, Card, Center, CopyButton, Loader, Stack, Text, Title } from '@mantine/core';
import { useEffect, useState } from 'react';
import { api } from '../api/client';
import { t } from '../i18n';
import { Brand } from '../kit/Brand';

export const RETURN_PATH = '/oauth/callback';
export interface Finished { ok: boolean; text: string; name?: string }
export const finishSignIn = (address: string) => api<Finished>('POST', '/oauth', { address });

/** A request that belongs to the page, not to a render: the code in the address works only once. */
let answer: Promise<Finished> | undefined;

/** Where Google, Microsoft and others send people after they allowed CMDsmtp to send mail. */
export function SignInReturn({ signedIn }: { signedIn: boolean }) {
  const [address] = useState(location.href);
  const [done, setDone] = useState<Finished>();
  const [error, setError] = useState('');
  useEffect(() => {
    if (!signedIn) return;
    answer ??= finishSignIn(address);
    answer.then((x) => { setDone(x); history.replaceState(null, '', RETURN_PATH); }, (e: Error) => setError(e.message));
  }, [signedIn, address]);
  return (
    <Center mih="100dvh" p="md" bg="var(--app-page)">
      <Card withBorder w="100%" maw={420}>
        <Stack>
          <Brand />
          <Title order={3}>{t('connect.title')}</Title>
          {!signedIn && <><Text size="sm">{t('connect.copyHere')}</Text><CopyButton value={address}>{({ copied, copy }) => <Button onClick={copy}>{t(copied ? 'common.copied' : 'connect.copyAddress')}</Button>}</CopyButton></>}
          {signedIn && !done && !error && <Center py="md"><Loader size="sm" /></Center>}
          {error && <Alert color="red">{error}</Alert>}
          {done && <Alert color={done.ok ? 'green' : 'red'}>{done.ok ? t(done.text ? 'connect.doneAs' : 'connect.done', { name: done.name, account: done.text }) : t('connect.refused', { text: done.text })}</Alert>}
          {done?.ok && <Text size="sm" c="dimmed">{t('connect.close')}</Text>}
          {(done || error) && <Button variant="default" component="a" href="/providers">{t('connect.open')}</Button>}
        </Stack>
      </Card>
    </Center>
  );
}
