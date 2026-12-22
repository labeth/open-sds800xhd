package scopeboard

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// engdoc names an unsatisfied requirement by its place in the list and an
// orphaned one by its id, and a deferral must repeat the name. So each place
// deferred in model/assurance.yml is followed by the id it stands for, and
// this test holds the two together when a requirement is put in between. It
// names no requirement itself: it checks the model, not the scope.
func TestDeferredPlacesNameTheirRequirement(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "model", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	ids := regexp.MustCompile(`(?m)^- id: (REQ-HD-\d+)$`).FindAllStringSubmatch(read("requirements.yml"), -1)
	text := read("assurance.yml")
	places := regexp.MustCompile(`(?m)path: requirements\[\d+\]$`).FindAllString(text, -1)
	pairs := regexp.MustCompile(`path: requirements\[(\d+)\]\n +- code: requirement\.orphan\n +path: requirements\[(REQ-HD-\d+)\]`).FindAllStringSubmatch(text, -1)
	if len(pairs) != len(places) {
		t.Errorf("%d places are deferred, %d of them with the id after them", len(places), len(pairs))
	}
	for _, p := range pairs {
		if i, err := strconv.Atoi(p[1]); err != nil || i >= len(ids) || ids[i][1] != p[2] {
			t.Errorf("place %s of the requirements is not %s: correct it in model/assurance.yml", p[1], p[2])
		}
	}
}
