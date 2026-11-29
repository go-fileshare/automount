// Copyright (c) 2026, the go-fileshare/automount authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file.

package automount

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

func found(names ...string) func(string) (string, error) {
	return func(n string) (string, error) {
		for _, x := range names {
			if x == n {
				return "/bin/" + n, nil
			}
		}
		return "", errors.New("not found")
	}
}

func TestRevealArgv(t *testing.T) {
	hostile := `/Volumes/a b'c"d;$(x) -e`
	cases := []struct {
		goos, path string
		have       []string
		want       []string
		wantErr    bool
	}{
		{"darwin", "/Volumes/theca", nil, []string{"open", "--", "/Volumes/theca"}, false},
		{"darwin", hostile, nil, []string{"open", "--", hostile}, false},
		{"darwin", "-a", nil, []string{"open", "--", "-a"}, false},
		{"linux", hostile, []string{"xdg-open"}, []string{"xdg-open", hostile}, false},
		{"linux", "-x", []string{"xdg-open"}, []string{"xdg-open", "./-x"}, false},
		{"linux", "smb://h/s", []string{"gio"}, []string{"gio", "open", "smb://h/s"}, false},
		{"linux", "/run/x", nil, nil, true},
		{"windows", `Z:\`, nil, []string{"explorer.exe", `Z:\`}, false},
		{"windows", `\\h\s dir`, nil, []string{"explorer.exe", `\\h\s dir`}, false},
		{"windows", "/e,C:\\", nil, nil, true},
		{"windows", "-x", nil, nil, true},
		{"darwin", "", nil, nil, true},
		{"darwin", "a\x00b", nil, nil, true},
	}
	for _, c := range cases {
		got, err := revealArgv(c.goos, c.path, found(c.have...))
		if (err != nil) != c.wantErr {
			t.Errorf("%s %q: err = %v, want error %v", c.goos, c.path, err, c.wantErr)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %q: argv = %q, want %q", c.goos, c.path, got, c.want)
		}
	}
}

func TestRevealStartsOnce(t *testing.T) {
	defer func(g string, s func([]string) error) { revealGOOS, revealStart = g, s }(revealGOOS, revealStart)
	revealGOOS = "darwin"
	var calls [][]string
	revealStart = func(a []string) error { calls = append(calls, a); return nil }
	m := &Mounted{path: "/Volumes/my share"}
	if err := m.Reveal(); err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"open", "--", "/Volumes/my share"}}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %q, want %q", calls, want)
	}
}

func TestRevealHelperMissing(t *testing.T) {
	defer func(g string, s func([]string) error) { revealGOOS, revealStart = g, s }(revealGOOS, revealStart)
	revealGOOS = "darwin"
	revealStart = func([]string) error { return os.ErrNotExist }
	m := &Mounted{path: "/Volumes/x"}
	if err := m.Reveal(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, want ErrNotExist", err)
	}
}

func TestRevealRefusesBadPathBeforeStarting(t *testing.T) {
	defer func(g string, s func([]string) error) { revealGOOS, revealStart = g, s }(revealGOOS, revealStart)
	revealGOOS = "darwin"
	revealStart = func([]string) error { t.Fatal("helper started for a bad path"); return nil }
	if err := (&Mounted{path: ""}).Reveal(); err == nil {
		t.Fatal("empty path accepted")
	}
}

func TestRevealStartMissingProgram(t *testing.T) {
	err := revealStart([]string{"automount-no-such-helper-0f3a"})
	if err == nil {
		t.Fatal("starting a missing program succeeded")
	}
}

func TestRevealAfterUnmount(t *testing.T) {
	m := &Mounted{path: "/Volumes/x", done: true}
	if err := m.Reveal(); !errors.Is(err, ErrNotMounted) {
		t.Fatalf("err = %v, want ErrNotMounted", err)
	}
}

// TestRevealLive opens a real file-manager window on a temporary directory
// whose name has a space, a quote and a leading-dash look-alike. It is gated
// because it pops a window: AUTOMOUNT_LIVE_REVEAL=1.
func TestRevealLive(t *testing.T) {
	if os.Getenv("AUTOMOUNT_LIVE_REVEAL") != "1" {
		t.Skip("set AUTOMOUNT_LIVE_REVEAL=1 to open a real file manager window")
	}
	dir := t.TempDir() + string(os.PathSeparator) + `a b'c-d`
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(dir, "-") {
		t.Fatal("unexpected")
	}
	m := &Mounted{path: dir}
	if err := m.Reveal(); err != nil {
		t.Fatal(err)
	}
}
