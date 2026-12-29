import { ActionIcon, Anchor, Box, Group, Popover, Progress, Text, TextInput, type TextInputProps } from '@mantine/core';
import { IconInfoCircle } from '@tabler/icons-react';
import { helpHref, target } from '../help/docs';
import { useEscape } from '../help/escape';
import { useHelp } from '../help/help';
import { plainClick } from '../help/HelpDoc';
import { t } from '../i18n';
import { useState, type ReactNode } from 'react';

/** An item's colour before its name. */
export const ColorDot = ({ color }: { color?: string }) => (color ? <Box component="span" aria-hidden style={{ display: 'inline-block', width: 10, height: 10, borderRadius: '50%', background: color, flexShrink: 0 }} /> : null);
export const Named = ({ color, children }: { color?: string; children: ReactNode }) => <Group gap={6} wrap="nowrap"><ColorDot color={color} /><span>{children}</span></Group>;

/** A thin bar beside a number. `label` says the same in words. */
export function Bar({ parts, full, label }: { parts: { value: number; color: string }[]; full: number; label: string }) {
  if (full <= 0) return null;
  return <Progress.Root size={8} role="img" aria-label={label} title={label}>{parts.filter((x) => x.value > 0).map((x) => <Progress.Section key={x.color} withAria={false} value={Math.min(100, (100 * x.value) / full)} color={x.color} />)}</Progress.Root>;
}

/** Label left and dimmed, value right: the lines of a status card. */
export const Line = ({ label, children }: { label: string; children: ReactNode }) => <Group justify="space-between" gap="xs" wrap="nowrap"><Text size="sm" c="dimmed">{label}</Text><Text size="sm" ta="right" component="div">{children}</Text></Group>;

/** The (i) that explains one field. It sits inside a <label>, which must not react to it. `more` links to an article, only where there is more to say. */
export function Info({ text, more }: { text: string; more?: string }) {
  const [opened, setOpened] = useState(false);
  const { show } = useHelp();
  useEscape(opened, () => setOpened(false));
  return (
    <Popover width={300} position="top" withArrow shadow="md" opened={opened} onChange={setOpened} withinPortal>
      <Popover.Target>
        <ActionIcon variant="transparent" size={18} color="gray" className="ui-info" aria-label={t('common.whatIsThis')} onClick={(e) => { e.preventDefault(); e.stopPropagation(); setOpened((o) => !o); }}><IconInfoCircle size={15} /></ActionIcon>
      </Popover.Target>
      <Popover.Dropdown onClick={(e) => e.stopPropagation()}>
        <Text size="sm" fw={400}>{text}</Text>
        {more && <Anchor size="sm" href={helpHref(target(more))} onClick={(e) => { if (plainClick(e)) { e.preventDefault(); setOpened(false); show(more); } }}>{t('guide.more')}</Anchor>}
      </Popover.Dropdown>
    </Popover>
  );
}
/** <TextInput {...info('Color', 'Shown as a dot beside the name.')} /> */
export const info = (label: string, text: string, more?: string) => ({ label: <>{label}<Info text={text} more={more} /></>, 'aria-label': label });

/** Answers with what to do, or '' when the text is fine. */
export type Rule = (v: string) => string;
/** Marks a wrong text once the field was left, and stops as soon as it is right. */
export function CheckedInput({ rule, error, ...p }: Omit<TextInputProps, 'value'> & { rule: Rule; value: string }) {
  const [left, setLeft] = useState(!!p.value);
  return <TextInput {...p} error={error ?? ((left && rule(p.value)) || undefined)} onBlur={(e) => { setLeft(true); p.onBlur?.(e); }} />;
}
