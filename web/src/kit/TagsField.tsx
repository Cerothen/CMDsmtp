import { TagsInput, type TagsInputProps } from '@mantine/core';

/** Several typed words, such as addresses, networks or names. For existing items there is LinkList. */
export const TagsField = (p: TagsInputProps) => <TagsInput inputWrapperOrder={['label', 'input', 'description', 'error']} splitChars={[',', ' ', ';']} {...p} />;
