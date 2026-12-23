import type { KeyboardEvent } from 'react';
import {
  ariaKeys,
  deleteKey,
  formatKeys,
  isDeleteKey,
  isMac,
  isModified,
  isOpenKey,
  isRenameKey,
  openKey,
  isTextEntry,
  nextIndex,
  platformKeys,
  renameKey,
} from './keys';
import { listKeys } from './list-navigation';

describe('formatKeys', () => {
  it.each([
    ['mod+shift+p', 'Ctrl+Shift+P', '⇧⌘P'],
    ['mod+,', 'Ctrl+,', '⌘,'],
    ['f1', 'F1', 'F1'],
    ['mod+k mod+s', 'Ctrl+K Ctrl+S', '⌘K ⌘S'],
    ['arrowup', '↑', '↑'],
    ['escape', 'Esc', 'Esc'],
    ['mod+backspace', 'Ctrl+Backspace', '⌘⌫'],
    ['delete', 'Delete', '⌦'],
    ['enter', 'Enter', '↩'],
    ['mod+o', 'Ctrl+O', '⌘O'],
    ['mod+arrowdown', 'Ctrl+↓', '⌘↓'],
    ['mod+shift+`', 'Ctrl+Shift+`', '⇧⌘`'],
    ['ctrl+shift+`', 'Ctrl+Shift+`', '⌃⇧`'],
  ])('shows %s as %s, or %s on a Mac', (keys, others, mac) => {
    expect(formatKeys(keys, false)).toBe(others);
    expect(formatKeys(keys, true)).toBe(mac);
  });
});

describe('ariaKeys', () => {
  it.each([
    ['arrowup', 'ArrowUp', 'ArrowUp'],
    ['f2', 'F2', 'F2'],
    ['shift+f10', 'Shift+F10', 'Shift+F10'],
    ['mod+backspace', 'Control+Backspace', 'Meta+Backspace'],
    ['ctrl+alt+delete', 'Control+Alt+Delete', 'Control+Alt+Delete'],
  ])('names %s %s, or %s on a Mac', (keys, others, mac) => {
    expect(ariaKeys(keys, false)).toBe(others);
    expect(ariaKeys(keys, true)).toBe(mac);
  });
});

describe('isMac', () => {
  afterEach(() => vi.restoreAllMocks());

  it.each([
    ['Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0)', true],
    ['Mozilla/5.0 (X11; Linux x86_64)', false],
  ])('reads %s as a Mac: %s', (userAgent, mac) => {
    vi.spyOn(navigator, 'userAgent', 'get').mockReturnValue(userAgent);
    expect(isMac()).toBe(mac);
  });
});

describe('isDeleteKey', () => {
  const deleteKeys = (mac: boolean) =>
    listKeys(mac).find((key) => key.label.startsWith('Delete'));

  // What the list describes as deleting is what deletes, on either platform.
  it.each([
    ['elsewhere', false, ['Delete']],
    ['on a Mac', true, ['Delete', 'Meta+Backspace']],
  ])('takes the delete keys described %s', (_platform, mac, expected) => {
    const help = deleteKeys(mac);
    const described = (help ? platformKeys(help, mac) : []).map(
      (keys) => ariaKeys(keys, mac),
    );
    expect(described).toEqual(expected);
    for (const keys of described) {
      const parts = keys.split('+');
      const event = { key: parts.at(-1), metaKey: parts.includes('Meta') };
      expect(isDeleteKey(event as KeyboardEvent, mac)).toBe(true);
    }
  });

  it('takes no Cmd+Backspace off a Mac', () => {
    const event = { key: 'Backspace', metaKey: true } as KeyboardEvent;
    expect(isDeleteKey(event, false)).toBe(false);
  });

  // A menu names one key: on a Mac Cmd+Backspace, as Finder's does.
  it.each([
    ['elsewhere', false, 'Delete'],
    ['on a Mac', true, '⌘⌫'],
  ])('is named by one of the keys described %s', (_platform, mac, shown) => {
    expect(formatKeys(deleteKey(mac), mac)).toBe(shown);
    const help = deleteKeys(mac);
    expect(help && platformKeys(help, mac)).toContain(
      deleteKey(mac),
    );
  });
});

describe('isTextEntry', () => {
  const editable = () => {
    const element = document.createElement('div');
    element.contentEditable = 'true';
    // jsdom does not derive isContentEditable from contentEditable.
    Object.defineProperty(element, 'isContentEditable', { value: true });
    return element;
  };

  it.each([
    ['an input', () => document.createElement('input'), true],
    ['a text area', () => document.createElement('textarea'), true],
    ['a select', () => document.createElement('select'), true],
    ['an editable element', editable, true],
    ['a button', () => document.createElement('button'), false],
    ['the window', () => window, false],
    ['nothing', () => null, false],
  ])('takes %s as text entry: %s', (_target, target, expected) => {
    expect(isTextEntry(target())).toBe(expected);
  });
});

describe('nextIndex', () => {
  it.each([
    ['ArrowDown', 1, {}, 2],
    ['ArrowUp', 1, {}, 0],
    ['Home', 2, {}, 0],
    ['End', 0, {}, 3],
    ['ArrowDown', 3, {}, undefined],
    ['ArrowUp', 0, {}, undefined],
    ['ArrowDown', 3, { wrap: true }, 0],
    ['ArrowUp', 0, { wrap: true }, 3],
    ['ArrowRight', 1, {}, undefined],
    ['ArrowRight', 1, { orientation: 'horizontal' }, 2],
    ['ArrowDown', 1, { orientation: 'horizontal' }, undefined],
    ['ArrowLeft', 1, { orientation: 'both' }, 0],
    ['ArrowDown', 1, { orientation: 'both' }, 2],
    ['Enter', 1, {}, undefined],
  ] as const)(
    '%s from %i of four with %o goes to %s',
    (key, index, options, expected) => {
      expect(nextIndex(key, index, 4, options)).toBe(expected);
    },
  );

  it('goes nowhere among no items', () => {
    expect(nextIndex('Home', 0, 0)).toBeUndefined();
  });
});

type Press = Partial<
  Pick<KeyboardEvent, 'key' | 'metaKey' | 'ctrlKey' | 'altKey' | 'shiftKey'>
>;
const press = (event: Press) => event as KeyboardEvent;

describe('isOpenKey', () => {
  it.each<[string, boolean, boolean, Press]>([
    ['Enter', true, false, { key: 'Enter' }],
    ['Cmd+O', false, true, { key: 'o', metaKey: true }],
    ['Cmd+O with Caps Lock', false, true, { key: 'O', metaKey: true }],
    ['Cmd+Down', false, true, { key: 'ArrowDown', metaKey: true }],
    ['Shift+Cmd+O', false, false, { key: 'o', metaKey: true, shiftKey: true }],
    ['Ctrl+O', false, false, { key: 'o', ctrlKey: true }],
    [
      'Alt+Cmd+Down',
      false,
      false,
      { key: 'ArrowDown', metaKey: true, altKey: true },
    ],
    ['Shift+Enter', false, false, { key: 'Enter', shiftKey: true }],
  ])('takes %s elsewhere: %s, on a Mac: %s', (_name, others, mac, event) => {
    expect(isOpenKey(press(event), false)).toBe(others);
    expect(isOpenKey(press(event), true)).toBe(mac);
  });
});

describe('isRenameKey', () => {
  it.each<[string, boolean, boolean, Press]>([
    ['F2', true, true, { key: 'F2' }],
    ['Enter', false, true, { key: 'Enter' }],
    ['Shift+F2', false, false, { key: 'F2', shiftKey: true }],
    ['Cmd+Enter', false, false, { key: 'Enter', metaKey: true }],
  ])('takes %s elsewhere: %s, on a Mac: %s', (_name, others, mac, event) => {
    expect(isRenameKey(press(event), false)).toBe(others);
    expect(isRenameKey(press(event), true)).toBe(mac);
  });

  // A button names one key: on a Mac Cmd+O, as Finder's File menu does.
  it.each([
    [false, 'Enter'],
    [true, '⌘O'],
  ])('names the open key, on a Mac: %s, as %s', (mac, shown) => {
    expect(formatKeys(openKey(mac), mac)).toBe(shown);
  });

  // A menu names one key: on a Mac Return, as Finder's does.
  it.each([
    [false, 'F2'],
    [true, '↩'],
  ])('is named, on a Mac: %s, as %s', (mac, shown) => {
    expect(formatKeys(renameKey(mac), mac)).toBe(shown);
  });
});

// The list moves by the arrows: Cmd+Down must not reach it as one.
it('counts Cmd+Down as modified, even on a Mac', () => {
  expect(isModified(press({ key: 'ArrowDown', metaKey: true }), true)).toBe(
    true,
  );
});
