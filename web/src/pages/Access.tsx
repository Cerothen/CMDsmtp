import { Alert, Badge, Button, Center, Checkbox, Code, Fieldset, Group, Loader, NumberInput, PasswordInput, SimpleGrid, Stack, Switch, Text, TextInput } from '@mantine/core';
import { IconPlus } from '@tabler/icons-react';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { api, useRows, useSession, type ApiToken, type Oidc } from '../api/client';
import { t } from '../i18n';
import { DataTable } from '../kit/DataTable';
import { EditorWindow, registerEditor, useEditor } from '../kit/EditorStack';
import { info } from '../kit/parts';
import { useForm } from '../kit/useForm';
import { useRemove } from '../kit/useRemove';
import { TagsField } from '../kit/TagsField';
import { exact, when } from '../lib/format';
import { CopyField } from './Connect';

const ORDER = { inputWrapperOrder: ['label', 'input', 'description', 'error'] as ('label' | 'input' | 'description' | 'error')[] };

export function SignInSettings() {
  const { data, error } = useQuery({ queryKey: ['oidc'], queryFn: () => api<Oidc>('GET', '/oidc') });
  if (!data) return error ? <Alert color="red">{error.message}</Alert> : <Center py="md"><Loader size="sm" /></Center>;
  return <OidcForm start={data} />;
}

function OidcForm({ start }: { start: Oidc }) {
  const { d, set, error, save, dirty, restart } = useForm({ ...start.settings, secret: '' });
  const submit = () => save.mutate(() => api('PUT', '/oidc', d).then(() => { restart({ ...d, secret: '' }); return { id: 0 }; }));
  const text = (key: 'label' | 'issuer' | 'clientId' | 'scopes' | 'claim') => ({ value: d[key], error: error(key), autoComplete: 'off', onChange: (e: { currentTarget: { value: string } }) => set({ [key]: e.currentTarget.value }) });
  return (
    <Stack maw={780}>
      <Text size="sm" c="dimmed">{t('oidc.how')}</Text>
      <Switch label={t('oidc.enabled')} checked={d.enabled} onChange={(e) => set({ enabled: e.currentTarget.checked })} />
      {d.enabled && (
        <>
          <Fieldset legend={t('oidc.service')}>
            <Stack gap="sm">
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                <TextInput {...info(t('oidc.label'), t('oidc.labelHint'))} required {...text('label')} />
                <TextInput {...info(t('oidc.issuer'), t('oidc.issuerHint'))} required placeholder="https://login.example.com" {...text('issuer')} />
                <TextInput label={t('oidc.clientId')} required {...text('clientId')} />
                <PasswordInput label={t('oidc.secret')} autoComplete="off" {...ORDER} description={start.secretSet ? t('channels.kept') : undefined} value={d.secret} error={error('secret')} onChange={(e) => set({ secret: e.currentTarget.value })} />
              </SimpleGrid>
              <CopyField label={t('connect.return')} hint={t('connect.returnHint')} value={start.returnAddress} />
            </Stack>
          </Fieldset>
          <Fieldset legend={t('oidc.roles')}>
            <Stack gap="sm">
              <Text size="sm" c="dimmed">{t('oidc.rolesHint')}</Text>
              {(['admins', 'operators', 'viewers'] as const).map((key) => <TagsField key={key} splitChars={[',']} label={t(`oidc.${key}`)} description={t(`oidc.${key}Hint`)} value={d[key]} error={error(key)} onChange={(v) => set({ [key]: v })} />)}
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                <TextInput {...info(t('oidc.claim'), t('oidc.claimHint'))} required {...text('claim')} />
                <TextInput {...info(t('oidc.scopes'), t('oidc.scopesHint'))} required {...text('scopes')} />
              </SimpleGrid>
            </Stack>
          </Fieldset>
        </>
      )}
      <Group justify="flex-end"><Button disabled={!dirty} loading={save.isPending} onClick={submit}>{t('common.save')}</Button></Group>
    </Stack>
  );
}

const SCOPES = ['view', 'mail', 'clients', 'rules', 'admin', 'metrics'];

export function Tokens() {
  const { data, error } = useRows<ApiToken>('tokens');
  const editor = useEditor(), remove = useRemove('tokens');
  if (error && !data) return <Alert color="red">{error.message}</Alert>;
  const expired = (x: ApiToken) => x.expiresAt !== null && x.expiresAt < Date.now();
  return (
    <Stack>
      <Group justify="flex-end"><Button leftSection={<IconPlus size={16} />} onClick={() => editor.open('token', null)}>{t('tokens.new')}</Button></Group>
      <DataTable<ApiToken> rows={data ?? []} loading={!data} empty={t('tokens.empty')} id={(x) => String(x.id)} onBulkDelete={(r) => void remove(r)}
        actions={[{ label: t('common.delete'), color: 'red', onClick: (x) => void remove([x]) }]}
        columns={[
          { key: 'name', title: t('common.name'), card: 'title', filter: 'text', value: (x) => x.name },
          { key: 'scopes', title: t('tokens.scopes'), card: 'line', value: (x) => x.scopes.map((s) => t(`tokens.scope.${s}`)).join(', ') },
          { key: 'by', title: t('tokens.by'), card: 'line', value: (x) => x.createdBy, render: (x) => <span title={exact(x.createdAt)}>{x.createdBy}</span> },
          { key: 'used', title: t('tokens.used'), card: 'line', value: (x) => x.lastUsedAt ?? 0, render: (x) => (x.lastUsedAt ? <span title={exact(x.lastUsedAt)}>{when(x.lastUsedAt)}</span> : t('common.never')) },
          { key: 'expires', title: t('certificates.expires'), card: 'line', value: (x) => x.expiresAt ?? Infinity, render: (x) => (x.expiresAt ? <Group gap="xs">{exact(x.expiresAt)}{expired(x) && <Badge variant="light" color="orange">{t('certificates.expired')}</Badge>}</Group> : t('common.never')) },
        ]} />
    </Stack>
  );
}

function NewToken() {
  const { d, set, error, save, dirty, restart } = useForm({ name: '', scopes: [] as string[], networks: [] as string[], days: 365 });
  const [token, setToken] = useState('');
  const submit = () => save.mutate(() => api<{ id: number; token: string }>('POST', '/tokens', d).then((r) => { setToken(r.token); restart(d); return r; }));
  if (token) return <EditorWindow title={d.name} dirty={false}><Stack gap="sm"><Alert color="orange">{t('tokens.once')}</Alert><CopyField label={t('tokens.token')} hint={t('tokens.use')} value={token} /><Code block>{`curl -H "Authorization: Bearer ..." ${location.origin}/api/mail`}</Code></Stack></EditorWindow>;
  return (
    <EditorWindow title={t('tokens.new')} dirty={dirty} saving={save.isPending} saveLabel={t('tokens.make')} onSave={submit}>
      <Stack gap="sm">
        <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
        <Checkbox.Group label={t('tokens.scopes')} required value={d.scopes} error={error('scopes')} onChange={(scopes) => set({ scopes })}>
          <Stack gap="xs" mt="xs">{SCOPES.map((s) => <Checkbox key={s} value={s} label={t(`tokens.scope.${s}`)} />)}</Stack>
        </Checkbox.Group>
        <NumberInput label={t('tokens.days')} description={t('tokens.daysHint')} {...ORDER} min={0} max={3650} allowDecimal={false} suffix={t('common.days')} value={d.days} error={error('days')} onChange={(v) => set({ days: Number(v) })} />
        <TagsField label={t('tokens.networks')} description={t('tokens.networksHint')} value={d.networks} error={error('networks')} onChange={(networks) => set({ networks })} />
      </Stack>
    </EditorWindow>
  );
}
registerEditor('token', NewToken);

export function Backups() {
  const superuser = useSession().data?.role === 'superuser';
  const { d, set, error, refuse } = useForm({ mail: true, key: false, passphrase: '', password: '' });
  const make = useMutation({
    mutationFn: () => api<{ key: string }>('POST', '/backup', d),
    onError: refuse,
    onSuccess: ({ key }) => { set({ password: '', passphrase: '' }); location.assign(`/api/backup/${key}`); },
  });
  return (
    <Stack maw={780}>
      <Text size="sm" c="dimmed">{t('backup.how')}</Text>
      {!superuser && <Alert color="blue">{t('backup.superuser')}</Alert>}
      {superuser && (
        <Fieldset legend={t('backup.make')}>
          <Stack gap="sm">
            <Checkbox label={t('backup.mail')} description={t('backup.mailHint')} checked={d.mail} onChange={(e) => set({ mail: e.currentTarget.checked })} />
            <Checkbox label={t('backup.key')} description={t('backup.keyHint')} checked={d.key} onChange={(e) => set({ key: e.currentTarget.checked })} />
            <SimpleGrid cols={{ base: 1, sm: 2 }}>
              <PasswordInput label={t('backup.passphrase')} required={d.key} autoComplete="new-password" description={t('backup.passphraseHint')} {...ORDER} value={d.passphrase} error={error('passphrase')} onChange={(e) => set({ passphrase: e.currentTarget.value })} />
              <PasswordInput label={t('backup.password')} required autoComplete="current-password" value={d.password} error={error('password')} onChange={(e) => set({ password: e.currentTarget.value })} />
            </SimpleGrid>
            <Group justify="flex-end"><Button loading={make.isPending} disabled={!d.password} onClick={() => make.mutate()}>{t('backup.download')}</Button></Group>
          </Stack>
        </Fieldset>
      )}
      <Fieldset legend={t('backup.restore')}>
        <Stack gap="sm">
          <Text size="sm">{t('backup.restoreHow')}</Text>
          <Code block>{'cmdsmtp restore --file cmdsmtp-backup.zip'}</Code>
          <Text size="sm" c="dimmed">{t('backup.restoreMore')}</Text>
        </Stack>
      </Fieldset>
    </Stack>
  );
}
