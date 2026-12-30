//go:build linux

package internal

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Exercise the exact tracked shared guard used by both workflow lanes
// against real isolated Git worktrees, not a reimplementation of its rules.
func TestReleaseWorktreeGuard(t *testing.T) {
	script, err := filepath.Abs("../scripts/check-release-worktree.sh")
	if err != nil {
		t.Fatal(err)
	}
	const original = "{\n  \"version\": \"0.0.0\",\n  \"name\": \"fixture\"\n}\n"
	const stable = "{\n  \"version\": \"0.4.3\",\n  \"name\": \"fixture\"\n}\n"
	for _, tc := range []struct {
		name, phase, want string
		edit              func(*testing.T, string, func(...string))
	}{
		{name: "before-clean", phase: "before"},
		{name: "before-preexisting-dist", phase: "before", want: "preexisting-dist", edit: func(t *testing.T, dir string, _ func(...string)) {
			worktreeMkdir(t, filepath.Join(dir, "dist"))
		}},
		{name: "before-ignored-file", phase: "before", want: "untracked-input", edit: func(t *testing.T, dir string, _ func(...string)) {
			worktreeWrite(t, filepath.Join(dir, ".env"), "fixture")
		}},
		{name: "before-hidden-index", phase: "before", want: "hidden-index-entry", edit: func(_ *testing.T, _ string, git func(...string)) {
			git("update-index", "--assume-unchanged", "plugin.json")
		}},
		{name: "after-generated-dist", phase: "after"},
		{name: "after-generated-dist-quoted-name", phase: "after", edit: func(t *testing.T, dir string, _ func(...string)) {
			worktreeWrite(t, filepath.Join(dir, "dist", "line\nbreak"), "fixture")
		}},
		{name: "after-untracked-line-break", phase: "after", want: "untracked-outside-dist", edit: func(t *testing.T, dir string, _ func(...string)) {
			worktreeWrite(t, filepath.Join(dir, "outside\nname"), "fixture")
		}},
		{name: "after-snapshot-stamp", phase: "after"},
		{name: "after-untracked-sibling", phase: "after", want: "untracked-outside-dist", edit: func(t *testing.T, dir string, _ func(...string)) {
			worktreeWrite(t, filepath.Join(dir, "dist-other"), "fixture")
		}},
		{name: "after-ignored-file", phase: "after", want: "untracked-outside-dist", edit: func(t *testing.T, dir string, _ func(...string)) {
			worktreeWrite(t, filepath.Join(dir, ".env"), "fixture")
		}},
		{name: "after-lock-drift", phase: "after", want: "tracked-drift", edit: func(t *testing.T, dir string, _ func(...string)) {
			worktreeWrite(t, filepath.Join(dir, "go.sum"), "changed")
		}},
		{name: "after-staged-drift", phase: "after", want: "staged-drift", edit: func(_ *testing.T, _ string, git func(...string)) {
			git("add", "plugin.json")
		}},
		{name: "after-hidden-index", phase: "after", want: "hidden-index-entry", edit: func(_ *testing.T, _ string, git func(...string)) {
			git("update-index", "--skip-worktree", "go.sum")
		}},
		{name: "after-missing-stamp", phase: "after", want: "manifest-stamp", edit: func(t *testing.T, dir string, _ func(...string)) {
			worktreeWrite(t, filepath.Join(dir, "plugin.json"), original)
		}},
		{name: "after-unrelated-manifest-edit", phase: "after", want: "manifest-stamp", edit: func(t *testing.T, dir string, _ func(...string)) {
			worktreeWrite(t, filepath.Join(dir, "plugin.json"), strings.Replace(stable, "fixture", "changed", 1))
		}},
		{name: "after-executable-manifest", phase: "after", want: "manifest-file", edit: func(t *testing.T, dir string, _ func(...string)) {
			worktreeMust(t, os.Chmod(filepath.Join(dir, "plugin.json"), 0755))
		}},
		{name: "after-root-symlink", phase: "after", want: "generated-root", edit: func(t *testing.T, dir string, _ func(...string)) {
			target := filepath.Join(t.TempDir(), "generated")
			worktreeMust(t, os.Rename(filepath.Join(dir, "dist"), target))
			worktreeMust(t, os.Symlink(target, filepath.Join(dir, "dist")))
		}},
		{name: "after-member-symlink", phase: "after", want: "generated-file-type", edit: func(t *testing.T, dir string, _ func(...string)) {
			worktreeMust(t, os.Symlink("../plugin.json", filepath.Join(dir, "dist", "alias")))
		}},
		{name: "after-member-hardlink", phase: "after", want: "generated-file-type", edit: func(t *testing.T, dir string, _ func(...string)) {
			worktreeMust(t, os.Link(filepath.Join(dir, "plugin.json"), filepath.Join(dir, "dist", "alias")))
		}},
		{name: "after-missing-inventory", phase: "after", want: "generated-inventory", edit: func(t *testing.T, dir string, _ func(...string)) {
			worktreeMust(t, os.Remove(filepath.Join(dir, "dist", "artifacts.json")))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			temp := t.TempDir()
			env := []string{
				"PATH=" + os.Getenv("PATH"), "HOME=" + temp, "RUNNER_TEMP=" + temp,
				"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
				"GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
				"GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid",
			}
			run := func(name string, args ...string) ([]byte, error) {
				cmd := exec.Command(name, args...)
				cmd.Dir, cmd.Env = dir, env
				return cmd.CombinedOutput()
			}
			git := func(args ...string) {
				t.Helper()
				body, err := run("git", args...)
				if err != nil {
					t.Fatalf("fixture git failed: %v: %s", err, body)
				}
			}
			git("init", "--quiet", "--initial-branch=main")
			git("config", "core.filemode", "true")
			worktreeWrite(t, filepath.Join(dir, "plugin.json"), original)
			worktreeWrite(t, filepath.Join(dir, "go.mod"), "module example.invalid/fixture\n")
			worktreeWrite(t, filepath.Join(dir, "go.sum"), "")
			worktreeWrite(t, filepath.Join(dir, ".gitignore"), ".env\n")
			git("add", ".")
			git("commit", "--quiet", "-m", "fixture")
			head, err := run("git", "rev-parse", "HEAD")
			worktreeMust(t, err)
			sha := strings.TrimSpace(string(head))
			args := []string{script, tc.phase, sha}
			if tc.phase == "after" {
				// The actual shared preflight must accept all unchanged
				// fixtures before we create any synthetic GoReleaser output.
				if body, err := run("bash", script, "before", sha); err != nil {
					t.Fatalf("matched preflight failed: %v: %s", err, body)
				}
				version, manifest := "0.4.3", stable
				if tc.name == "after-snapshot-stamp" {
					short, err := run("git", "show", "--format=%h", "HEAD", "--quiet")
					worktreeMust(t, err)
					version += "-SNAPSHOT-" + strings.TrimSpace(string(short))
					manifest = strings.Replace(stable, "0.4.3", version, 1)
				}
				args = append(args, version)
				worktreeWrite(t, filepath.Join(dir, "plugin.json"), manifest)
				worktreeMkdir(t, filepath.Join(dir, "dist"))
				worktreeWrite(t, filepath.Join(dir, "dist", "artifacts.json"), "[]\n")
				worktreeWrite(t, filepath.Join(dir, "dist", "checksums.txt"), "fixture\n")
				worktreeMkdir(t, filepath.Join(dir, "dist", "linux_amd64"))
				worktreeWrite(t, filepath.Join(dir, "dist", "linux_amd64", "binary"), "fixture")
			}
			if tc.edit != nil {
				tc.edit(t, dir, git)
			}
			body, err := run("bash", args...)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("matched guard refused: %v: %s", err, body)
				}
				return
			}
			want := "release worktree refused: " + tc.want + "\n"
			if tc.want == "untracked-outside-dist" {
				census, censusErr := run("git", "ls-files", "--others", "-z")
				worktreeMust(t, censusErr)
				want = fmt.Sprintf("release worktree census: outside=1 sha256=%x\n", sha256.Sum256(census)) + want
			}
			if err == nil || string(body) != want {
				t.Fatalf("guard refusal mismatch: err=%v output=%q want=%q", err, body, want)
			}
		})
	}
}

func worktreeMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func worktreeWrite(t *testing.T, path, contents string) {
	t.Helper()
	worktreeMust(t, os.WriteFile(path, []byte(contents), 0600))
}

func worktreeMkdir(t *testing.T, path string) {
	t.Helper()
	worktreeMust(t, os.Mkdir(path, 0700))
}

func TestReleaseWorktreeWorkflowWiring(t *testing.T) {
	for _, tc := range []struct {
		path, build, after string
	}{
		{"release.yml", "args: release --clean", `bash scripts/check-release-worktree.sh after "$GITHUB_SHA" "${GITHUB_REF_NAME#v}"`},
		{"release-candidate.yml", "args: release --snapshot --clean", `bash scripts/check-release-worktree.sh after "$GITHUB_SHA" "${CANDIDATE_TAG#v}-SNAPSHOT-$short"`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			raw, err := os.ReadFile("../.github/workflows/" + tc.path)
			worktreeMust(t, err)
			source := string(raw)
			const before = `bash scripts/check-release-worktree.sh before "$GITHUB_SHA"`
			i, j, k := strings.Index(source, before), strings.Index(source, tc.build), strings.Index(source, tc.after)
			if i < 0 || j <= i || k <= j || strings.Count(source, before) != 1 || strings.Count(source, tc.after) != 1 {
				t.Fatal("both real workflow lanes must use the shared guard around the pinned build")
			}
		})
	}
}

func TestReleaseManifestStampHooks(t *testing.T) {
	raw, err := os.ReadFile("../.goreleaser.yaml")
	worktreeMust(t, err)
	const stampLine = `    - "sed -i.bak 's/\"version\": \".*\"/\"version\": \"{{ .Version }}\"/' plugin.json"`
	const cleanupLine = `    - "rm -f -- plugin.json.bak"`
	source := string(raw)
	if strings.Count(source, stampLine) != 1 || strings.Count(source, cleanupLine) != 1 ||
		!strings.Contains(source, stampLine+"\n"+cleanupLine+"\n") {
		t.Fatal("release manifest stamp and cleanup must be distinct consecutive hooks")
	}
	// The pinned GoReleaser hook runner dispatches one parsed argv, not a
	// shell command chain. Exercise both exact configured command shapes.
	stamp, err := strconv.Unquote(strings.TrimPrefix(stampLine, "    - "))
	worktreeMust(t, err)
	const prefix, suffix = "sed -i.bak '", "' plugin.json"
	if !strings.HasPrefix(stamp, prefix) || !strings.HasSuffix(stamp, suffix) {
		t.Fatal("unexpected stamp command")
	}
	expr := strings.TrimSuffix(strings.TrimPrefix(stamp, prefix), suffix)
	const version = "0.4.3-SNAPSHOT-abc1234"
	if strings.Count(expr, "{{ .Version }}") != 1 {
		t.Fatal("unexpected stamp template")
	}
	expr = strings.Replace(expr, "{{ .Version }}", version, 1)
	cleanup, err := strconv.Unquote(strings.TrimPrefix(cleanupLine, "    - "))
	worktreeMust(t, err)
	dir := t.TempDir()
	const original = "{\n  \"version\": \"0.0.0\",\n  \"name\": \"fixture\"\n}\n"
	const expected = "{\n  \"version\": \"" + version + "\",\n  \"name\": \"fixture\"\n}\n"
	manifest := filepath.Join(dir, "plugin.json")
	backup := filepath.Join(dir, "plugin.json.bak")
	worktreeWrite(t, manifest, original)
	worktreeWrite(t, filepath.Join(dir, "unrelated"), "keep")
	run := func(argv ...string) {
		t.Helper()
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = dir
		if body, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("configured hook failed: %v: %s", err, body)
		}
	}
	run("sed", "-i.bak", expr, "plugin.json")
	body, err := os.ReadFile(backup)
	worktreeMust(t, err)
	if string(body) != original {
		t.Fatal("stamp did not leave the expected original backup")
	}
	body, err = os.ReadFile(manifest)
	worktreeMust(t, err)
	if string(body) != expected {
		t.Fatal("stamp did not produce the exact manifest")
	}
	run(strings.Fields(cleanup)...)
	if _, err := os.Lstat(backup); !os.IsNotExist(err) {
		t.Fatalf("cleanup did not remove the exact backup: %v", err)
	}
	body, err = os.ReadFile(manifest)
	worktreeMust(t, err)
	if string(body) != expected {
		t.Fatal("cleanup changed the stamped manifest")
	}
	body, err = os.ReadFile(filepath.Join(dir, "unrelated"))
	worktreeMust(t, err)
	if string(body) != "keep" {
		t.Fatal("cleanup changed an unrelated file")
	}
}
