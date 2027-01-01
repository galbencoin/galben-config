// Stable description of each rejected setting.

package config

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"galben.org/node/internal/protocol"
)

// rejected returns the error of a configuration changed by edit.
func rejected(t *testing.T, edit func(*Settings)) *FieldError {
	t.Helper()
	s, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	s.DataDir = "data"
	edit(&s)
	var field *FieldError
	if err := s.Validate(); !errors.As(err, &field) {
		t.Fatalf("untyped error: %v", err)
	}
	return field
}

func TestFieldErrors(t *testing.T) {
	for _, tc := range []struct {
		edit               func(*Settings)
		field, code, limit string
	}{
		{func(s *Settings) { s.PruneGiB = 3 }, "PruneGiB", CodeBelowMinimum, "5"},
		{func(s *Settings) { s.P2P.Port = 0 }, "P2P.Port", CodeOutOfRange, "1-65535"},
		{func(s *Settings) { s.P2P.Port = 65536 }, "P2P.Port", CodeOutOfRange, "1-65535"},
		{func(s *Settings) { s.DataDir = "" }, "DataDir", CodeRequired, ""},
		{func(s *Settings) { s.P2P.MaxInbound = 65 }, "P2P.MaxInbound", CodeAboveMaximum, "P2P.MaxPeers"},
		{func(s *Settings) { s.P2P.MaxInbound = 60 }, "P2P.MaxInbound", CodeAboveMaximum, "P2P.MaxPeers"},
		{func(s *Settings) { s.P2P.BlockDownloadTimeoutSeconds = 29 }, "P2P.BlockDownloadTimeoutSeconds", CodeBelowMinimum, "P2P.BlockDownloadIdleTimeoutSeconds"},
		{func(s *Settings) { s.P2P.ListenAddress = "private-host" }, "P2P.ListenAddress", CodeInvalid, ""},
		{func(s *Settings) { s.Validation.SignatureWorkers = -1 }, "Validation.SignatureWorkers", CodeBelowMinimum, "0"},
	} {
		got := rejected(t, tc.edit)
		if got.Field != tc.field || got.Code != tc.code || got.Limit != tc.limit || strings.Contains(got.Message, "private-host") {
			t.Fatal(*got, tc)
		}
	}
}

// The small budget exists only in testnet, and it cannot accompany the usual one.
func TestPruneMiB(t *testing.T) {
	testnet := protocol.CompiledNetworkMode == protocol.TestNetwork
	s, _ := Defaults()
	s.DataDir, s.PruneMiB = "data", 1
	c, err := s.Resolve()
	if (err == nil) != testnet || testnet && c.PruneBytes() != MiB {
		t.Fatal(c.PruneBytes(), err)
	}
	if !testnet {
		if got := rejected(t, func(s *Settings) { s.PruneMiB = 1 }); got.Field != "PruneMiB" || got.Code != CodeTestnetOnly {
			t.Fatal(*got)
		}
	} else if got := rejected(t, func(s *Settings) { s.PruneMiB, s.PruneGiB = 1, MinimumPruneGiB }); got.Field != "PruneMiB" || got.Code != CodeInvalid {
		t.Fatal(*got)
	}
	s.PruneMiB, s.PruneGiB = 0, MinimumPruneGiB
	if c, err = s.Resolve(); err != nil || c.PruneBytes() != MinimumPruneGiB*GiB {
		t.Fatal(c.PruneBytes(), err)
	}
}

// Every numeric setting names itself when it is negative, zero or too large.
func TestFieldErrorCoverage(t *testing.T) {
	var walk func(prefix string, v reflect.Value)
	walk = func(prefix string, v reflect.Value) {
		for i := range v.NumField() {
			name := prefix + v.Type().Field(i).Name
			switch f := v.Field(i); f.Kind() {
			case reflect.Struct:
				walk(name+".", f)
			case reflect.Int:
				if got := rejected(t, func(s *Settings) { setField(s, name, reflect.ValueOf(-1)) }); got.Field != name {
					t.Fatal(name, *got)
				}
			case reflect.Uint64:
				if got := rejected(t, func(s *Settings) { setField(s, name, reflect.ValueOf(^uint64(0))) }); got.Field != name {
					t.Fatal(name, *got)
				}
			}
		}
	}
	walk("", reflect.ValueOf(Settings{}))
}

// setField changes the setting with the given path.
func setField(s *Settings, path string, value reflect.Value) {
	v := reflect.ValueOf(s).Elem()
	for _, name := range strings.Split(path, ".") {
		v = v.FieldByName(name)
	}
	v.Set(value)
}
