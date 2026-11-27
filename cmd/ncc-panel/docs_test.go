package main

import (
	"os"
	"regexp"
	"testing"
)

// On the RHEL family sudo does not search /usr/local/bin, so every place that
// tells the user to set the password must give the full path.
func TestPasswordCommandUsesFullPath(t *testing.T) {
	command := regexp.MustCompile(`sudo -u (ncc-panel|\$NAME) (\S+) set-password`)
	for _, file := range []string{"password.go", "../../README.md", "../../deploy/install-panel.sh", "../../internal/web/static/login.js"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		found := command.FindAllStringSubmatch(string(data), -1)
		if len(found) == 0 {
			t.Errorf("%s: command not found", file)
		}
		for _, m := range found {
			if m[2] != "/usr/local/bin/ncc-panel" && m[2] != "$BIN" {
				t.Errorf("%s: %q", file, m[0])
			}
		}
	}
}

func TestOwnerMessageKeepsDataFolder(t *testing.T) {
	dir := t.TempDir()
	err := checkDataOwner(dir, os.Getuid()+1)
	if err == nil || !regexp.MustCompile(`set-password --data `+regexp.QuoteMeta(dir)).MatchString(err.Error()) {
		t.Fatalf("got %v", err)
	}
}
