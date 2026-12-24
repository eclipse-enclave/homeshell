// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

#import <Cocoa/Cocoa.h>

#include "menu_darwin.h"
#include "_cgo_export.h"

// Marks the items this package adds, so appmenuDescribe skips the ones AppKit
// adds on its own (such as Emoji & Symbols in the Edit menu).
static const NSInteger appmenuTag = 0x484f4d45;

// Quits for the Quit menu item and for the quit Apple event, which the Dock
// menu, logout and AppleScript send.
@interface HomeShellQuitTarget : NSObject
- (void)quit:(id)sender;
- (void)handleQuitEvent:(NSAppleEventDescriptor *)event withReplyEvent:(NSAppleEventDescriptor *)reply;
@end

@implementation HomeShellQuitTarget
- (void)quit:(id)sender {
  appmenuQuit();
}

- (void)handleQuitEvent:(NSAppleEventDescriptor *)event withReplyEvent:(NSAppleEventDescriptor *)reply {
  appmenuQuit();
}
@end

// Runs the Run in Background item: AppKit asks it for the item's
// state each time the menu opens, and sends it the item's action.
@interface HomeShellBackgroundTarget : NSObject <NSMenuItemValidation>
- (void)toggleRunInBackground:(id)sender;
@end

@implementation HomeShellBackgroundTarget
- (void)toggleRunInBackground:(id)sender {
  appmenuBackgroundToggle();
}

- (BOOL)validateMenuItem:(NSMenuItem *)item {
  int state = appmenuBackgroundState();
  item.state = state == 2 ? NSControlStateValueOn : NSControlStateValueOff;
  return state != 0;
}
@end

// Menu items and the Apple event manager hold their target weakly, so the quit
// and background targets live for the process.
static HomeShellQuitTarget *quitTarget;
static HomeShellBackgroundTarget *backgroundTarget;
static NSMenu *menuBar;
static NSMenu *currentMenu;
static NSMenu *windowsMenu;

static NSString *toNSString(const char *utf8) {
  return [NSString stringWithUTF8String:utf8];
}

void appmenuBegin(void) {
  @autoreleasepool {
    [NSApplication sharedApplication];
    if (quitTarget == nil) {
      quitTarget = [[HomeShellQuitTarget alloc] init];
    }
    if (backgroundTarget == nil) {
      backgroundTarget = [[HomeShellBackgroundTarget alloc] init];
    }
    [menuBar release];
    menuBar = [[NSMenu alloc] initWithTitle:@""];
    currentMenu = nil;
    windowsMenu = nil;
  }
}

void appmenuAddMenu(const char *title, bool windows) {
  @autoreleasepool {
    NSString *name = toNSString(title);
    NSMenu *menu = [[[NSMenu alloc] initWithTitle:name] autorelease];
    NSMenuItem *holder = [[[NSMenuItem alloc] initWithTitle:name action:nil keyEquivalent:@""] autorelease];
    holder.submenu = menu;
    [menuBar addItem:holder];
    currentMenu = menu;
    if (windows) {
      windowsMenu = menu;
    }
  }
}

void appmenuAddItem(const char *title, const char *action, const char *key, unsigned long modifiers) {
  @autoreleasepool {
    SEL selector = NSSelectorFromString(toNSString(action));
    NSMenuItem *item = [[[NSMenuItem alloc] initWithTitle:toNSString(title)
                                                   action:selector
                                            keyEquivalent:toNSString(key)] autorelease];
    item.keyEquivalentModifierMask = modifiers;
    item.tag = appmenuTag;
    if (selector == @selector(quit:)) {
      item.target = quitTarget;
    } else if (selector == @selector(toggleRunInBackground:)) {
      item.target = backgroundTarget;
    }
    [currentMenu addItem:item];
  }
}

void appmenuAddSeparator(void) {
  @autoreleasepool {
    NSMenuItem *item = [NSMenuItem separatorItem];
    item.tag = appmenuTag;
    [currentMenu addItem:item];
  }
}

void appmenuInstall(void) {
  @autoreleasepool {
    [NSApp setMainMenu:menuBar];
    if (windowsMenu != nil) {
      [NSApp setWindowsMenu:windowsMenu];
    }
    // Replaces AppKit's own handler, which calls terminate: and so exit().
    [[NSAppleEventManager sharedAppleEventManager] setEventHandler:quitTarget
                                                       andSelector:@selector(handleQuitEvent:withReplyEvent:)
                                                     forEventClass:kCoreEventClass
                                                        andEventID:kAEQuitApplication];
  }
}

char *appmenuDescribe(void) {
  @autoreleasepool {
    NSMutableString *description = [NSMutableString string];
    for (NSMenuItem *holder in [NSApp mainMenu].itemArray) {
      NSMenu *menu = holder.submenu;
      [description appendFormat:@"menu\t%@\t%d\n", menu.title, menu == [NSApp windowsMenu]];
      for (NSMenuItem *item in menu.itemArray) {
        if (item.tag != appmenuTag) {
          continue;
        }
        if (item.isSeparatorItem) {
          [description appendString:@"separator\n"];
          continue;
        }
        [description appendFormat:@"item\t%@\t%@\t%@\t%lu\n", item.title, NSStringFromSelector(item.action),
                                  item.keyEquivalent, (unsigned long)item.keyEquivalentModifierMask];
      }
    }
    return strdup(description.UTF8String);
  }
}

bool appmenuPerformKeyEquivalent(const char *key, unsigned long modifiers) {
  @autoreleasepool {
    NSString *characters = toNSString(key);
    NSEvent *event = [NSEvent keyEventWithType:NSEventTypeKeyDown
                                      location:NSZeroPoint
                                 modifierFlags:modifiers
                                     timestamp:0
                                  windowNumber:0
                                       context:nil
                                    characters:characters
                   charactersIgnoringModifiers:characters
                                     isARepeat:NO
                                       keyCode:0];
    return [[NSApp mainMenu] performKeyEquivalent:event];
  }
}

bool appmenuDispatchQuitAppleEvent(void) {
  @autoreleasepool {
    NSAppleEventDescriptor *event =
        [NSAppleEventDescriptor appleEventWithEventClass:kCoreEventClass
                                                 eventID:kAEQuitApplication
                                        targetDescriptor:[NSAppleEventDescriptor currentProcessDescriptor]
                                                returnID:kAutoGenerateReturnID
                                           transactionID:kAnyTransactionID];
    AppleEvent reply = {typeNull, NULL};
    // Cocoa handlers ignore the refcon, which must not be null.
    OSErr err = [[NSAppleEventManager sharedAppleEventManager] dispatchRawAppleEvent:event.aeDesc
                                                                         withRawReply:&reply
                                                                        handlerRefCon:&reply];
    AEDisposeDesc(&reply);
    return err == noErr;
  }
}

static NSMenuItem *backgroundItem(void) {
  for (NSMenuItem *holder in [NSApp mainMenu].itemArray) {
    for (NSMenuItem *item in holder.submenu.itemArray) {
      if (item.action == @selector(toggleRunInBackground:)) {
        return item;
      }
    }
  }
  return nil;
}

bool appmenuValidateBackground(bool *checked) {
  @autoreleasepool {
    NSMenuItem *item = backgroundItem();
    BOOL enabled = [backgroundTarget validateMenuItem:item];
    *checked = item.state == NSControlStateValueOn;
    return enabled;
  }
}

void appmenuPerformBackground(void) {
  @autoreleasepool {
    NSMenuItem *item = backgroundItem();
    [NSApp sendAction:item.action to:item.target from:item];
  }
}
