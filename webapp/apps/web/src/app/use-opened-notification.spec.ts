import { renderHook } from '@testing-library/react';
import { vi } from 'vitest';

import {
  NOTIFICATION_OPENED_EVENT,
  parseOpenedNotification,
  useOpenedNotification,
} from './use-opened-notification';

const detail = {
  projectId: 'p1',
  workstreamId: 'w1',
  sessionId: 's1',
  kind: 'waiting',
};

const send = (eventDetail: unknown) =>
  window.dispatchEvent(
    new CustomEvent(NOTIFICATION_OPENED_EVENT, { detail: eventDetail }),
  );

describe('parseOpenedNotification', () => {
  it('reads the session a notification is about, and its kind', () => {
    expect(parseOpenedNotification(detail)).toEqual({
      target: { projectId: 'p1', workstreamId: 'w1', sessionId: 's1' },
      kind: 'waiting',
    });
  });

  it('reads one that names no kind', () => {
    expect(
      parseOpenedNotification({
        projectId: 'p1',
        workstreamId: 'w1',
        sessionId: 's1',
      }),
    ).toEqual({
      target: { projectId: 'p1', workstreamId: 'w1', sessionId: 's1' },
      kind: undefined,
    });
  });

  it.each([
    ['nothing', undefined],
    ['text', 'p1'],
    ['no project', { workstreamId: 'w1', sessionId: 's1' }],
    ['an id that is no text', { ...detail, sessionId: 7 }],
  ])('makes nothing of %s', (_name, malformed) => {
    expect(parseOpenedNotification(malformed)).toBeUndefined();
  });
});

describe('useOpenedNotification', () => {
  it('hands on the notification the desktop app says was clicked', () => {
    const open = vi.fn();
    renderHook(() => useOpenedNotification(open));

    send(detail);

    expect(open).toHaveBeenCalledWith({
      target: { projectId: 'p1', workstreamId: 'w1', sessionId: 's1' },
      kind: 'waiting',
    });
  });

  it('calls the handler of the latest render', () => {
    const first = vi.fn();
    const latest = vi.fn();
    const { rerender } = renderHook(
      ({ open }) => useOpenedNotification(open),
      { initialProps: { open: first } },
    );
    rerender({ open: latest });

    send(detail);

    expect(first).not.toHaveBeenCalled();
    expect(latest).toHaveBeenCalledTimes(1);
  });

  it('ignores an event it can make nothing of, and any after unmounting', () => {
    const open = vi.fn();
    const { unmount } = renderHook(() => useOpenedNotification(open));

    send({ sessionId: 's1' });
    unmount();
    send(detail);

    expect(open).not.toHaveBeenCalled();
  });
});
