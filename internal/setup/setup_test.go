package setup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadAnswers(t *testing.T) {
	utf16 := []byte{0xff, 0xfe}
	for _, c := range "role=hub\r\npassword=a=b é\r\n" {
		utf16 = append(utf16, byte(c), byte(c>>8))
	}
	for name, data := range map[string][]byte{"utf8": []byte("role=hub\npassword=a=b é\n"), "utf16": utf16} {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		answers, err := ReadAnswers(path)
		if err != nil || answers["role"] != "hub" || answers["password"] != "a=b é" {
			t.Errorf("%s: %v, %v", name, answers, err)
		}
		if _, err := os.Stat(path); err == nil {
			t.Errorf("%s: the answers weren't deleted", name)
		}
	}
}

func TestCopyProgramReplaces(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "new"), filepath.Join(dir, "bin", "sysvira")
	for _, text := range []string{"one", "two"} {
		if err := os.WriteFile(from, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := copyProgram(from, to); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(to); err != nil || string(data) != text {
			t.Fatalf("got %q, %v", data, err)
		}
	}
	if list, _ := os.ReadDir(filepath.Dir(to)); len(list) != 1 {
		t.Fatalf("left %d files", len(list))
	}
}
