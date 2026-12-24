package main

import (
	"context"
	"errors"
	"testing"

	"go.mau.fi/whatsmeow/store"
	waLog "go.mau.fi/whatsmeow/util/log"
)

// fakeLatest makes fetchLatestWAVersion return v (or err) and restores the
// real fetcher and whatsmeow's version afterwards. It returns a call counter.
func fakeLatest(t *testing.T, v store.WAVersionContainer, err error) *int {
	t.Helper()
	origFetch, origVersion := fetchLatestWAVersion, store.GetWAVersion()
	t.Cleanup(func() {
		fetchLatestWAVersion = origFetch
		store.SetWAVersion(origVersion)
	})
	calls := 0
	fetchLatestWAVersion = func(context.Context) (*store.WAVersionContainer, error) {
		calls++
		if err != nil {
			return nil, err
		}
		return &v, nil
	}
	return &calls
}

func bump(v store.WAVersionContainer, d int) store.WAVersionContainer {
	v[2] = uint32(int(v[2]) + d)
	return v
}

func TestRefreshWAVersion(t *testing.T) {
	base := store.GetWAVersion()
	cases := []struct {
		name    string
		latest  store.WAVersionContainer
		err     error
		changed bool
		want    store.WAVersionContainer
	}{
		{"newer version is adopted", bump(base, 1000), nil, true, bump(base, 1000)},
		{"same version cannot help", base, nil, false, base},
		{"older version is ignored", bump(base, -1), nil, false, base},
		{"zero version is ignored", store.WAVersionContainer{}, nil, false, base},
		{"fetch error is reported", base, errors.New("offline"), false, base},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fakeLatest(t, tc.latest, tc.err)
			changed, err := refreshWAVersion(context.Background(), waLog.Noop)
			if (err != nil) != (tc.err != nil) {
				t.Fatalf("err = %v, want error: %v", err, tc.err != nil)
			}
			if changed != tc.changed {
				t.Errorf("changed = %v, want %v", changed, tc.changed)
			}
			if got := store.GetWAVersion(); got != tc.want {
				t.Errorf("version = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestConnectWithVersionRetry(t *testing.T) {
	base := store.GetWAVersion()
	otherErr := errors.New("bridge is offline")
	cases := []struct {
		name        string
		results     []error // what each connect call returns
		latest      store.WAVersionContainer
		fetchErr    error
		wantErr     error // nil, errClientOutdated or otherErr (checked with errors.Is)
		wantCalls   int
		wantResets  int
		wantFetches int
	}{
		{"success needs no fetch", []error{nil}, bump(base, 1), nil, nil, 1, 0, 0},
		{"other errors are returned as is", []error{otherErr}, bump(base, 1), nil, otherErr, 1, 0, 0},
		{"405 then newer version connects", []error{errClientOutdated, nil}, bump(base, 1), nil, nil, 2, 1, 1},
		{"405 with no newer version stops", []error{errClientOutdated}, base, nil, errClientOutdated, 1, 0, 1},
		{"405 when the fetch fails stops", []error{errClientOutdated}, base, errors.New("offline"), errClientOutdated, 1, 0, 1},
		{"405 twice is retried only once", []error{errClientOutdated, errClientOutdated}, bump(base, 1), nil, errClientOutdated, 2, 1, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fetches := fakeLatest(t, tc.latest, tc.fetchErr)
			calls, resets := 0, 0
			connect := func() error {
				calls++
				if calls > len(tc.results) {
					t.Fatalf("connect called %d times", calls)
				}
				return tc.results[calls-1]
			}
			err := connectWithVersionRetry(context.Background(), waLog.Noop, connect, func() { resets++ })
			if tc.wantErr == nil && err != nil || tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if calls != tc.wantCalls || resets != tc.wantResets || *fetches != tc.wantFetches {
				t.Errorf("connect/reset/fetch calls = %d/%d/%d, want %d/%d/%d",
					calls, resets, *fetches, tc.wantCalls, tc.wantResets, tc.wantFetches)
			}
		})
	}
}

func TestNotifyOnceAndDrain(t *testing.T) {
	ch := make(chan struct{}, 1)
	notifyOnce(ch)
	notifyOnce(ch) // must not block when the slot is full
	drain(ch)
	drain(ch) // must not block when empty
	select {
	case <-ch:
		t.Fatal("drain left a signal behind")
	default:
	}
}
