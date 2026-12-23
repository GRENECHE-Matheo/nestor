package backup

import (
	"errors"
	"fmt"
	"strings"

	"github.com/shirou/gopsutil/v4/disk"

	"getarcane.dev/arcane/v3/internal/common"
)

// A full disk takes every app down, so backups leave 5 % of it free, between these two.
const (
	minSpareDisk = 2 << 30
	maxSpareDisk = 10 << 30
)

// ErrNoRoom refuses what would fill a disk.
var ErrNoRoom = errors.New("not enough free space")

// SpareDisk returns what a backup leaves free on a disk.
func SpareDisk(usage *disk.UsageStat) int64 {
	return min(max(minSpareDisk, int64(usage.Total/20)), maxSpareDisk)
}

// CheckRoom makes sure that a disk keeps some spare room once more is written to it.
func CheckRoom(usage *disk.UsageStat, needed, spare int64) error {
	free := int64(usage.Free)
	if free-max(needed, 0) >= spare {
		return nil
	}
	return common.Classify(common.ErrConflict, fmt.Errorf(
		"%w: up to %d MB are needed, but only %d MB are free and %d MB must stay free for the server", ErrNoRoom, max(needed, 0)>>20, free>>20, spare>>20,
	))
}

// DiskFull tells whether an error comes from a disk without room left.
func DiskFull(err error) bool {
	return errors.Is(err, ErrNoRoom) || (err != nil && strings.Contains(strings.ToLower(err.Error()), "no space left on device"))
}
