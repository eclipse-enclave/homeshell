// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

#import <Cocoa/Cocoa.h>

#include "background_darwin.h"
#include "_cgo_export.h"

static NSUserDefaults *defaultsFor(const char *suite) {
  if (suite[0] == '\0') {
    return [NSUserDefaults standardUserDefaults];
  }
  return [[[NSUserDefaults alloc] initWithSuiteName:[NSString stringWithUTF8String:suite]] autorelease];
}

bool backgroundGetBool(const char *suite, const char *key) {
  @autoreleasepool {
    return [defaultsFor(suite) boolForKey:[NSString stringWithUTF8String:key]];
  }
}

void backgroundSetBool(const char *suite, const char *key, bool value) {
  @autoreleasepool {
    [defaultsFor(suite) setBool:value forKey:[NSString stringWithUTF8String:key]];
  }
}

void backgroundForget(const char *suite) {
  @autoreleasepool {
    [[NSUserDefaults standardUserDefaults] removePersistentDomainForName:[NSString stringWithUTF8String:suite]];
  }
}

void backgroundAskInSheet(void *window, uintptr_t answer) {
  @autoreleasepool {
    NSAlert *alert = [[NSAlert alloc] init];
    alert.messageText = @"Keep HomeShell running in the background?";
    alert.informativeText = @"HomeShell can run its service as a launch agent, managed by macOS. "
                            @"Sessions you start from then on keep running after you quit HomeShell, "
                            @"even if you stop it from the Dock. You can change this later in the "
                            @"HomeShell menu.";
    [alert addButtonWithTitle:@"Use a Launch Agent"];
    [alert addButtonWithTitle:@"Not Now"];
    [alert beginSheetModalForWindow:(NSWindow *)window
                  completionHandler:^(NSModalResponse response) {
                    goBackgroundAnswered(answer, response == NSAlertFirstButtonReturn);
                    [alert release];
                  }];
  }
}

void backgroundShowError(const char *message) {
  @autoreleasepool {
    NSAlert *alert = [[[NSAlert alloc] init] autorelease];
    alert.alertStyle = NSAlertStyleWarning;
    alert.messageText = @"HomeShell could not change its launch agent";
    alert.informativeText = [NSString stringWithUTF8String:message];
    [alert runModal];
  }
}

void *backgroundNewTestWindow(void) {
  return [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 400, 300)
                                     styleMask:NSWindowStyleMaskTitled
                                       backing:NSBackingStoreBuffered
                                         defer:NO];
}

void backgroundCloseTestWindow(void *window) {
  NSWindow *w = (NSWindow *)window;
  w.releasedWhenClosed = NO;
  [w close];
  [w release];
}

char *backgroundAttachedSheetText(void *window) {
  @autoreleasepool {
    NSWindow *sheet = ((NSWindow *)window).attachedSheet;
    for (NSView *view in sheet.contentView.subviews) {
      if ([view isKindOfClass:[NSTextField class]] &&
          [((NSTextField *)view).stringValue hasSuffix:@"?"]) {
        return strdup(((NSTextField *)view).stringValue.UTF8String);
      }
    }
    return strdup("");
  }
}

void backgroundEndSheetWith(void *window, const char *button) {
  @autoreleasepool {
    NSWindow *w = (NSWindow *)window;
    NSString *title = [NSString stringWithUTF8String:button];
    NSModalResponse response = [title isEqualToString:@"Use a Launch Agent"] ? NSAlertFirstButtonReturn
                                                                             : NSAlertSecondButtonReturn;
    [w endSheet:w.attachedSheet returnCode:response];
  }
}
