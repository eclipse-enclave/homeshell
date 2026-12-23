// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

package applescript

import "testing"

func TestQuote(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "empty", value: "", want: `""`},
		{name: "plain text", value: "Select a folder", want: `"Select a folder"`},
		{name: "a quote", value: `say "hi"`, want: `"say \"hi\""`},
		{name: "a backslash", value: `C:\tmp`, want: `"C:\\tmp"`},
		{name: "a backslash before a quote", value: `\"`, want: `"\\\""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Quote(tt.value); got != tt.want {
				t.Errorf("Quote(%q) = %s, want %s", tt.value, got, tt.want)
			}
		})
	}
}
