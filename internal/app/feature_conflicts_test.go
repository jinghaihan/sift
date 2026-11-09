package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/jinghaihan/sift/internal/diff"
	"github.com/jinghaihan/sift/internal/git"
	"github.com/jinghaihan/sift/internal/review"
)

func TestConflictOnlyFeatureDoesNotLookEmpty(t *testing.T) {
	branch := "feature/search"
	w := newWindow(&git.Repo{Root: filepath.Join(t.TempDir(), "example")}, source{kind: sourceFeature, ref: branch})
	w.featureBranch, w.hold = branch, true
	w.featureResult = &review.Result{Scope: review.Scope{Branch: branch}, Uncertain: []review.Uncertain{
		{Commit: strings.Repeat("e41dd59b", 5), Subject: "fix: preserve search behavior after merging dev", Reason: "Merge resolution · historical changes", Patch: "historical patch"},
		{Commit: strings.Repeat("28dfe999", 5), Subject: "feat: keep the query when navigating back", Reason: "Overlapping changes · historical feature patch", Patch: "historical patch"},
		{Commit: strings.Repeat("6199be58", 5), Subject: "fix: retain keyboard navigation on refresh", Reason: "Overlapping changes · historical feature patch", Patch: "historical patch"},
	}}
	tt := ui.NewTester(w.view, 1100, 760)
	if !tt.HasText("Review historical changes from the warning menu above.") || tt.HasText("No local changes") {
		t.Fatal("conflict-only changes were presented as an empty feature")
	}
	if !tt.HasText("Historical changes") || tt.HasText(w.featureResult.Uncertain[0].Subject) {
		t.Fatal("the main view duplicates the warning menu's history list")
	}
	snapshot(t, tt, "conflict-only-godiff-empty")
	tt.SetDark(true)
	tt.Frame()
	snapshot(t, tt, "conflict-only-godiff-empty-dark")
	tt.SetDark(false)
	tt.Frame()
	if err := tt.Click("3 historical conflict patches"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Historical changes picker"); !ok || !tt.HasText(w.featureResult.Uncertain[1].Subject) {
		t.Fatal("warning menu did not show the historical changes")
	}
	snapshot(t, tt, "history-palette-light")
	tt.SetDark(true)
	tt.Frame()
	snapshot(t, tt, "history-palette-dark")
	tt.SetDark(false)
	tt.Frame()
	if err := tt.Click("Historical patch " + w.featureResult.Uncertain[1].Commit); err != nil {
		t.Fatal(err)
	}
	if w.source.kind != sourceHistorical || w.source.ref != w.featureResult.Uncertain[1].Commit || w.featureHistoryOpen {
		t.Fatal("conflict-only view did not open its retained changes")
	}
	if err := tt.Click("Back to feature review"); err != nil {
		t.Fatal(err)
	}
	if w.source.kind != sourceFeature || w.source.ref != branch {
		t.Fatal("home did not return to the same feature review")
	}
}

func TestFeatureFileHistoryKeepsNetCountsAndShowsFullFile(t *testing.T) {
	const branch = "feature/vision"
	const path = "src/face-detector/index.ts"
	w := newWindow(&git.Repo{Root: t.TempDir()}, source{kind: sourceFeature, ref: branch})
	w.featureBranch, w.hold = branch, true
	created, integrated := strings.Repeat("1", 40), strings.Repeat("2", 40)
	file := review.FileHistory{Path: path, Blob: "file", CreatedBy: created, HasIntegrationEdits: true}
	w.featureResult = &review.Result{
		Scope: review.Scope{Branch: branch},
		Files: []review.FileHistory{file},
		Uncertain: []review.Uncertain{
			{Commit: created, Subject: "Create face detector", Paths: []string{path}},
			{Commit: strings.Repeat("3", 40), Subject: "Unrelated history", Paths: []string{"other.ts"}},
		},
		IntegrationEdits: []review.Uncertain{
			{Commit: integrated, Subject: "Guard the capture session", Reason: "Integration change", Paths: []string{path}},
		},
	}
	w.setFiles(featureReviewFiles(w.featureResult))
	f := w.files[0]
	f.history = &file
	f.newLines = diff.SplitLines(strings.Repeat("const line = 1;\n", 49) + "const finalLine = true;\n")
	f.oldLines, f.loaded = f.newLines, true
	w.buildTree()
	tt := ui.NewTester(w.view, 1100, 760)
	if !tt.HasText("Feature addition · Integration edits") || statusLetter(f) != "A" || f.Additions != 0 || f.Deletions != 0 {
		t.Fatal("historical file lost its origin or was counted as isolated changes")
	}
	if err := tt.Click("Show full file (50 lines)"); err != nil {
		t.Fatal(err)
	}
	if f.expanded[0].top != 50 {
		t.Fatal("full file action did not expand the current contents")
	}
	snapshot(t, tt, "feature-addition-full-file")
	if err := tt.Click("Review file history (created in " + shortHash(created) + ")"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Create face detector") || !tt.HasText("Guard the capture session") || tt.HasText("Unrelated history") {
		t.Fatal("file history omitted related changes or showed unrelated ones")
	}
	snapshot(t, tt, "feature-addition-history")
}
