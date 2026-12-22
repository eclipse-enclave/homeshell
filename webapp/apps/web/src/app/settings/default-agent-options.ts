import type { SelectOption } from '@homeshell/components';
import {
  findSessionOption,
  sessionOptionKey,
  sessionOptionLabel,
  type SessionProviderOptions,
} from '@homeshell/model';
import { useFetchedJson } from '../use-fetched-json';

function isGroups(body: unknown): body is SessionProviderOptions[] {
  return Array.isArray(body);
}

/** Fetches the session options on offer from `GET /api/session-options` once on mount. */
export function useSessionOptions() {
  return useFetchedJson('/api/session-options', isGroups);
}

/**
 * The label of a default-agent value: the session option it names, with its
 * provider when more than one provider offers options; undefined when none does.
 */
export function defaultAgentLabel(
  groups: readonly SessionProviderOptions[],
  value: string | undefined,
): string | undefined {
  const found = findSessionOption(groups, value);
  if (!found) return undefined;
  const group = groups.find((g) => g.providerId === found.providerId);
  const option = group?.options.find((o) => o.id === found.optionId);
  if (!group || !option) return undefined;
  const label = sessionOptionLabel(option);
  return groups.length > 1 ? `${label} · ${group.label}` : label;
}

/** The heading of the choices that are not one provider's option. */
const DEFAULT_GROUP = 'Default';

/**
 * The Default agent choices, under the heading Default: the automatic one (a
 * provider's own default, named as such, else the first option) and a stored
 * value no provider offers now (kept so the Select still shows it). Then every
 * option on offer, under its provider's name.
 */
export function defaultAgentOptions(
  groups: readonly SessionProviderOptions[],
  value: string,
): SelectOption[] {
  const providerDefault = groups.find((g) =>
    g.options.some((o) => o.id === g.defaultOptionId),
  );
  const automatic = providerDefault
    ? `${providerDefault.label}'s default: ${defaultAgentLabel(
        [providerDefault],
        providerDefault.defaultOptionId,
      )}`
    : 'First agent offered';
  const offered: SelectOption[] = groups.flatMap((group) =>
    group.options.map((option) => ({
      value: sessionOptionKey(group.providerId, option.id),
      label: sessionOptionLabel(option),
      group: group.label,
    })),
  );
  // Under a heading of their own, so they line up with the grouped options: a
  // native select indents those and cannot be styled otherwise.
  const options: SelectOption[] = [
    { value: '', label: automatic, group: DEFAULT_GROUP },
  ];
  if (value && !offered.some((o) => o.value === value)) {
    const label = defaultAgentLabel(groups, value);
    options.push({
      value,
      label: label ?? `${value} (not available)`,
      group: DEFAULT_GROUP,
    });
  }
  return [...options, ...offered];
}
