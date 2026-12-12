package suite

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Entry is one program's line in manifest.json.
type Entry struct {
	ID           string `json:"id"`
	Rule         string `json:"rule"`
	Entry        string `json:"entry"`
	Flow         string `json:"flow"`
	Violating    bool   `json:"violating"`
	Split        string `json:"split"`
	Rewrite      string `json:"rewrite,omitempty"`
	Source       string `json:"source,omitempty"`
	Dir          string `json:"dir"`
	ExpectedFile string `json:"expected_file"`
	ExpectedLine int    `json:"expected_line"`
}

// Manifest describes a written suite.
type Manifest struct {
	Seed     int64   `json:"seed"`
	Programs []Entry `json:"programs"`
}

// EntryOf describes p for the manifest.
func EntryOf(p Program) Entry {
	e := Entry{
		ID: p.ID, Rule: p.Cell.Rule, Entry: p.Cell.Entry, Flow: p.Cell.Flow.String(),
		Violating: p.Violating, Split: p.Split.String(), Dir: p.Dir(),
		ExpectedFile: filepath.Join(p.Dir(), p.ExpectedFile), ExpectedLine: p.ExpectedLine,
	}
	if p.Rewrite != None {
		e.Rewrite = p.Rewrite.String()
	}
	if p.Source != nil {
		e.Source = p.Source.ID
	}
	return e
}

// WriteManifest saves manifest.json in root.
func WriteManifest(root string, seed int64, ps []Program) error {
	m := Manifest{Seed: seed}
	for _, p := range ps {
		m.Programs = append(m.Programs, EntryOf(p))
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "manifest.json"), append(b, '\n'), 0o644)
}

// ReadManifest loads manifest.json from root.
func ReadManifest(root string) (*Manifest, error) {
	b, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		return nil, err
	}
	var m Manifest
	return &m, json.Unmarshal(b, &m)
}
