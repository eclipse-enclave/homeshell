// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

// Package launchagent runs the daemon as a macOS launchd launch agent: it
// writes and reads the agent's property list in ~/Library/LaunchAgents and
// drives launchctl. launchd starts the daemon on demand only (never at load),
// restarts it only after a crash, and never stops the session bridges the
// daemon detaches, so neither quitting HomeShell.app nor stopping it from the
// Dock reaches them.
package launchagent

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Label is the agent's launchd label: the app's bundle identifier plus
// ".daemon".
const Label = "org.eclipse.homeshell.daemon"

// Spec is what the agent's property list says about the daemon it runs.
// HomeDir and Addr are the serve flags it passes, empty for the defaults.
type Spec struct {
	Binary  string
	HomeDir string
	Addr    string
	LogPath string
	Env     map[string]string
}

// ProgramArguments is the daemon's command line.
func (s Spec) ProgramArguments() []string {
	args := []string{s.Binary, "serve"}
	if s.HomeDir != "" {
		args = append(args, "-home-dir", s.HomeDir)
	}
	if s.Addr != "" {
		args = append(args, "-addr", s.Addr)
	}
	return args
}

// DataDir is the data directory the agent's daemon uses: its -home-dir, or
// the default that the XDG_DATA_HOME in its environment, if any, gives.
func (s Spec) DataDir() (string, error) {
	if s.HomeDir != "" {
		return filepath.Clean(s.HomeDir), nil
	}
	if xdg := s.Env["XDG_DATA_HOME"]; xdg != "" {
		return filepath.Join(xdg, "homeshell"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Application Support", "homeshell"), nil
}

// DefaultPath is where the agent's property list lives.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", Label+".plist"), nil
}

// Render writes the agent's property list as XML, its keys sorted as plutil
// sorts them.
func Render(spec Spec) []byte {
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`)
	key := func(indent, name string) {
		buf.WriteString(indent + "<key>")
		writeEscaped(&buf, name)
		buf.WriteString("</key>\n")
	}
	str := func(indent, value string) {
		buf.WriteString(indent + "<string>")
		writeEscaped(&buf, value)
		buf.WriteString("</string>\n")
	}
	key("\t", "AbandonProcessGroup")
	buf.WriteString("\t<true/>\n")
	if len(spec.Env) > 0 {
		key("\t", "EnvironmentVariables")
		buf.WriteString("\t<dict>\n")
		names := make([]string, 0, len(spec.Env))
		for name := range spec.Env {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			key("\t\t", name)
			str("\t\t", spec.Env[name])
		}
		buf.WriteString("\t</dict>\n")
	}
	key("\t", "KeepAlive")
	buf.WriteString("\t<dict>\n")
	key("\t\t", "Crashed")
	buf.WriteString("\t\t<true/>\n\t</dict>\n")
	key("\t", "Label")
	str("\t", Label)
	key("\t", "ProgramArguments")
	buf.WriteString("\t<array>\n")
	for _, arg := range spec.ProgramArguments() {
		str("\t\t", arg)
	}
	buf.WriteString("\t</array>\n")
	key("\t", "RunAtLoad")
	buf.WriteString("\t<false/>\n")
	key("\t", "StandardErrorPath")
	str("\t", spec.LogPath)
	key("\t", "StandardOutPath")
	str("\t", spec.LogPath)
	buf.WriteString("</dict>\n</plist>\n")
	return buf.Bytes()
}

func writeEscaped(buf *bytes.Buffer, text string) {
	_ = xml.EscapeText(buf, []byte(text))
}

// Parse reads the agent's property list from XML. Keys it does not know, such
// as ones added in LaunchControl, are ignored.
func Parse(data []byte) (Spec, error) {
	root, err := decodePlist(data)
	if err != nil {
		return Spec{}, err
	}
	dict, ok := root.(map[string]any)
	if !ok {
		return Spec{}, errors.New("the property list is not a dictionary")
	}
	if label, _ := dict["Label"].(string); label != Label {
		return Spec{}, fmt.Errorf("the property list is not HomeShell's launch agent (label %q)", label)
	}
	rawArgs, _ := dict["ProgramArguments"].([]any)
	args := make([]string, 0, len(rawArgs))
	for _, arg := range rawArgs {
		if text, ok := arg.(string); ok {
			args = append(args, text)
		}
	}
	if len(args) < 2 || args[1] != "serve" {
		return Spec{}, fmt.Errorf("the launch agent does not run `homeshell serve` (%q)", args)
	}
	spec := Spec{Binary: args[0]}
	for i := 2; i+1 < len(args); i++ {
		switch args[i] {
		case "-home-dir", "--home-dir":
			spec.HomeDir = args[i+1]
			i++
		case "-addr", "--addr":
			spec.Addr = args[i+1]
			i++
		}
	}
	spec.LogPath, _ = dict["StandardOutPath"].(string)
	if env, ok := dict["EnvironmentVariables"].(map[string]any); ok {
		spec.Env = make(map[string]string, len(env))
		for name, value := range env {
			if text, ok := value.(string); ok {
				spec.Env[name] = text
			}
		}
	}
	return spec, nil
}

// decodePlist decodes an XML property list into maps, slices, strings, bools,
// int64s and float64s; dates and data stay strings.
func decodePlist(data []byte) (any, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = false
	for {
		token, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("reading the property list: %w", err)
		}
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == "plist" {
			value, end, err := decodeValue(decoder)
			if err != nil {
				return nil, err
			}
			if end {
				return nil, errors.New("the property list is empty")
			}
			return value, nil
		}
	}
}

// decodeValue decodes the next value. end reports that the enclosing element
// closed instead.
func decodeValue(decoder *xml.Decoder) (value any, end bool, err error) {
	for {
		token, err := decoder.Token()
		if err != nil {
			return nil, false, fmt.Errorf("reading the property list: %w", err)
		}
		switch token := token.(type) {
		case xml.EndElement:
			return nil, true, nil
		case xml.StartElement:
			value, err := decodeElement(decoder, token)
			return value, false, err
		}
	}
}

func decodeElement(decoder *xml.Decoder, start xml.StartElement) (any, error) {
	switch start.Name.Local {
	case "dict":
		dict := map[string]any{}
		for {
			name, end, err := decodeValue(decoder)
			if err != nil {
				return nil, err
			}
			if end {
				return dict, nil
			}
			key, ok := name.(keyName)
			if !ok {
				return nil, errors.New("a property list dictionary entry has no key")
			}
			value, end, err := decodeValue(decoder)
			if err != nil {
				return nil, err
			}
			if end {
				return nil, fmt.Errorf("the property list key %q has no value", string(key))
			}
			dict[string(key)] = value
		}
	case "array":
		array := []any{}
		for {
			value, end, err := decodeValue(decoder)
			if err != nil {
				return nil, err
			}
			if end {
				return array, nil
			}
			array = append(array, value)
		}
	case "true", "false":
		if err := decoder.Skip(); err != nil {
			return nil, err
		}
		return start.Name.Local == "true", nil
	}
	var text string
	if err := decoder.DecodeElement(&text, &start); err != nil {
		return nil, err
	}
	switch start.Name.Local {
	case "key":
		return keyName(text), nil
	case "integer":
		return strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	case "real":
		return strconv.ParseFloat(strings.TrimSpace(text), 64)
	}
	return text, nil
}

type keyName string

// Job is what launchd reports about the agent. LastExit is how its daemon
// last exited, as launchctl words it, empty when it never has.
type Job struct {
	Loaded   bool
	Running  bool
	PID      int
	LastExit string
}

// Launchctl drives the agent in the user's GUI domain.
type Launchctl interface {
	// Print reports the agent's state; an agent launchd does not know is
	// Job{}, not an error.
	Print() (Job, error)
	Bootstrap(plistPath string) error
	Bootout() error
	Kickstart() error
}

// System is the real launchctl.
func System() Launchctl {
	return systemLaunchctl{domain: "gui/" + strconv.Itoa(os.Getuid())}
}

type systemLaunchctl struct{ domain string }

// launchctl print exits with this status for a service it does not know.
const notFoundStatus = 113

func (l systemLaunchctl) target() string { return l.domain + "/" + Label }

func (l systemLaunchctl) Print() (Job, error) {
	out, err := exec.Command("/bin/launchctl", "print", l.target()).CombinedOutput()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == notFoundStatus ||
			strings.Contains(string(out), "Could not find service") {
			return Job{}, nil
		}
		return Job{}, launchctlError("print", err, out)
	}
	return parsePrint(string(out)), nil
}

func (l systemLaunchctl) Bootstrap(plistPath string) error {
	return l.run("bootstrap", l.domain, plistPath)
}

func (l systemLaunchctl) Bootout() error { return l.run("bootout", l.target()) }

func (l systemLaunchctl) Kickstart() error { return l.run("kickstart", l.target()) }

func (l systemLaunchctl) run(args ...string) error {
	out, err := exec.Command("/bin/launchctl", args...).CombinedOutput()
	if err != nil {
		return launchctlError(args[0], err, out)
	}
	return nil
}

func launchctlError(verb string, err error, out []byte) error {
	if msg := strings.TrimSpace(string(out)); msg != "" {
		return fmt.Errorf("launchctl %s: %w: %s", verb, err, msg)
	}
	return fmt.Errorf("launchctl %s: %w", verb, err)
}

// parsePrint reads the service's own state and pid from `launchctl print`,
// ignoring the nested sections that have keys of the same names.
func parsePrint(out string) Job {
	job := Job{Loaded: true}
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "\t\t") {
			continue
		}
		name, value, ok := strings.Cut(strings.TrimSpace(line), " = ")
		if !ok {
			continue
		}
		switch name {
		case "state":
			job.Running = value == "running"
		case "pid":
			if pid, err := strconv.Atoi(value); err == nil {
				job.PID = pid
			}
		case "last exit code":
			if value != "(never exited)" {
				job.LastExit = value
			}
		}
	}
	return job
}

// readPlistXML returns the property list at path as XML.
var readPlistXML = func(path string) ([]byte, error) { return os.ReadFile(path) }

// ReadFile reads the agent's property list, in XML or binary form.
func ReadFile(path string) (Spec, error) {
	data, err := readPlistXML(path)
	if err != nil {
		return Spec{}, err
	}
	return Parse(data)
}

// Unsuitable explains why binary cannot be what the agent runs: macOS runs a
// quarantined app from a temporary copy (App Translocation), and a mounted
// disk image goes away.
func Unsuitable(binary string) error {
	if strings.Contains(binary, "/AppTranslocation/") || readOnlyVolume(binary) {
		return fmt.Errorf("HomeShell is running from a temporary or read-only location (%s); "+
			"move it to Applications first", binary)
	}
	return nil
}
