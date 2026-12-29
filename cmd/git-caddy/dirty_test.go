package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	gc "github.com/sigmonsays/git-caddy"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return string(out)
}

func setupRepoWithRemote(t *testing.T, root, name string) (remoteDir, localDir string) {
	t.Helper()
	remoteDir = filepath.Join(root, "remotes", name+".git")
	if err := os.MkdirAll(remoteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, remoteDir, "init", "--bare")

	localDir = filepath.Join(root, name)
	runGit(t, root, "clone", remoteDir, localDir)
	if err := os.WriteFile(filepath.Join(localDir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, localDir, "add", "README.md")
	runGit(t, localDir, "commit", "-m", "initial")
	runGit(t, localDir, "push", "-u", "origin", "HEAD")
	return remoteDir, localDir
}

func TestRepoStatusIsDirty(t *testing.T) {
	tests := []struct {
		name   string
		status *RepoStatus
		want   bool
	}{
		{"nil", nil, false},
		{"clean", &RepoStatus{Changes: 0, Ahead: 0, Behind: 0, HasUpstream: true}, false},
		{"changes", &RepoStatus{Changes: 1}, true},
		{"ahead", &RepoStatus{Ahead: 2, HasUpstream: true}, true},
		{"behind", &RepoStatus{Behind: 1, HasUpstream: true}, true},
		{"diverged", &RepoStatus{Ahead: 1, Behind: 3, HasUpstream: true}, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.status.IsDirty(); got != tc.want {
				t.Fatalf("IsDirty() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFilterDirtyResults(t *testing.T) {
	makeRes := func(name string, exists bool, st *RepoStatus, err error) *ProcessResult {
		return &ProcessResult{
			Repo:   &CompiledRepository{Repo: &gc.Repository{Name: name}},
			Exists: exists,
			Status: st,
			Err:    err,
		}
	}

	input := []*ProcessResult{
		makeRes("clean", true, &RepoStatus{Changes: 0, Ahead: 0, Behind: 0, HasUpstream: true}, nil),
		makeRes("missing-noclone", false, nil, nil),
		makeRes("staged", true, &RepoStatus{Changes: 1, HasUpstream: true}, nil),
		makeRes("ahead", true, &RepoStatus{Ahead: 1, HasUpstream: true}, nil),
		makeRes("behind", true, &RepoStatus{Behind: 2, HasUpstream: true}, nil),
		makeRes("errored", true, nil, errors.New("boom")),
	}

	got := filterDirtyResults(input)
	if len(got) != 4 {
		t.Fatalf("len(filterDirtyResults) = %d, want 4", len(got))
	}
	wantNames := []string{"staged", "ahead", "behind", "errored"}
	for i, want := range wantNames {
		if got[i].Repo.Repo.Name != want {
			t.Errorf("got[%d] = %q, want %q", i, got[i].Repo.Repo.Name, want)
		}
	}
}

func TestCollectRepoStatusDirtyScenarios(t *testing.T) {
	root := t.TempDir()
	cfg := &gc.Config{}

	// 1. Clean repo
	_, cleanDir := setupRepoWithRemote(t, root, "clean")
	st, err := CollectRepoStatusWithFetch(cfg, &gc.Repository{Name: "clean"}, cleanDir, false)
	if err != nil {
		t.Fatal(err)
	}
	if st.IsDirty() {
		t.Fatalf("expected clean repo to not be dirty, got %+v", st)
	}

	// 2. Staged uncommitted file
	_, stagedDir := setupRepoWithRemote(t, root, "staged")
	if err := os.WriteFile(filepath.Join(stagedDir, "staged.txt"), []byte("data\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, stagedDir, "add", "staged.txt")
	st, err = CollectRepoStatusWithFetch(cfg, &gc.Repository{Name: "staged"}, stagedDir, false)
	if err != nil {
		t.Fatal(err)
	}
	if !st.IsDirty() || st.Changes != 1 {
		t.Fatalf("expected staged repo to be dirty with 1 change, got %+v", st)
	}

	// 3. Unpushed commit (ahead of remote)
	_, aheadDir := setupRepoWithRemote(t, root, "ahead")
	if err := os.WriteFile(filepath.Join(aheadDir, "ahead.txt"), []byte("ahead\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, aheadDir, "add", "ahead.txt")
	runGit(t, aheadDir, "commit", "-m", "local commit")
	st, err = CollectRepoStatusWithFetch(cfg, &gc.Repository{Name: "ahead"}, aheadDir, false)
	if err != nil {
		t.Fatal(err)
	}
	if !st.IsDirty() || st.Ahead != 1 || st.Behind != 0 {
		t.Fatalf("expected ahead repo to be dirty with Ahead=1 Behind=0, got %+v", st)
	}

	// 4. Local out of date (behind remote) detected with fetch=true
	behindRemote, behindDir := setupRepoWithRemote(t, root, "behind")
	otherClone := filepath.Join(root, "behind-other")
	runGit(t, root, "clone", behindRemote, otherClone)
	if err := os.WriteFile(filepath.Join(otherClone, "remote.txt"), []byte("remote\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, otherClone, "add", "remote.txt")
	runGit(t, otherClone, "commit", "-m", "remote commit")
	runGit(t, otherClone, "push")

	stNoFetch, err := CollectRepoStatusWithFetch(cfg, &gc.Repository{Name: "behind"}, behindDir, false)
	if err != nil {
		t.Fatal(err)
	}
	if stNoFetch.Behind != 0 {
		t.Fatalf("expected Behind=0 before fetch, got %+v", stNoFetch)
	}

	stFetched, err := CollectRepoStatusWithFetch(cfg, &gc.Repository{Name: "behind"}, behindDir, true)
	if err != nil {
		t.Fatal(err)
	}
	if !stFetched.IsDirty() || stFetched.Behind != 1 || stFetched.Ahead != 0 {
		t.Fatalf("expected behind repo after fetch to be dirty with Behind=1 Ahead=0, got %+v", stFetched)
	}
}

func TestDirtyCommandCLI(t *testing.T) {
	root := t.TempDir()

	cleanRemote, _ := setupRepoWithRemote(t, root, "repo-clean")
	stagedRemote, stagedDir := setupRepoWithRemote(t, root, "repo-staged")
	aheadRemote, aheadDir := setupRepoWithRemote(t, root, "repo-ahead")
	behindRemote, _ := setupRepoWithRemote(t, root, "repo-behind")

	// Dirty #1: staged file
	if err := os.WriteFile(filepath.Join(stagedDir, "new.txt"), []byte("staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, stagedDir, "add", "new.txt")

	// Dirty #2: unpushed commit (ahead)
	if err := os.WriteFile(filepath.Join(aheadDir, "ahead.txt"), []byte("ahead\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, aheadDir, "add", "ahead.txt")
	runGit(t, aheadDir, "commit", "-m", "unpushed")

	// Dirty #3: remote commit (behind)
	otherClone := filepath.Join(root, "tmp-behind-pusher")
	runGit(t, root, "clone", behindRemote, otherClone)
	if err := os.WriteFile(filepath.Join(otherClone, "upstream.txt"), []byte("upstream\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, otherClone, "add", "upstream.txt")
	runGit(t, otherClone, "commit", "-m", "upstream commit")
	runGit(t, otherClone, "push")

	cfgPath := filepath.Join(root, "repositories.yaml")
	cfgYAML := fmt.Sprintf(`repositories:
  repos:
    - name: repo-clean
      destination: ./repo-clean
      remote: %s
    - name: repo-staged
      destination: ./repo-staged
      remote: %s
    - name: repo-ahead
      destination: ./repo-ahead
      remote: %s
    - name: repo-behind
      destination: ./repo-behind
      remote: %s
`, cleanRemote, stagedRemote, aheadRemote, behindRemote)
	if err := os.WriteFile(cfgPath, []byte(cfgYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	binPath := filepath.Join(root, "git-caddy")
	buildCmd := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}

	// Invoke exactly as described in issue #27: git-caddy dirty -c repositories.yaml -s repos --fetch --json
	cmd := exec.Command(binPath, "dirty", "-c", cfgPath, "-s", "repos", "--fetch", "--json")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git-caddy dirty failed: %v", err)
	}

	var rows []StatusRow
	if err := json.Unmarshal(out, &rows); err != nil {
		t.Fatalf("failed to decode JSON output: %v\nraw: %s", err, string(out))
	}

	if len(rows) != 3 {
		t.Fatalf("expected 3 dirty repos (clean excluded), got %d: %+v", len(rows), rows)
	}

	byName := make(map[string]StatusRow, len(rows))
	for _, r := range rows {
		byName[r.Name] = r
	}

	if _, found := byName["repo-clean"]; found {
		t.Fatalf("repo-clean should not appear in dirty output")
	}
	if r, ok := byName["repo-staged"]; !ok || r.Changes != 1 || r.State != "modified" {
		t.Errorf("unexpected repo-staged row: %+v", r)
	}
	if r, ok := byName["repo-ahead"]; !ok || r.Ahead == nil || *r.Ahead != 1 || r.Behind == nil || *r.Behind != 0 {
		t.Errorf("unexpected repo-ahead row: %+v", r)
	}
	if r, ok := byName["repo-behind"]; !ok || r.Behind == nil || *r.Behind != 1 || r.Ahead == nil || *r.Ahead != 0 {
		t.Errorf("unexpected repo-behind row: %+v", r)
	}
}
