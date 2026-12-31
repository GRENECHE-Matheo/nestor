package installer

import (
	"context"
	"errors"
	"strings"
	"time"
)

const (
	// sendingFiles is the step of a build in which Docker takes the files of the app, and sendingTime how long it may stay silent.
	sendingFiles = "load remote build context"
	sendingTime  = 2 * time.Minute
	// lostFiles is what Docker answers when it lost some of them.
	lostFiles = "failed to read dockerfile: unexpected EOF"
)

// errDockerStuck is a fault of some versions of Docker, 29.8.1 for one: a build fails or waits forever for files it was sent.
var errDockerStuck = errors.New("this version of Docker loses the files of the app: update Docker on this server, then try again")

// buildUnstuck builds an app, and gives up when Docker lost its files rather than wait for the time limit of builds.
func buildUnstuck(ctx context.Context, log *tail, build func(context.Context) error) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if last, since := log.last(); strings.Contains(last, sendingFiles) && since > sendingTime {
					stop(errDockerStuck)
					return
				}
			}
		}
	}()
	err := build(ctx)
	if err != nil && (errors.Is(context.Cause(ctx), errDockerStuck) || strings.Contains(err.Error(), lostFiles)) {
		return errDockerStuck
	}
	return err
}
