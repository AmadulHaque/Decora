//go:build !windows

package backups

import "syscall"

func checkDiskSpace(dir string, needed int64) error {
	if needed <= 0 {
		return nil
	}
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); err != nil {
		return err
	}
	free := stat.Bavail * uint64(stat.Bsize)
	if free < uint64(needed) {
		return errNotEnoughSpace
	}
	return nil
}
