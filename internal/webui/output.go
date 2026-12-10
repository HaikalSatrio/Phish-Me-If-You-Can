package webui

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/assessment"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/graph"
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
	if r.Method == "POST" {
		var input struct{}
		if err := decode(w, r, &input, 1024); err != nil {
			problem(w, 400, err.Error())
			return
		}
		if scenarios == nil {
			scenarios = (assessment.DefensiveScenarios{}).Generate(out)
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
		}
	}
	reply(w, 200, map[string]any{"output": out, "scenarios": scenarios, "scenarios_generated": scenarios != nil})
}
