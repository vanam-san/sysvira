package setup

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// The folders themselves need an administrator, so this checks the rules on a
// temporary folder that this account owns.
func TestFolderRules(t *testing.T) {
	for _, rules := range []string{systemAndAdmins, systemAndAdmins + everyoneReads, systemAndAdmins + ownerReadsRights} {
		if _, err := windows.SecurityDescriptorFromString("O:BAD:PAI" + rules); err != nil {
			t.Errorf("%s: %v", rules, err)
		}
	}
	dir := filepath.Join(t.TempDir(), "x")
	if err := trusted(dir); err != nil {
		t.Errorf("a missing folder: %v", err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := trusted(dir); err == nil && !IsAdmin() {
		t.Error("another account's folder was trusted")
	}
}

func TestPaths(t *testing.T) {
	for _, path := range []string{Default().Data, Default().Program, Default().Status} {
		if !filepath.IsAbs(path) {
			t.Errorf("%q isn't absolute", path)
		}
	}
	Installed() // must work without an administrator
}
