// Copyright (c) 2026, the go-fileshare/automount authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file.

package automount

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// ErrNotMounted: Reveal on a share that was already unmounted.
var ErrNotMounted = errors.New("automount: the share is no longer mounted")

// Replaceable by tests.
var (
	revealGOOS   = runtime.GOOS
	revealLookup = exec.LookPath
	// revealStart starts argv[0] with argv[1:] and does not wait for the file
	// manager: a path that does not open is only seen by the user.
	revealStart = func(argv []string) error {
		cmd := exec.Command(argv[0], argv[1:]...)
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
)

// Reveal opens the mount's Path in the operating system's file manager: Finder
// on macOS (open(1)), the default handler through xdg-open (or gio open) on
// Linux, Explorer on Windows. It returns once the helper is started, without
// waiting for the window. A missing helper is an error, never a panic.
//
// The path is passed as one argument of an argument vector, never through a
// shell, so spaces and quotes are inert; a path that could be read as an
// option is made unambiguous first.
func (m *Mounted) Reveal() error {
	m.mu.Lock()
	done := m.done
	m.mu.Unlock()
	if done {
		return ErrNotMounted
	}
	argv, err := revealArgv(revealGOOS, m.path, revealLookup)
	if err != nil {
		return err
	}
	if err := revealStart(argv); err != nil {
		return fmt.Errorf("automount: reveal %s: %w", m.path, err)
	}
	return nil
}

// revealArgv builds the command that opens p on goos.
func revealArgv(goos, p string, lookup func(string) (string, error)) ([]string, error) {
	if p == "" || strings.ContainsRune(p, 0) {
		return nil, errors.New("automount: reveal: empty or invalid path")
	}
	switch goos {
	case "darwin":
		// "--" ends open(1)'s options, so a leading '-' is a file name.
		return []string{"open", "--", p}, nil
	case "windows":
		// explorer.exe reads "/e,", "/select," ... as switches; a drive root
		// or UNC path never begins with '/' or '-'.
		if p[0] == '/' || p[0] == '-' {
			return nil, fmt.Errorf("automount: reveal: %q is not a Windows path", p)
		}
		return []string{"explorer.exe", p}, nil
	}
	// A relative name beginning with '-' would be an option; "./" fixes that
	// (a URI such as smb://... or an absolute path never begins with '-').
	if p[0] == '-' {
		p = "./" + p
	}
	if _, err := lookup("xdg-open"); err == nil {
		return []string{"xdg-open", p}, nil
	}
	if _, err := lookup("gio"); err == nil {
		return []string{"gio", "open", p}, nil
	}
	return nil, errors.New("automount: reveal: neither xdg-open nor gio is installed")
}
