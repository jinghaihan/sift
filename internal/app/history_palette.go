package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/jinghaihan/sift/internal/review"
)

func (w *window) openFileHistory(path string) {
	w.historicalPath = path
	w.historicalQuery = ""
	w.historicalRow = 0
	w.featureHistoryOpen = true
}

func (w *window) fileHistoryActions(c *ui.Context, f *fileState) {
	if f.canExpand() && len(f.newLines) > 0 {
		iconButton(c, iconExpand, fmt.Sprintf("Show full file (%d lines)", len(f.newLines))).OnClick(func() {
			f.expanded = map[int]gapShown{}
			for i := 0; i <= len(f.Hunks); i++ {
				f.expanded[i] = gapShown{top: max(0, f.gapBefore(i).count)}
			}
			f.collapsed, f.metricsDone = false, false
			w.rowsDirty = true
		})
	}
	label := "Review file history"
	if f.history.CreatedBy != "" {
		label += " (created in " + shortHash(f.history.CreatedBy) + ")"
	}
	iconButton(c, iconHistory, label).TextColor(c.Theme().Warning).OnClick(func() {
		w.openFileHistory(f.Path)
	})
}

func (w *window) featureHistoryPalette(c *ui.Context) {
	if !w.featureHistoryOpen || w.featureResult == nil {
		return
	}
	query := strings.TrimSpace(w.historicalQuery)
	var items []command
	add := func(patches []review.Uncertain) {
		for _, patch := range patches {
			if w.historicalPath != "" && !slices.Contains(patch.Paths, w.historicalPath) {
				continue
			}
			if !fuzzyMatch(patch.Commit+" "+patch.Subject+" "+patch.Reason+" "+strings.Join(patch.Paths, " "), query) {
				continue
			}
			kind, _, _ := strings.Cut(patch.Reason, " · ")
			items = append(items, command{
				id: patch.Commit, label: "Historical patch " + patch.Commit,
				title: patch.Subject, hint: kind, keys: shortHash(patch.Commit),
				run: func() { w.setSource(source{kind: sourceHistorical, ref: patch.Commit}) },
			})
		}
	}
	add(w.featureResult.Uncertain)
	if w.historicalPath != "" {
		add(w.featureResult.IntegrationEdits)
	}
	placeholder := "Search historical changes…"
	if w.historicalPath != "" {
		placeholder = "History for " + w.historicalPath
	}
	commandPalette(c, paletteView{
		open: &w.featureHistoryOpen, query: &w.historicalQuery, row: &w.historicalRow,
		list: &w.historicalList, pointer: &w.historicalPointer,
		label: "Historical changes picker", inputLabel: "Search historical changes",
		placeholder: placeholder, icon: iconHistory, items: items,
	})
}
