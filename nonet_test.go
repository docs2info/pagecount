// Copyright © 2026 Peter Williams. All rights reserved.

package main

// nonet_test.go checks that the pagecount binary has no direct or transitive dependency on any net
// package.

import (
	"os/exec"
	"strings"
	"testing"
)

// TestNoNet enforces the "sends nothing anywhere" promise: the binary must not link any net
// package, directly or transitively.
func TestNoNet(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list -deps . (needs go on PATH): %v", err)
	}
	for _, pkg := range strings.Fields(string(out)) {
		if strings.HasPrefix(pkg, "net") {
			t.Errorf("forbidden dependency: %s", pkg)
		}
	}
}
