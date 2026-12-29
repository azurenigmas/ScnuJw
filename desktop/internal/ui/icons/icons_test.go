package icons

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestAllKubaiIconsParseAndNoPencil(t *testing.T) {
	if len(LineNames) == 0 || len(DuotoneNames) == 0 {
		t.Fatal("expected non-empty icon lists")
	}
	fallback := Line("square")
	if fallback == nil {
		t.Fatal("Line(\"square\") returned nil")
	}
	for _, name := range LineNames {
		if strings.Contains(name, "pencil") || name == "pen" || strings.HasPrefix(name, "pen-") || strings.HasSuffix(name, "-pen") {
			t.Fatalf("disallowed pen/pencil icon: %s", name)
		}
		svg := Line(name)
		if svg == nil {
			t.Fatalf("Line(%q) returned nil", name)
		}
		if name != "square" && svg == fallback {
			t.Fatalf("Line(%q) fell back to square", name)
		}
	}
	for _, name := range DuotoneNames {
		if strings.Contains(name, "pencil") || name == "pen" || strings.HasPrefix(name, "pen-") || strings.HasSuffix(name, "-pen") {
			t.Fatalf("disallowed pen/pencil duotone icon: %s", name)
		}
		svg := Duotone(name)
		if svg == nil {
			t.Fatalf("Duotone(%q) returned nil", name)
		}
		if svg == Line(name) {
			t.Fatalf("Duotone(%q) unexpectedly fell back to Line(%q)", name, name)
		}
	}
	if BrandMark() == nil {
		t.Fatal("BrandMark() returned nil")
	}
}

func TestLayoutGridRegisteredAndWarmupCommon(t *testing.T) {
	if !slices.Contains(LineNames, "layout-grid") {
		t.Fatal("layout-grid missing from LineNames")
	}
	if !slices.Contains(DuotoneNames, "layout-grid") {
		t.Fatal("layout-grid missing from DuotoneNames")
	}
	lineGrid := Line("layout-grid")
	duoGrid := Duotone("layout-grid")
	if lineGrid == nil || lineGrid == Line("square") {
		t.Fatal("Line(\"layout-grid\") failed to parse")
	}
	if duoGrid == nil || duoGrid == lineGrid {
		t.Fatal("Duotone(\"layout-grid\") failed to parse dedicated duotone SVG")
	}

	// Idempotent warmup populates caches.
	WarmupCommon()
	WarmupCommon()

	mu.RLock()
	defer mu.RUnlock()
	for _, name := range commonLineIcons {
		if lineCache[name] == nil {
			t.Fatalf("WarmupCommon did not cache line icon %q", name)
		}
	}
	for _, name := range commonDuotoneIcons {
		if duotoneCache[name] == nil {
			t.Fatalf("WarmupCommon did not cache duotone icon %q", name)
		}
	}
	if brandCache == nil {
		t.Fatal("WarmupCommon did not cache BrandMark")
	}
}

func TestEmbeddedSVGsMatchDeclaredListsAndPrunedRemoved(t *testing.T) {
	for _, removed := range []string{"bell-off", "panel-left-close"} {
		if slices.Contains(LineNames, removed) {
			t.Fatalf("pruned icon %q still present in LineNames", removed)
		}
		if slices.Contains(DuotoneNames, removed) {
			t.Fatalf("pruned icon %q still present in DuotoneNames", removed)
		}
	}

	checkFS := func(fsys fs.FS, dir string, declared []string) {
		t.Helper()
		entries, err := fs.ReadDir(fsys, dir)
		if err != nil {
			t.Fatalf("ReadDir(%q): %v", dir, err)
		}
		var onDisk []string
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".svg") {
				continue
			}
			onDisk = append(onDisk, strings.TrimSuffix(e.Name(), ".svg"))
		}
		slices.Sort(onDisk)
		want := slices.Clone(declared)
		slices.Sort(want)
		if !slices.Equal(onDisk, want) {
			t.Fatalf("%s mismatch:\n  onDisk (%d): %v\n  declared (%d): %v", dir, len(onDisk), onDisk, len(want), want)
		}
	}

	checkFS(lineFS, "svg/line", LineNames)
	checkFS(duotoneFS, "svg/duotone", DuotoneNames)
}

func TestReferencedInternalIconLiteralsResolve(t *testing.T) {
	internalDir := filepath.Clean(filepath.Join("..", ".."))
	re := regexp.MustCompile(`icons\.(Line|Duotone)\("([a-z0-9-]+)"\)`)
	fallback := Line("square")

	err := filepath.WalkDir(internalDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		if strings.Contains(filepath.ToSlash(path), "/ui/icons/") {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		matches := re.FindAllSubmatch(raw, -1)
		for _, m := range matches {
			kind := string(m[1])
			name := string(m[2])
			if kind == "Line" {
				if svg := Line(name); svg == nil || (name != "square" && svg == fallback) {
					t.Errorf("%s: icons.Line(%q) fell back to square", path, name)
				}
			} else {
				if svg := Duotone(name); svg == nil || (name != "square" && svg == fallback) {
					t.Errorf("%s: icons.Duotone(%q) fell back to square", path, name)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal dir: %v", err)
	}
}
