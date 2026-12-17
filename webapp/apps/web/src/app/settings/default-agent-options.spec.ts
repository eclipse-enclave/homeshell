import type { SessionProviderOptions } from '@homeshell/model';
import { defaultAgentLabel, defaultAgentOptions } from './default-agent-options';

const enclave: SessionProviderOptions = {
  providerId: 'enclave',
  label: 'Eclipse Enclave',
  options: [
    { id: 'claude', label: 'Claude' },
    { id: 'theia-next', label: 'Theia IDE (Next)' },
    {
      id: 'antigravity',
      label: 'Antigravity',
      extension: true,
      origin: 'eclipse-enclave/enclave-extensions',
    },
  ],
};
const local: SessionProviderOptions = {
  providerId: 'local',
  label: 'Local',
  options: [{ id: 'codex', label: 'Codex' }],
};

describe('defaultAgentLabel', () => {
  it.each([
    ['one provider', [enclave], 'enclave/theia-next', 'Theia IDE (Next)'],
    ['several providers', [local, enclave], 'enclave/claude', 'Claude · Eclipse Enclave'],
    ['a bare value', [local, enclave], 'codex', 'Codex · Local'],
    ['an extension', [enclave], 'enclave/antigravity', 'Antigravity (eclipse-enclave/enclave-extensions)'],
    ['a value not offered', [enclave], 'enclave/gemini', undefined],
  ])('labels %s', (_, groups, value, want) => {
    expect(defaultAgentLabel(groups, value)).toBe(want);
  });
});

describe('defaultAgentOptions', () => {
  it('names the provider default in the automatic choice', () => {
    const options = defaultAgentOptions(
      [local, { ...enclave, defaultOptionId: 'theia-next' }],
      '',
    );
    expect(options[0]).toEqual({
      value: '',
      label: "Eclipse Enclave's default: Theia IDE (Next)",
      group: 'Default',
    });
    expect(options.slice(1)).toEqual([
      { value: 'local/codex', label: 'Codex', group: 'Local' },
      { value: 'enclave/claude', label: 'Claude', group: 'Eclipse Enclave' },
      { value: 'enclave/theia-next', label: 'Theia IDE (Next)', group: 'Eclipse Enclave' },
      {
        value: 'enclave/antigravity',
        label: 'Antigravity (eclipse-enclave/enclave-extensions)',
        group: 'Eclipse Enclave',
      },
    ]);
  });

  it('falls back to the first agent without a provider default', () => {
    expect(defaultAgentOptions([enclave], '')[0].label).toBe(
      'First agent offered',
    );
  });

  it('keeps a stored value that is not listed', () => {
    // Right after the automatic choice, under Default rather than a provider.
    expect(defaultAgentOptions([enclave], 'gemini')[1]).toEqual({
      value: 'gemini',
      label: 'gemini (not available)',
      group: 'Default',
    });
    // A bare value from before keeps the label of the option it matches.
    expect(defaultAgentOptions([enclave], 'theia-next')[1]).toEqual({
      value: 'theia-next',
      label: 'Theia IDE (Next)',
      group: 'Default',
    });
  });

  it('lists only the automatic choice before the options arrive', () => {
    expect(defaultAgentOptions([], '')).toEqual([
      { value: '', label: 'First agent offered', group: 'Default' },
    ]);
  });
});
