// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

#import <Cocoa/Cocoa.h>
#import <UserNotifications/UserNotifications.h>

#include "_cgo_export.h"
#include "notification_darwin.h"

// Where a notification keeps what it is about.
static NSString *const aboutKey = @"homeshell.about";

// The category of a notification about a session, and its one button.
static NSString *const sessionCategory = @"homeshell.session";
static NSString *const terminalAction = @"homeshell.terminal";

// Tells the notification center which buttons the app's notifications have.
// The button opens no window of the app, so it does not bring the app forward.
static void registerButtons(UNUserNotificationCenter *center) {
  UNNotificationAction *terminal = [UNNotificationAction actionWithIdentifier:terminalAction
                                                                        title:@"Open Terminal"
                                                                      options:UNNotificationActionOptionNone];
  UNNotificationCategory *session = [UNNotificationCategory categoryWithIdentifier:sessionCategory
                                                                           actions:@[ terminal ]
                                                                 intentIdentifiers:@[]
                                                                           options:UNNotificationCategoryOptionNone];
  [center setNotificationCategories:[NSSet setWithObject:session]];
}

// How long the notification center gets to answer, and the user to answer the
// permission prompt.
static const int64_t answerSeconds = 10;
static const int64_t permissionSeconds = 60;

static bool waitFor(dispatch_semaphore_t done, int64_t seconds) {
  return dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, seconds * NSEC_PER_SEC)) == 0;
}

static int failed(char **message, NSString *why) {
  *message = strdup(why.UTF8String);
  return notificationFailed;
}

// The notification center of this executable's bundle, nil with *why set when
// there is none: asking for it outside a bundle raises an exception.
static UNUserNotificationCenter *bundleCenter(NSString **why) {
  if (NSBundle.mainBundle.bundleIdentifier == nil) {
    *why = @"not running from an app bundle";
    return nil;
  }
  @try {
    return UNUserNotificationCenter.currentNotificationCenter;
  } @catch (NSException *exception) {
    *why = exception.reason ?: exception.name;
    return nil;
  }
}

int notificationPost(const char *title, const char *body, const char *sound, const char *about,
                     const char *identifier, char **message) {
  @autoreleasepool {
    NSString *why = nil;
    UNUserNotificationCenter *center = bundleCenter(&why);
    if (center == nil) {
      return failed(message, why);
    }

    __block UNAuthorizationStatus status = UNAuthorizationStatusNotDetermined;
    dispatch_semaphore_t told = dispatch_semaphore_create(0);
    [center getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *settings) {
      status = settings.authorizationStatus;
      dispatch_semaphore_signal(told);
    }];
    if (!waitFor(told, answerSeconds)) {
      return failed(message, @"the notification settings did not answer");
    }
    if (status == UNAuthorizationStatusDenied) {
      return notificationNotAllowed;
    }
    if (status == UNAuthorizationStatusNotDetermined) {
      __block BOOL allowed = NO;
      __block NSError *refusal = nil;
      dispatch_semaphore_t answered = dispatch_semaphore_create(0);
      [center requestAuthorizationWithOptions:(UNAuthorizationOptionAlert | UNAuthorizationOptionSound)
                            completionHandler:^(BOOL granted, NSError *error) {
                              allowed = granted;
                              refusal = error;
                              dispatch_semaphore_signal(answered);
                            }];
      if (!waitFor(answered, permissionSeconds)) {
        return failed(message, @"the request for permission to notify was not answered");
      }
      // An error is the system refusing the app, as it does one whose code
      // signature does not carry the bundle's identifier; the user saying no
      // comes without one.
      if (refusal != nil) {
        return failed(message, refusal.localizedDescription);
      }
      if (!allowed) {
        return notificationNotAllowed;
      }
    }

    UNMutableNotificationContent *content = [UNMutableNotificationContent new];
    content.title = @(title);
    content.body = @(body);
    if (sound[0] != '\0') {
      content.sound = [UNNotificationSound soundNamed:[@(sound) stringByAppendingPathExtension:@"aiff"]];
    }
    if (about[0] != '\0') {
      registerButtons(center);
      content.userInfo = @{aboutKey : @(about)};
      content.categoryIdentifier = sessionCategory;
    }
    NSString *requestID = identifier[0] != '\0' ? @(identifier) : NSUUID.UUID.UUIDString;
    UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:requestID
                                                                          content:content
                                                                          trigger:nil];
    __block NSError *rejection = nil;
    dispatch_semaphore_t taken = dispatch_semaphore_create(0);
    [center addNotificationRequest:request
             withCompletionHandler:^(NSError *error) {
               rejection = error;
               dispatch_semaphore_signal(taken);
             }];
    if (!waitFor(taken, answerSeconds)) {
      return failed(message, @"the notification center did not take the notification");
    }
    if (rejection != nil) {
      return failed(message, rejection.localizedDescription);
    }
    return notificationPosted;
  }
}

int notificationWithdraw(const char *prefix, char **message) {
  @autoreleasepool {
    NSString *why = nil;
    UNUserNotificationCenter *center = bundleCenter(&why);
    if (center == nil) {
      return failed(message, why);
    }
    NSString *wanted = @(prefix);
    __block NSMutableArray<NSString *> *identifiers = [NSMutableArray array];
    dispatch_semaphore_t listed = dispatch_semaphore_create(0);
    [center getDeliveredNotificationsWithCompletionHandler:^(NSArray<UNNotification *> *delivered) {
      for (UNNotification *notification in delivered) {
        NSString *identifier = notification.request.identifier;
        if ([identifier hasPrefix:wanted]) {
          [identifiers addObject:identifier];
        }
      }
      dispatch_semaphore_signal(listed);
    }];
    if (!waitFor(listed, answerSeconds)) {
      return failed(message, @"the notification center did not list the delivered notifications");
    }
    if (identifiers.count == 0) {
      return notificationPosted;
    }
    [center removeDeliveredNotificationsWithIdentifiers:identifiers];
    // The removal answers nothing, and the process exits next. Listing again
    // waits until the notification center has handled the requests before it.
    dispatch_semaphore_t settled = dispatch_semaphore_create(0);
    [center getDeliveredNotificationsWithCompletionHandler:^(NSArray<UNNotification *> *delivered) {
      dispatch_semaphore_signal(settled);
    }];
    if (!waitFor(settled, answerSeconds)) {
      return failed(message, @"the notification center did not confirm the removal");
    }
    return notificationPosted;
  }
}

@interface HSNotificationPresenter : NSObject <UNUserNotificationCenterDelegate>
@end

@implementation HSNotificationPresenter

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)notification
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions))completionHandler {
  completionHandler(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionList |
                    UNNotificationPresentationOptionSound);
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
    didReceiveNotificationResponse:(UNNotificationResponse *)response
             withCompletionHandler:(void (^)(void))completionHandler {
  id about = response.notification.request.content.userInfo[aboutKey];
  NSString *action = response.actionIdentifier;
  if ([about isKindOfClass:NSString.class]) {
    if ([action isEqualToString:terminalAction]) {
      notificationResponded((char *)[about UTF8String], notificationActionTerminal);
    } else if ([action isEqualToString:UNNotificationDefaultActionIdentifier]) {
      notificationResponded((char *)[about UTF8String], notificationActionShow);
    }
  }
  completionHandler();
}

@end

// The center keeps its delegate weakly.
static HSNotificationPresenter *presenter;

void notificationInstall(void) {
  NSString *why = nil;
  UNUserNotificationCenter *center = bundleCenter(&why);
  if (center == nil) {
    return;
  }
  presenter = [HSNotificationPresenter new];
  center.delegate = presenter;
  registerButtons(center);
}

void notificationBringForward(void) {
  [NSApp activateIgnoringOtherApps:YES];
}
