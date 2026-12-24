package main

// WhatsApp rejects web clients older than its current minimum with a 405
// "client outdated" connect failure. whatsmeow ships a fixed client version
// that goes stale between releases, so on a 405 the bridge asks
// web.whatsapp.com for the version it serves today, switches to it and tries
// once more, instead of failing until it is rebuilt with a newer whatsmeow.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	waLog "go.mau.fi/whatsmeow/util/log"
)

var errClientOutdated = errors.New("WhatsApp rejected this client version (405 client outdated)")

// fetchLatestWAVersion reads the current WhatsApp Web version. Tests replace it.
var fetchLatestWAVersion = func(ctx context.Context) (*store.WAVersionContainer, error) {
	return whatsmeow.GetLatestVersion(ctx, &http.Client{Timeout: 15 * time.Second})
}

// refreshWAVersion switches whatsmeow to the version web.whatsapp.com serves.
// It reports whether the version changed; false means a retry cannot help.
func refreshWAVersion(ctx context.Context, logger waLog.Logger) (bool, error) {
	current := store.GetWAVersion()
	latest, err := fetchLatestWAVersion(ctx)
	if err != nil {
		return false, fmt.Errorf("could not fetch the current WhatsApp Web version: %w", err)
	}
	if latest == nil || latest.IsZero() || !current.LessThan(*latest) {
		return false, nil
	}
	store.SetWAVersion(*latest)
	logger.Infof("Switched WhatsApp client version %s -> %s", current, latest.String())
	return true, nil
}

// connectWithVersionRetry runs connect. If WhatsApp answers 405, it moves to
// the current WhatsApp Web version, calls reset (disconnect and clear stale
// signals) and runs connect once more.
func connectWithVersionRetry(ctx context.Context, logger waLog.Logger, connect func() error, reset func()) error {
	err := connect()
	if !errors.Is(err, errClientOutdated) {
		return err
	}
	logger.Warnf("%v (client version %s); fetching the current version from web.whatsapp.com", err, store.GetWAVersion())
	changed, ferr := refreshWAVersion(ctx, logger)
	if ferr != nil {
		return fmt.Errorf("%w: %v", errClientOutdated, ferr)
	}
	if !changed {
		return fmt.Errorf("%w and web.whatsapp.com offers no newer version; update whatsmeow and rebuild the bridge", errClientOutdated)
	}
	reset()
	return connect()
}

// watchClientOutdated handles a 405 on a reconnect after startup: whatsmeow
// does not reconnect by itself after one, so move to the current version and
// connect again. A second 405 at the same version stops here with a log line.
func watchClientOutdated(client *whatsmeow.Client, outdated <-chan struct{}, logger waLog.Logger) {
	for range outdated {
		logger.Warnf("%v on reconnect (client version %s)", errClientOutdated, store.GetWAVersion())
		changed, err := refreshWAVersion(context.Background(), logger)
		if err != nil {
			logger.Errorf("%v", err)
			continue
		}
		if !changed {
			logger.Errorf("web.whatsapp.com offers no newer version; update whatsmeow and rebuild the bridge")
			continue
		}
		client.Disconnect()
		if err := client.Connect(); err != nil {
			logger.Errorf("Reconnect with client version %s failed: %v", store.GetWAVersion(), err)
		}
	}
}

// notifyOnce records an event on a 1-slot channel without blocking.
func notifyOnce(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// drain clears a signal left over from an earlier attempt.
func drain(ch chan struct{}) {
	select {
	case <-ch:
	default:
	}
}
