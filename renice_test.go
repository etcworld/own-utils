package main

import "testing"

func TestIsBuildProc(t *testing.T) {
	yes := []string{
		"/usr/local/go/pkg/tool/darwin_arm64/compile",
		"/usr/local/go/pkg/tool/darwin_arm64/link",
		"/var/folders/x/T/go-build1/b001/horizontalservice.test",
		"/opt/homebrew/bin/golangci-lint",
		"gopls",
	}
	no := []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "claude", "/usr/bin/go", "testserver"}
	for _, c := range yes {
		if !isBuildProc(c) {
			t.Errorf("%s should match", c)
		}
	}
	for _, c := range no {
		if isBuildProc(c) {
			t.Errorf("%s should not match", c)
		}
	}
}
