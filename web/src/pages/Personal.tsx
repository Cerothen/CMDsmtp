import { Fieldset, Select, SimpleGrid, Stack } from '@mantine/core';
import { useState } from 'react';
import { useSession } from '../api/client';
import { PasswordForm } from '../app/PasswordForm';
import { usePreferences } from '../app/preferences';
import { ThemeChoice } from '../app/ThemeChoice';
import { info } from '../kit/parts';
import { LANGUAGES, t } from '../i18n';
import { Option } from '../kit/Option';

/** What people choose for themselves, whatever their role. */
export function Personal() {
  const { preferences, choose } = usePreferences();
  const [done, setDone] = useState(0);
  return (
    <Stack maw={780}>
      <Fieldset legend={t('account.look')}>
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Option id="account.language"><Select {...info(t('account.language'), t('account.languageHint'))} allowDeselect={false} data={[{ value: '', label: t('account.browserLanguage') }, ...LANGUAGES.map((l) => ({ value: l.id, label: l.name }))]} value={preferences.language} onChange={(v) => choose({ language: v ?? '' })} /></Option>
          <Option id="account.theme"><ThemeChoice /></Option>
        </SimpleGrid>
      </Fieldset>
      {/* Everybody else signs in elsewhere. */}
      {useSession().data?.role === 'superuser' && <Option id="password.title"><Fieldset legend={t('password.title')}><PasswordForm key={done} onDone={() => setDone(done + 1)} /></Fieldset></Option>}
    </Stack>
  );
}
