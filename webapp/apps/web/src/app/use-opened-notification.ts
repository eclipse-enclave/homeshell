import { useEffect, useRef } from 'react';

import type { NotificationTarget } from './use-notifications';

/**
 * The window event the desktop app dispatches when the user clicks one of its
 * native notifications. Its detail names the session the notification is about
 * (`projectId`, `workstreamId`, `sessionId`) and the notification's `kind`.
 */
export const NOTIFICATION_OPENED_EVENT = 'homeshell:notification-opened';

/** A native notification the user clicked. */
export interface OpenedNotification {
  target: NotificationTarget;
  kind?: string;
}

/** Reads the event's detail; undefined when it names no session. */
export function parseOpenedNotification(
  detail: unknown,
): OpenedNotification | undefined {
  if (typeof detail !== 'object' || detail === null) return undefined;
  const { projectId, workstreamId, sessionId, kind } = detail as Record<
    string,
    unknown
  >;
  if (
    typeof projectId !== 'string' ||
    typeof workstreamId !== 'string' ||
    typeof sessionId !== 'string'
  ) {
    return undefined;
  }
  return {
    target: { projectId, workstreamId, sessionId },
    kind: typeof kind === 'string' ? kind : undefined,
  };
}

/** Calls `open` when the desktop app says the user clicked a notification. */
export function useOpenedNotification(
  open: (opened: OpenedNotification) => void,
): void {
  const latest = useRef(open);
  useEffect(() => {
    latest.current = open;
  });

  useEffect(() => {
    const onOpened = (event: Event) => {
      const opened = parseOpenedNotification((event as CustomEvent).detail);
      if (opened) latest.current(opened);
    };
    window.addEventListener(NOTIFICATION_OPENED_EVENT, onOpened);
    return () =>
      window.removeEventListener(NOTIFICATION_OPENED_EVENT, onOpened);
  }, []);
}
