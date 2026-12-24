// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

#ifndef HOMESHELL_BACKGROUND_DARWIN_H
#define HOMESHELL_BACKGROUND_DARWIN_H

#include <stdbool.h>
#include <stdint.h>

bool backgroundGetBool(const char *suite, const char *key);
void backgroundSetBool(const char *suite, const char *key, bool value);
void backgroundForget(const char *suite);
void backgroundAskInSheet(void *window, uintptr_t answer);
void backgroundShowError(const char *message);

// For tests.
void *backgroundNewTestWindow(void);
void backgroundCloseTestWindow(void *window);
char *backgroundAttachedSheetText(void *window);
void backgroundEndSheetWith(void *window, const char *button);

#endif
