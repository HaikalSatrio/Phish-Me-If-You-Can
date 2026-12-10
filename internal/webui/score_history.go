package webui

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scoring"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

type savedPES struct {
	Policy     string   `json:"policy_version"`
	PolicyHash string   `json:"policy_sha256"`
	Engine     string   `json:"engine_version"`
	Formula    string   `json:"formula"`
	InputHash  string   `json:"input_sha256"`
	Score      *float64 `json:"score"`
	Delta      *float64 `json:"delta_from_parent,omitempty"`
}

func (p savedPES) sameVersion(r domain.Report) bool {
	return p.Policy == r.PolicyVersion && p.Engine == r.EngineVersion && p.PolicyHash == r.PolicySHA256
}

func (s *Server) readSavedPES(id string) (savedPES, error) {
	var p savedPES
	if !caseID.MatchString(id) {
		return p, os.ErrNotExist
	}
	err := storage.Read(filepath.Join(s.options.DataDir, id+".pes.json"), &p)
	return p, err
}

func (s *Server) writeScoredSnapshot(id string, c domain.Case, parent string) error {
	r, err := scoring.Calculate(c, s.policy)
	if err != nil {
		return err
	}
	record := savedPES{Policy: r.PolicyVersion, PolicyHash: r.PolicySHA256, Formula: s.policy.Formula, Engine: r.EngineVersion, InputHash: r.InputSHA256, Score: r.PES}
	if r.PES != nil && parent != "" {
		previous, err := s.readSavedPES(parent)
		if err == nil && previous.Score != nil && previous.sameVersion(r) {
			delta := *r.PES - *previous.Score
			record.Delta = &delta
		}
	}
	path := filepath.Join(s.options.DataDir, id+".pes.json")
	if err := storage.WriteNew(path, record); err != nil {
		return err
	}
	if err := storage.WriteNew(filepath.Join(s.options.DataDir, id+".json"), c); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

func (s *Server) scoreHistory(id string, r domain.Report) string {
	if id == "demo" {
		return ""
	}
	p, err := s.readSavedPES(id)
	if os.IsNotExist(err) {
		return fmt.Sprintf("Recalculated with %s. The original score and version were not recorded.", r.PolicyVersion)
	}
	if err != nil || p.InputHash != r.InputSHA256 {
		return fmt.Sprintf("Recalculated with %s. The saved assessment could not be verified.", r.PolicyVersion)
	}
	if !p.sameVersion(r) {
		saved := "no score"
		if p.Score != nil {
			scale := 100
			if p.Formula == domain.FormulaPES10Draft {
				scale = 10
			}
			saved = fmt.Sprintf("%g/%d", *p.Score, scale)
		}
		return fmt.Sprintf("Recalculated with %s (engine %s). At save time: %s under %s (engine %s).", r.PolicyVersion, r.EngineVersion, saved, p.Policy, p.Engine)
	}
	if p.Delta != nil && p.Score != nil && r.PES != nil && *p.Score == *r.PES {
		return fmt.Sprintf("%s · %+.2f points since the preceding snapshot.", p.Policy, *p.Delta)
	}
	return fmt.Sprintf("Scored with %s.", p.Policy)
}
