package main

import (
	"strings"
	"testing"
)

func TestStarterCommandRequiresExclusiveOffline(t *testing.T) {
	for _, extra := range [][]string{nil, {"-offline=false"}, {"-offline", "-demo"}, {"-offline", "-migrate"}, {"-offline", "-db", "ignored"}} {
		err := command(append([]string{"-upgrade-starter"}, extra...))
		if err == nil || !strings.Contains(err.Error(), "-upgrade-starter -offline") {
			t.Fatal(extra, err)
		}
	}
}
