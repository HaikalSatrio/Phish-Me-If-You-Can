package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/assessment"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/graph"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/report"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

func (s *Server) savedScenarios(id string) ([]assessment.Scenario, error) {
	var scenarios []assessment.Scenario
	err := storage.Read(filepath.Join(s.options.DataDir, id+".scenarios.json"), &scenarios)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return scenarios, err
}

// savedNarratives reads the examples the local model wrote for a case, keyed
// by scenario id. A case without any returns an empty map.
func (s *Server) savedNarratives(id string) (map[string]report.Narrative, error) {
	var n map[string]report.Narrative
	err := storage.Read(filepath.Join(s.options.DataDir, id+".narratives.json"), &n)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return n, err
}

func (s *Server) saveNarratives(id string, n map[string]report.Narrative) error {
	return storage.Replace(filepath.Join(s.options.DataDir, id+".narratives.json"), n)
}

func (s *Server) output(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	c, err := s.read(id)
	if err != nil {
		problem(w, 404, "Collection not found.")
		return
	}
	g := graph.Build(c, graph.Options{Policy: s.policy})
	out := assessment.Build(c, g, nil)
	if len(out.Profiles) == 0 {
		problem(w, 422, "Save at least one candidate first.")
		return
	}
	path := filepath.Join(s.options.DataDir, id+".scenarios.json")
	scenarios, err := s.savedScenarios(id)
	if err != nil {
		problem(w, 500, "Could not read saved scenarios.")
		return
	}
	// A case's snapshot never changes, but the assessment built from it can
	// after an update to the app or its policy. Saved scenarios that no longer
	// match it are stale, and the next explicit request writes them again.
	fresh := (assessment.DefensiveScenarios{}).Generate(out)
	stale := scenarios != nil && !sameScenarios(scenarios, fresh)
	if r.Method == "POST" {
		var input struct{}
		if err := decode(w, r, &input, 1024); err != nil {
			problem(w, 400, err.Error())
			return
		}
		switch {
		case scenarios == nil:
			scenarios = fresh
			if err := storage.WriteNew(path, scenarios); err != nil {
				if !os.IsExist(err) {
					problem(w, 500, "Could not save scenarios.")
					return
				}
				scenarios, err = s.savedScenarios(id)
				if err != nil {
					problem(w, 500, "Could not read saved scenarios.")
					return
				}
			}
		case stale:
			if err := storage.Replace(path, fresh); err != nil {
				problem(w, 500, "Could not save scenarios.")
				return
			}
			scenarios = fresh
		}
		stale = false
	}
	reply(w, 200, map[string]any{"output": out, "scenarios": scenarios, "scenarios_generated": scenarios != nil, "scenarios_stale": stale})
}

// sameScenarios compares scenarios as they are stored, so an empty list and
// a missing one read from disk are not mistaken for a change.
func sameScenarios(a, b []assessment.Scenario) bool {
	x, errA := json.Marshal(a)
	y, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(x, y)
}
