package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Project is a hunting target: a name plus the in-scope targets you may test
// and the out-of-scope entries that must never appear in a command.
type Project struct {
	Name     string   `json:"name"`
	InScope  []string `json:"in_scope"`
	OutScope []string `json:"out_of_scope"`
}

// Projects are shared across every mode (web / AD / Linux / setup): an
// engagement and its scope are the same wherever you work, so they live in one
// file rather than one per mode. legacyProjectDirs are the old per-mode files,
// merged into the shared store once on first load so nothing created before the
// switch is lost.
const sharedProjectsDir = "pentest-suite"

var legacyProjectDirs = []string{"web", "active-directory", "linux", "setup"}

// projectsPath is where this app's projects persist, shared across all modes.
func projectsPath() string { return configProjectsPath(sharedProjectsDir) }

// configProjectsPath resolves a config sub-directory's projects.json.
func configProjectsPath(sub string) string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return sub + "-projects.json"
	}
	return filepath.Join(dir, sub, "projects.json")
}

// loadProjects reads the shared project list, returning nil if none exist. On
// first run (no shared file yet) it migrates any projects from the old per-mode
// files so a project created before the switch still shows up everywhere.
func loadProjects() []Project {
	if ps, ok := readProjects(projectsPath()); ok {
		return ps
	}
	merged := migrateLegacyProjects()
	if len(merged) > 0 {
		_ = saveProjectsList(merged)
	}
	return merged
}

// readProjects reads and parses a projects.json; ok is false when the file is
// absent or unreadable (so callers can tell "no file" from "empty list").
func readProjects(path string) (ps []Project, ok bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	if err := json.Unmarshal(data, &ps); err != nil {
		return nil, false
	}
	return ps, true
}

// migrateLegacyProjects merges the pre-shared per-mode project files into one
// list, unioning the scopes of any projects that share a name.
func migrateLegacyProjects() []Project {
	var out []Project
	byName := map[string]int{}
	for _, sub := range legacyProjectDirs {
		ps, ok := readProjects(configProjectsPath(sub))
		if !ok {
			continue
		}
		for _, p := range ps {
			if i, seen := byName[p.Name]; seen {
				out[i].InScope = unionStrings(out[i].InScope, p.InScope)
				out[i].OutScope = unionStrings(out[i].OutScope, p.OutScope)
				continue
			}
			byName[p.Name] = len(out)
			out = append(out, p)
		}
	}
	return out
}

// unionStrings appends entries of b not already in a, preserving order.
func unionStrings(a, b []string) []string {
	for _, v := range b {
		if !contains(a, v) {
			a = append(a, v)
		}
	}
	return a
}

// saveProjectsList writes the shared project list to disk, one file across every
// mode of the --web server.
func saveProjectsList(ps []Project) error {
	path := projectsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(ps, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
