import { Alert, Button, Group, SegmentedControl, Stack, Text } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useMemo, useState } from 'react';
import { api, type MailView } from '../api/client';
import { t } from '../i18n';
import { cleanMail } from '../lib/mailHtml';

/** The text of a mail as in a mail program: harmless, and without pictures from the internet until somebody wants them. */
export function Formatted({ c }: { c: MailView }) {
  const [images, setImages] = useState(false);
  const [plain, setPlain] = useState(!c.html);
  const clean = useMemo(() => cleanMail(c.html, c.inline, images), [c, images]);
  const frame = useQuery({ queryKey: ['frame', clean.html, images], queryFn: () => api<{ key: string }>('POST', '/frame', { html: clean.html, images }), enabled: !plain, staleTime: 'static', gcTime: 0 });
  return (
    <Stack gap="xs">
      {c.html && c.text && <div><SegmentedControl aria-label={t('mail.tabs.formatted')} data={[{ value: 'html', label: t('mail.asHtml') }, { value: 'text', label: t('mail.asText') }]} value={plain ? 'text' : 'html'} onChange={(v) => setPlain(v === 'text')} /></div>}
      {c.cut && <Alert color="blue">{t('mail.cut')}</Alert>}
      {!plain && clean.blocked && <Alert color="blue"><Group justify="space-between">{t('mail.imagesBlocked')}<Button size="compact-sm" variant="default" onClick={() => setImages(true)}>{t('mail.loadImages')}</Button></Group></Alert>}
      {plain ? <Text size="sm" component="div" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{c.text || t('mail.noText')}</Text>
        : frame.error ? <Alert color="red">{frame.error.message}</Alert>
          : frame.data && <iframe title={t('mail.tabs.formatted')} sandbox="" referrerPolicy="no-referrer" src={`/api/frame/${frame.data.key}`} style={{ width: '100%', height: '55vh', border: '1px solid var(--mantine-color-default-border)', borderRadius: 'var(--mantine-radius-sm)', background: 'white', colorScheme: 'light' }} />}
    </Stack>
  );
}
