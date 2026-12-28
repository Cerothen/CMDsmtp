import { Alert, Button, CopyButton, Group, Stack, Text, TextInput } from '@mantine/core';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, type Provider } from '../api/client';
import { finishSignIn, RETURN_PATH } from '../app/SignInReturn';
import { t } from '../i18n';
import { failed } from '../kit/useForm';
import { exact, when } from '../lib/format';

const LOCAL = ['localhost', '127.0.0.1', '[::1]'];
/** Services take only HTTPS with a public name, or localhost. From there, the person pastes the address. */
export function returnAddress(at: { protocol: string; hostname: string; port: string; origin: string } = location) {
  if (at.protocol === 'https:' && at.hostname.includes('.') && !/^[\d.]+$|^\[|\.(local|lan|home|internal|arpa)$/.test(at.hostname)) return at.origin + RETURN_PATH;
  return `http://localhost:${LOCAL.includes(at.hostname) && at.port ? at.port : 8025}${RETURN_PATH}`;
}

export const CopyField = ({ label, hint, value }: { label: string; hint: string; value: string }) => (
  <Group align="flex-start" wrap="nowrap" gap="xs">
    <TextInput style={{ flex: 1 }} label={label} readOnly value={value} description={hint} inputWrapperOrder={['label', 'input', 'description', 'error']} />
    <CopyButton value={value}>{({ copied, copy }) => <Button mt={25} variant="light" onClick={copy}>{t(copied ? 'common.copied' : 'common.copy')}</Button>}</CopyButton>
  </Group>
);

/** Signs in at the service, in a window of its own. */
export function Connect({ provider: p, dirty }: { provider?: Provider; dirty: boolean }) {
  const qc = useQueryClient();
  const [url, setUrl] = useState('');
  const [blocked, setBlocked] = useState(false);
  const [address, setAddress] = useState('');
  const [before, setBefore] = useState(0);
  const begin = useMutation({
    // Opened before the request, since browsers allow a new window only right after a click.
    mutationFn: async (w: Window | null) => {
      try {
        const to = (await api<{ url: string }>('POST', `/providers/${p!.id}/connect`, { back: returnAddress() })).url;
        if (w) { w.opener = null; w.location.href = to; }
        setBlocked(!w); setUrl(to); setBefore(p!.connectedAt); setAddress('');
      } catch (e) {
        w?.close();
        throw e;
      }
    },
    onError: failed,
  });
  const finish = useMutation({ mutationFn: () => finishSignIn(address), onSuccess: () => qc.invalidateQueries() });
  if (!p || dirty) return <Text size="sm" c="dimmed">{t('connect.saveFirst')}</Text>;
  const waiting = url && p.connectedAt === before && !finish.data?.ok;
  return (
    <Stack gap="sm">
      <Group justify="space-between" wrap="nowrap">
        <div>
          <Text size="sm">{p.connectedAt ? (p.account ? t('connect.as', { account: p.account }) : t('connect.connected')) : t('connect.notYet')}</Text>
          {p.connectedAt > 0 && <Text size="xs" c="dimmed" title={exact(p.connectedAt)}>{t('connect.renewed', { when: when(p.connectedAt) })}</Text>}
        </div>
        <Button variant={p.connectedAt && !p.problem ? 'light' : 'filled'} loading={begin.isPending} onClick={() => { finish.reset(); begin.mutate(window.open('', '_blank')); }}>{t(p.connectedAt ? 'connect.reconnect' : 'connect.connect')}</Button>
      </Group>
      {p.connectedAt > 0 && p.problem && <Alert color="red" title={t('connect.broken')}>{p.problem}</Alert>}
      {waiting && (
        <>
          {blocked && <Alert color="orange"><Stack gap="xs" align="flex-start">{t('connect.blocked')}<Button size="compact-sm" component="a" href={url} target="_blank" rel="noreferrer">{t('connect.openHere')}</Button></Stack></Alert>}
          <Group align="flex-start" wrap="nowrap" gap="xs">
            <TextInput style={{ flex: 1 }} label={t('connect.paste')} description={t('connect.pasteHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} value={address} error={finish.error?.message ?? (finish.data && !finish.data.ok ? t('connect.refused', { text: finish.data.text }) : undefined)} onChange={(e) => { setAddress(e.currentTarget.value); finish.reset(); }} />
            <Button mt={25} variant="light" disabled={!address.trim()} loading={finish.isPending} onClick={() => finish.mutate()}>{t('connect.finish')}</Button>
          </Group>
        </>
      )}
    </Stack>
  );
}
