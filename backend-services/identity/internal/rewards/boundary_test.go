package rewards

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLiveTimeNeverImportsRewards is the boundary invariant: the time
// service stays a pure, light ledger. No file under internal/livetime may
// import this package, and no file there may mention reward tables.
func TestLiveTimeNeverImportsRewards(t *testing.T) {
	dir := filepath.Join("..", "livetime")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			if strings.Contains(imp.Path.Value, "internal/rewards") {
				t.Errorf("%s imports the rewards package", path)
			}
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "reward_") {
			t.Errorf("%s mentions a reward table", path)
		}
	}
	// And the store's livetime file is equally clean.
	src, err := os.ReadFile(filepath.Join("..", "store", "livetime.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "reward_") || strings.Contains(string(src), "internal/rewards") {
		t.Error("store/livetime.go touches reward tables or the rewards package")
	}
}
