// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

#ifndef HOMESHELL_NOTIFICATION_DARWIN_H
#define HOMESHELL_NOTIFICATION_DARWIN_H

// What notificationPost came to.
enum {
  notificationPosted = 0,
  // The user has turned the app's notifications off.
  notificationNotAllowed = 1,
  notificationFailed = 2,
};

// What the user did with a notification.
enum {
  // Clicked the notification itself.
  notificationActionShow = 0,
  // Clicked its Open Terminal button.
  notificationActionTerminal = 1,
};

// Posts a notification as the app whose bundle this executable is in, asking
// the user's permission the first time. sound names a system sound, empty for
// none. about is handed back to notificationResponded when the user clicks the
// notification or its button; an empty one makes a notification with no button
// that leads nowhere. A notification replaces the delivered one with the same
// identifier; an empty identifier makes a new one. On notificationFailed,
// *message says why (caller frees).
int notificationPost(const char *title, const char *body, const char *sound, const char *about,
                     const char *identifier, char **message);

// Removes the app's delivered notifications whose identifier begins with
// prefix. It returns notificationPosted once they are gone, or
// notificationFailed with *message saying why (caller frees).
int notificationWithdraw(const char *prefix, char **message);

// Has the running app show its notifications while it is frontmost, and call
// notificationResponded (Go) when the user clicks one or its button. Main
// thread only.
void notificationInstall(void);

// Makes the app the frontmost one. Main thread only.
void notificationBringForward(void);

#endif
