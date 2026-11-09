package review

import (
	"slices"
	"strings"
	"testing"
)

func TestFeatureAdditionRetainsFileHistoryAfterIntegrationEdit(t *testing.T) {
	for _, mode := range []string{"merge", "fast-forward"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			const path = "src/added file.txt"
			f.git("checkout", "-b", "feature")
			start := f.commit("create feature file", map[string]string{path: baseText()})
			f.git("checkout", "dev")
			f.git("merge", "--ff-only", "feature")
			integrated := strings.Replace(baseText(), "line 20", "INTEGRATION EDIT", 1)
			upstream := f.commit("edit the feature file in integration", map[string]string{
				path: integrated, "unrelated.txt": "INTEGRATION ONLY\n",
			})
			f.git("checkout", "feature")
			if mode == "merge" {
				f.commit("continue feature before synchronizing", map[string]string{"other-feature.txt": "FEATURE\n"})
				f.git("merge", "--no-edit", "dev")
			} else {
				f.git("merge", "--ff-only", "dev")
			}

			result := f.analyze(start)
			at := slices.IndexFunc(result.Files, func(file FileHistory) bool { return file.Path == path })
			if at < 0 || result.Files[at].CreatedBy != start || !result.Files[at].HasIntegrationEdits {
				t.Fatalf("file history lost the feature addition: %+v", result.Files)
			}
			if strings.Contains(result.Patch, path) || strings.Contains(result.Patch, "INTEGRATION") {
				t.Fatalf("ambiguous or integration changes leaked into the isolated patch:\n%s", result.Patch)
			}
			creation, ok := result.FilePatch(start)
			if !ok || !slices.Contains(creation.Paths, path) || !strings.Contains(creation.Patch, "new file mode") {
				t.Fatalf("missing historical creation patch: %+v", creation)
			}
			patch, ok := result.FilePatch(upstream)
			if !ok || patch.Reason != "Integration change" || !strings.Contains(patch.Patch, "+INTEGRATION EDIT") ||
				strings.Contains(patch.Patch, "unrelated.txt") {
				t.Fatalf("integration history did not isolate the file: %+v", patch)
			}
		})
	}
}
