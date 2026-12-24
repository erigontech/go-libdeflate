package libdeflate

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

func TestVendorKeepsCSources(t *testing.T) {
	const module = "github.com/erigontech/go-libdeflate"
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod": "module vendortest\n\ngo 1.21\n\nrequire " + module + " v0.0.0\n\nreplace " + module + " => " + strconv.Quote(root) + "\n",
		"dep.go": "package vendortest\n\nimport _ \"" + module + "\"\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "mod", "vendor")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go mod vendor: %v\n%s", err, out)
	}

	err = filepath.WalkDir("libdeflate", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if _, err := os.Stat(filepath.Join(dir, "vendor", module, path)); err != nil {
			t.Errorf("not vendored: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
