//go:build !windows

package catalogio

import "errors"

func checkVolume(string) error {
	return errors.New("offline catalog migration requires a verified local Windows volume")
}
