package catalogio

import (
	"errors"
	"golang.org/x/sys/windows"
	"path/filepath"
)

func checkVolume(path string) error {
	drive := filepath.VolumeName(path)
	if len(drive) != 2 {
		return errors.New("local drive required")
	}
	root, err := windows.UTF16PtrFromString(drive + `\`)
	if err != nil {
		return err
	}
	switch windows.GetDriveType(root) {
	case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_RAMDISK:
		return nil
	}
	return errors.New("local drive required")
}
