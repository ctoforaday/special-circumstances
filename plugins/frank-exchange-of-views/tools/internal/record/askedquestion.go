package record

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/migration"
)

// THE QUESTION THE RUN WAS ASKED HAS ONE CARRIER: `topic` in inputs/run-config.json, which setup
// writes from the operator's words (RunConfig.Topic). Every reader of it — the delivery each seat is
// handed at dispatch, the `question` view, run.md — asks AskedQuestion, and no engine carries a copy.

// AskedQuestion is the question run was asked, as setup stored it, or the reason it cannot be read: a
// run whose settings are missing, do not read or hold no question has an error, never a blank.
func AskedQuestion(run Run) (string, error) {
	rc, err := ReadRunConfig(run)
	switch {
	case err != nil:
		return "", err
	case rc == nil:
		return "", errors.New("inputs/" + RunConfigName + " is not there")
	case strings.TrimSpace(rc.Topic) == "":
		return "", errors.New("inputs/" + RunConfigName + " holds no question")
	}
	return rc.Topic, nil
}

// The top-level entries of a run's inputs/ that the tool writes, each named here and nowhere else, so
// StagedInputs lists what a person staged there and nothing the tool did. feov-migrate's own is
// migration.ManifestName.
const (
	// InputsDir is the run directory's inputs/: the run's settings, its pins and law, and whatever the
	// operator staged beside them.
	InputsDir = "inputs"
	// RunConfigName is the run's settings (RunConfig), which setup writes and feov-migrate rewrites.
	RunConfigName = "run-config.json"
	// RunConfigStaging is the prefix of the file setup writes the settings to before they are put in
	// place under RunConfigName.
	RunConfigStaging = RunConfigName + ".setup-"
	// PinnedName is the run's pins, which setup writes.
	PinnedName = "PINNED.md"
	// LawName is the directory setup mirrors the project's law into.
	LawName = "law"
	// CorpusDigestName is what capture writes in place of the bulky staged corpora.
	CorpusDigestName = "corpus-sha256.json"
)

// toolWrites reports whether name is an entry of inputs/ the tool writes.
func toolWrites(name string) bool {
	switch name {
	case RunConfigName, PinnedName, LawName, CorpusDigestName, migration.ManifestName:
		return true
	}
	return strings.HasPrefix(name, RunConfigStaging)
}

// StagedInput is one top-level entry of a run's inputs/ that a person put there.
type StagedInput struct {
	Name string `json:"name"`
	// Files is how many files the entry holds where it is a directory, at any depth; absent for a file.
	Files *int `json:"files,omitempty"`
}

// String is the entry on one line.
func (s StagedInput) String() string {
	switch {
	case s.Files == nil:
		return s.Name
	case *s.Files == 1:
		return s.Name + "/ (1 file)"
	}
	return fmt.Sprintf("%s/ (%d files)", s.Name, *s.Files)
}

// StagedInputs is what was staged for run in its inputs/, in name order: every top-level entry but the
// ones the tool writes. A run with no inputs/ has none.
func StagedInputs(run Run) ([]StagedInput, error) {
	dir := filepath.Join(run.Dir(), InputsDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("inputs/ could not be listed: %w", err)
	}
	var out []StagedInput
	for _, e := range entries {
		if toolWrites(e.Name()) {
			continue
		}
		s := StagedInput{Name: e.Name()}
		if e.IsDir() {
			n := 0
			if err := filepath.WalkDir(filepath.Join(dir, e.Name()), func(_ string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() {
					n++
				}
				return err
			}); err != nil {
				return nil, fmt.Errorf("inputs/%s could not be listed: %w", e.Name(), err)
			}
			s.Files = &n
		}
		out = append(out, s)
	}
	return out, nil
}
