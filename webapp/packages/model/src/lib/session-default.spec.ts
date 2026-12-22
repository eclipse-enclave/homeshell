import {
  findSessionOption,
  initialSessionSelection,
  providerSessionOption,
  sessionOptionKey,
  sessionOptionLabel,
  type SessionOptionGroup,
} from './session-default';

const local: SessionOptionGroup = {
  providerId: 'local',
  label: 'Local',
  options: [
    { id: 'claude', label: 'Claude Code' },
    { id: 'codex', label: 'Codex' },
  ],
};

const enclave: SessionOptionGroup = {
  providerId: 'enclave',
  label: 'Eclipse Enclave',
  defaultOptionId: 'theia',
  options: [
    { id: 'claude', label: 'Claude' },
    { id: 'theia', label: 'Theia IDE' },
    { id: 'theia-next', label: 'Theia IDE (Next)' },
  ],
};

describe('sessionOptionKey', () => {
  it('joins provider and option', () => {
    expect(sessionOptionKey('enclave', 'theia-next')).toBe('enclave/theia-next');
  });
});

describe('sessionOptionLabel', () => {
  it.each([
    ['a built-in option', { label: 'Theia IDE' }, 'Theia IDE'],
    [
      'an installed extension, with where it came from',
      { label: 'Antigravity', extension: true, origin: 'eclipse-enclave/enclave-extensions' },
      'Antigravity (eclipse-enclave/enclave-extensions)',
    ],
    [
      'an installed extension of unknown origin',
      { label: 'Antigravity', extension: true },
      'Antigravity (installed extension)',
    ],
  ])('names %s', (_, option, want) => {
    expect(sessionOptionLabel(option)).toBe(want);
  });
});

describe('findSessionOption', () => {
  it.each([
    ['a qualified value', 'enclave/claude', { providerId: 'enclave', optionId: 'claude' }],
    ['a bare value, in the first provider offering it', 'claude', { providerId: 'local', optionId: 'claude' }],
    ['a bare value only one provider offers', 'theia-next', { providerId: 'enclave', optionId: 'theia-next' }],
    ['an option its provider does not offer', 'local/theia', null],
    ['an unknown provider', 'remote/claude', null],
    ['an unknown bare value', 'gemini', null],
    ['no value', '', null],
    ['undefined', undefined, null],
  ])('finds %s', (_, value, want) => {
    expect(findSessionOption([local, enclave], value)).toEqual(want);
  });
});

describe('initialSessionSelection', () => {
  it('prefers what the setting names', () => {
    expect(initialSessionSelection([local, enclave], 'enclave/theia-next')).toEqual({
      providerId: 'enclave',
      optionId: 'theia-next',
      source: 'setting',
    });
  });

  it("falls back to a provider's own default when the setting names nothing offered", () => {
    for (const preferred of [undefined, '', 'gemini']) {
      expect(initialSessionSelection([local, enclave], preferred)).toEqual({
        providerId: 'enclave',
        optionId: 'theia',
        source: 'provider',
      });
    }
  });

  it('ignores a provider default that is not offered', () => {
    const stale = { ...enclave, defaultOptionId: 'gemini' };
    expect(initialSessionSelection([stale], undefined)).toEqual({
      providerId: 'enclave',
      optionId: 'claude',
      source: 'first',
    });
  });

  it('falls back to the first option', () => {
    const empty: SessionOptionGroup = { providerId: 'none', label: 'None', options: [] };
    expect(initialSessionSelection([empty, local], undefined)).toEqual({
      providerId: 'local',
      optionId: 'claude',
      source: 'first',
    });
  });

  it('selects nothing when nothing is offered', () => {
    expect(initialSessionSelection([], 'claude')).toBeNull();
  });
});

describe('providerSessionOption', () => {
  const opened = { providerId: 'enclave', optionId: 'theia-next', source: 'setting' } as const;

  it.each([
    ['the option the picker opened on, for its provider', enclave, opened, 'theia-next'],
    ["the provider's own default, for another provider", enclave,
      { ...opened, providerId: 'local', optionId: 'codex' }, 'theia'],
    ["the provider's own default, when nothing was preselected", enclave, null, 'theia'],
    ['the first option, without a default', local, opened, 'claude'],
    ['the first option, when the default is not offered', { ...enclave, defaultOptionId: 'gemini' },
      null, 'claude'],
  ] as const)('selects %s', (_, group, initial, want) => {
    expect(providerSessionOption(group, initial)).toBe(want);
  });

  it('selects nothing for a provider without options', () => {
    expect(providerSessionOption({ ...local, options: [] }, null)).toBeUndefined();
  });
});
