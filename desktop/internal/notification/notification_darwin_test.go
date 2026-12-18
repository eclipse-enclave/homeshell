// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

package notification

import "testing"

func TestWithdrawOutsideABundleFails(t *testing.T) {
	if err := Withdraw(Target{ProjectID: "p", WorkstreamID: "w", SessionID: "s"}); err == nil {
		t.Error("Withdraw outside an app bundle succeeded, want an error")
	}
}
