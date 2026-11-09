package review

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/jinghaihan/sift/internal/diff"
)

// FileHistory identifies a live file with review material outside the net diff.
// CreatedBy records feature ownership of the creation, independent of the
// file's status in the isolated patch.
type FileHistory struct {
	Path                string `json:"path"`
	Blob                string `json:"blob"`
	CreatedBy           string `json:"createdBy,omitempty"`
	HasIntegrationEdits bool   `json:"hasIntegrationEdits,omitempty"`
}

func (f FileHistory) Label() string {
	switch {
	case f.CreatedBy == "":
		return "Partial diff"
	case f.HasIntegrationEdits:
		return "Feature addition · Integration edits"
	default:
		return "Feature addition · Partial diff"
	}
}

func patchPaths(patch string) []string {
	var paths []string
	for _, file := range diff.Parse([]byte(patch)) {
		paths = append(paths, file.Path)
	}
	return paths
}

// FilePatch finds a separately labeled patch for the historical view.
func (r Result) FilePatch(commit string) (Uncertain, bool) {
	for _, patches := range [][]Uncertain{r.Uncertain, r.IntegrationEdits} {
		for _, patch := range patches {
			if patch.Commit == commit {
				return patch, true
			}
		}
	}
	return Uncertain{}, false
}

func (r *Result) collectFileHistory(ctx context.Context, repo gitRepository, commits []Commit, creations map[string]string, base string) error {
	tip, err := treeBlobs(ctx, repo, r.Tip)
	if err != nil {
		return err
	}
	baseBlobs, err := treeBlobs(ctx, repo, base)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, patch := range r.Uncertain {
		for _, path := range patch.Paths {
			if tip[path] == "" || seen[path] {
				continue
			}
			seen[path] = true
			r.Files = append(r.Files, FileHistory{Path: path, Blob: tip[path]})
		}
	}
	slices.SortFunc(r.Files, func(a, b FileHistory) int { return strings.Compare(a.Path, b.Path) })

	byID := make(map[string]Commit, len(commits))
	for _, commit := range commits {
		byID[commit.ID] = commit
	}
	var createdPaths []string
	for i := range r.Files {
		file := &r.Files[i]
		commit := byID[creations[file.Path]]
		if baseBlobs[file.Path] != "" || len(commit.Parents) != 1 {
			continue
		}
		// The conflict patch may have been limited to the destination path.
		// Verify the addition without filtering out a possible rename source.
		added, err := repo.run(ctx, "diff", "--find-renames", "--diff-filter=A", "--name-only", "-z", commit.Parents[0], commit.ID, "--")
		if err != nil {
			return err
		}
		if slices.Contains(strings.Split(added, "\x00"), file.Path) {
			file.CreatedBy = commit.ID
			createdPaths = append(createdPaths, ":(literal)"+file.Path)
		}
	}
	if len(createdPaths) == 0 {
		return nil
	}
	return r.collectIntegrationEdits(ctx, repo, byID, createdPaths)
}

func treeBlobs(ctx context.Context, repo gitRepository, ref string) (map[string]string, error) {
	raw, err := repo.run(ctx, "ls-tree", "-rz", "--full-tree", ref)
	if err != nil {
		return nil, err
	}
	blobs := map[string]string{}
	for entry := range strings.SplitSeq(raw, "\x00") {
		meta, path, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if ok && len(fields) == 3 && fields[1] == "blob" {
			blobs[path] = fields[2]
		}
	}
	return blobs, nil
}

func (r *Result) collectIntegrationEdits(ctx context.Context, repo gitRepository, byID map[string]Commit, paths []string) error {
	feature := map[string]bool{}
	integration := map[string]bool{}
	for _, proof := range r.Provenance {
		commit := byID[proof.ID]
		var from, to string
		switch proof.Role {
		case featureCommit:
			feature[proof.ID] = true
		case featureMerge:
			feature[proof.ID] = true
			if len(commit.Parents) == 2 {
				from, to = commit.Parents[0], commit.Parents[1]
			}
		case integrationMerge:
			if len(commit.Parents) == 2 {
				from, to = commit.Parents[0], commit.Parents[1]
			}
		case integrationUpdate:
			from, to = proof.Previous, proof.ID
		}
		if from == "" {
			continue
		}
		args := append([]string{"rev-list", "--full-history", "--no-merges", to, "^" + from, "--"}, paths...)
		raw, err := repo.run(ctx, args...)
		if err != nil {
			return err
		}
		for id := range strings.FieldsSeq(raw) {
			if proof.Role == featureMerge {
				feature[id] = true
			} else {
				integration[id] = true
			}
		}
	}
	ids := slices.Sorted(maps.Keys(integration))
	for _, id := range ids {
		commit := byID[id]
		if feature[id] || len(commit.Parents) != 1 {
			continue
		}
		var affected []string
		for _, file := range r.Files {
			if file.CreatedBy != "" && hasAncestor(byID, id, file.CreatedBy) {
				affected = append(affected, ":(literal)"+file.Path)
			}
		}
		if len(affected) == 0 {
			continue
		}
		args := append([]string{"diff", "--no-ext-diff", "--no-color", commit.Parents[0], id, "--"}, affected...)
		patch, err := repo.run(ctx, args...)
		if err != nil {
			return err
		}
		if paths := patchPaths(patch); len(paths) > 0 {
			r.IntegrationEdits = append(r.IntegrationEdits, Uncertain{Commit: id, Subject: commit.Subject, Reason: "Integration change", Patch: patch, Paths: paths})
			for i := range r.Files {
				if slices.Contains(paths, r.Files[i].Path) {
					r.Files[i].HasIntegrationEdits = true
				}
			}
		}
	}
	return nil
}
