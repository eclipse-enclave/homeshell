// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

//go:build darwin

package filepanel

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

@interface HomeShellFilePanelDelegate : NSObject <WKUIDelegate>
@end

@implementation HomeShellFilePanelDelegate
- (void)webView:(WKWebView *)webView
    runOpenPanelWithParameters:(WKOpenPanelParameters *)parameters
              initiatedByFrame:(WKFrameInfo *)frame
             completionHandler:(void (^)(NSArray<NSURL *> *))completionHandler {
	NSOpenPanel *panel = [NSOpenPanel openPanel];
	panel.canChooseFiles = YES;
	panel.canChooseDirectories = parameters.allowsDirectories;
	panel.allowsMultipleSelection = parameters.allowsMultipleSelection;
	void (^finish)(NSModalResponse) = ^(NSModalResponse response) {
		completionHandler(response == NSModalResponseOK ? panel.URLs : nil);
	};
	if (webView.window) {
		[panel beginSheetModalForWindow:webView.window completionHandler:finish];
	} else {
		finish([panel runModal]);
	}
}
@end

// The webview holds its UI delegate weakly; this reference keeps it.
static HomeShellFilePanelDelegate *homeshell_file_panel_delegate;

static WKWebView *homeshell_webview(void *window) {
	NSView *view = [(__bridge NSWindow *)window contentView];
	return [view isKindOfClass:[WKWebView class]] ? (WKWebView *)view : nil;
}

static void homeshell_install_file_panel(void *window) {
	@autoreleasepool {
		WKWebView *webview = homeshell_webview(window);
		if (!webview) {
			return;
		}
		if (!homeshell_file_panel_delegate) {
			homeshell_file_panel_delegate = [HomeShellFilePanelDelegate new];
		}
		webview.UIDelegate = homeshell_file_panel_delegate;
	}
}

static int homeshell_answers_open_panel(void *window) {
	@autoreleasepool {
		SEL open = @selector(webView:runOpenPanelWithParameters:initiatedByFrame:completionHandler:);
		return [homeshell_webview(window).UIDelegate respondsToSelector:open];
	}
}

static void homeshell_drain_autorelease_pool(void) {
	@autoreleasepool {
	}
}

static void *homeshell_new_plain_window(void) {
	NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 100, 100)
	                                               styleMask:NSWindowStyleMaskTitled
	                                                 backing:NSBackingStoreBuffered
	                                                   defer:YES];
	window.releasedWhenClosed = NO;
	return (__bridge_retained void *)window;
}
*/
import "C"

import "unsafe"

// Install gives the webview in window, the NSWindow webview_go returns from
// Window, a UI delegate that opens file panels. Main thread only.
func Install(window unsafe.Pointer) {
	C.homeshell_install_file_panel(window)
}

// answersOpenPanel tells whether the webview in window has a UI delegate that
// opens file panels.
func answersOpenPanel(window unsafe.Pointer) bool {
	return C.homeshell_answers_open_panel(window) != 0
}

func drainAutoreleasePool() {
	C.homeshell_drain_autorelease_pool()
}

func newPlainWindow() unsafe.Pointer {
	return C.homeshell_new_plain_window()
}
