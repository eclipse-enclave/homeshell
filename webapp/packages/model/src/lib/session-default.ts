/**
 * The default session option: the `sessions.defaultAgent` setting names one as
 * `<providerId>/<optionId>`, or by a bare option ID (as stored before), which
 * matches the first provider offering it.
 */

/** What session-default matching reads of a provider's session options. */
export interface SessionOptionGroup {
  providerId: string;
  label: string;
  defaultOptionId?: string;
  options: readonly SessionOptionLabelled[];
}

/** Where a preselected session option came from. */
export type SessionDefaultSource = 'setting' | 'provider' | 'first';

export interface SessionSelection {
  providerId: string;
  optionId: string;
  source: SessionDefaultSource;
}

/** What naming a session option in a picker reads. */
export interface SessionOptionLabelled {
  id: string;
  label: string;
  extension?: boolean;
  origin?: string;
}

/**
 * How a session option is named in a picker. One installed from an extension says
 * where from, as `enclave tools list` does, or that it is installed when that is unknown.
 */
export function sessionOptionLabel(option: Omit<SessionOptionLabelled, 'id'>): string {
  if (!option.extension) return option.label;
  return `${option.label} (${option.origin || 'installed extension'})`;
}

/** The setting value naming one provider's session option. */
export function sessionOptionKey(providerId: string, optionId: string): string {
  return `${providerId}/${optionId}`;
}

/**
 * The provider and option a setting value names among groups, or null when none
 * offers it. A value without a `/` is a bare option ID.
 */
export function findSessionOption(
  groups: readonly SessionOptionGroup[],
  value: string | undefined,
): { providerId: string; optionId: string } | null {
  if (!value) return null;
  const slash = value.indexOf('/');
  if (slash >= 0) {
    const providerId = value.slice(0, slash);
    const optionId = value.slice(slash + 1);
    const group = groups.find((g) => g.providerId === providerId);
    return group?.options.some((o) => o.id === optionId)
      ? { providerId, optionId }
      : null;
  }
  for (const group of groups) {
    if (group.options.some((o) => o.id === value)) {
      return { providerId: group.providerId, optionId: value };
    }
  }
  return null;
}

/**
 * The session option a new session's form preselects: the one the setting names
 * (fixed or last used) when offered, else the first provider default (Enclave's
 * `tool`), else the first option. Null when nothing is offered.
 */
export function initialSessionSelection(
  groups: readonly SessionOptionGroup[],
  preferred?: string,
): SessionSelection | null {
  const named = findSessionOption(groups, preferred);
  if (named) return { ...named, source: 'setting' };
  for (const group of groups) {
    const id = group.defaultOptionId;
    if (id && group.options.some((o) => o.id === id)) {
      return { providerId: group.providerId, optionId: id, source: 'provider' };
    }
  }
  const first = groups.find((g) => g.options.length > 0);
  return first
    ? { providerId: first.providerId, optionId: first.options[0].id, source: 'first' }
    : null;
}

/**
 * The option a picker selects when the user switches to a provider: the one it
 * opened on if that is this provider's, so switching back restores it, else the
 * provider's own default, else its first option.
 */
export function providerSessionOption(
  group: SessionOptionGroup,
  initial: SessionSelection | null,
): string | undefined {
  const offered = (id?: string) => id !== undefined && group.options.some((o) => o.id === id);
  if (initial?.providerId === group.providerId && offered(initial.optionId)) {
    return initial.optionId;
  }
  if (offered(group.defaultOptionId)) return group.defaultOptionId;
  return group.options[0]?.id;
}
