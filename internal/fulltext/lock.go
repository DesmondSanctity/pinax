package fulltext

import (
	"errors"
	"os"
	"time"
)

// ErrBusy means another Build of the same index is running, possibly in
// another process.
var ErrBusy = errors.New("page text is already being indexed")

// A lock is kept fresh while its Build runs, so one left by a killed process
// can be told apart and taken over.
const (
	lockRefresh = 10 * time.Second
	lockExpiry  = time.Minute
)

// lock claims name's index for one Build. The returned function releases it.
func lock(name string) (func(), error) {
	p, err := Path(name)
	if err != nil {
		return nil, err
	}
	p += ".lock"
	if info, err := os.Stat(p); err == nil && time.Since(info.ModTime()) > lockExpiry {
		_ = os.Remove(p)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return nil, ErrBusy
	}
	if err != nil {
		return nil, err
	}
	_ = f.Close()

	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		tick := time.NewTicker(lockRefresh)
		defer tick.Stop()
		for {
			select {
			case now := <-tick.C:
				_ = os.Chtimes(p, now, now)
			case <-stop:
				return
			}
		}
	}()
	return func() {
		close(stop)
		<-stopped
		_ = os.Remove(p)
	}, nil
}
