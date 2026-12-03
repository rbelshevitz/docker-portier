package main

import (
	"fmt"
	"os"
	"syscall"
)

func inspectTargetAccess(path string) (uid, gid, mode uint32, writable bool, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, 0, 0, false, fmt.Errorf("inspect target permissions %s: %w", path, err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, uint32(info.Mode().Perm()), true, nil
	}
	uid = uint32(stat.Uid)
	gid = uint32(stat.Gid)
	mode = uint32(info.Mode().Perm())
	if os.Geteuid() == 0 {
		return uid, gid, mode, true, nil
	}
	if uint32(os.Geteuid()) == uid {
		writable = mode&0o200 != 0
	} else if uint32(os.Getegid()) == gid {
		writable = mode&0o020 != 0
	} else {
		writable = mode&0o002 != 0
	}
	return uid, gid, mode, writable, nil
}
