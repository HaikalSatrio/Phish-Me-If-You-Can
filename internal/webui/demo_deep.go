package webui

import (
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

// demoDeepSearchFixture holds the prepared results of a Deep Search on the
// synthetic sample, so the whole demo story runs without a network.
const demoDeepSearchFixture = "demo-deep-search.json"

// replayDemoDeepSearch answers a Deep Search on the synthetic sample. It never
// starts a collector: it merges authored results from fixtures/ into a copy of
// the sample, for the confirmed seeds only, and records a finished job so the
// UI follows the same path as a real Deep Search.
func (s *Server) replayDemoDeepSearch(w http.ResponseWriter, input deepenRequest, c domain.Case, parent string) {
	ids := input.CandidateIDs
	if len(ids) == 0 {
		ids = []string{input.CandidateID}
	}
	decisions := map[string]string{}
	for _, cand := range c.Candidates {
		decisions[cand.ID] = cand.Decision
	}
	seeds := map[string]bool{}
	var seedIDs []string
	for _, id := range ids {
		decision, ok := decisions[id]
		if !ok {
			problem(w, 404, "Candidate not found in this snapshot.")
			return
		}
		if decision == "CONFIRM" && !seeds[id] {
			seeds[id] = true
			seedIDs = append(seedIDs, id)
		}
	}
	if len(seedIDs) == 0 {
		problem(w, 422, "Save this candidate as belonging to the subject before searching deeper.")
		return
	}
	var found domain.Case
	if err := storage.Read(filepath.Join(s.options.Root, "fixtures", demoDeepSearchFixture), &found); err != nil {
		problem(w, 500, "The sample Deep Search results are missing.")
		return
	}
	// Only what the prepared results say about a confirmed seed is added, as
	// a real Deep Search only reads the pages of the seeds it was given.
	kept := found.Evidence[:0:0]
	for _, e := range found.Evidence {
		if seeds[e.CandidateID] {
			kept = append(kept, e)
		}
	}
	found.Evidence = kept
	if found.Search != nil {
		// The case shows when the replay ran; the observations keep the time
		// the fixture was authored.
		found.Search.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	found, err := evidence.Normalize(found)
	if err != nil {
		problem(w, 500, "The sample Deep Search results are invalid: "+err.Error())
		return
	}
	merged, summary, err := mergeDeeper(c, found, parent, time.Now())
	if err != nil {
		problem(w, 500, err.Error())
		return
	}
	id, err := randomID(12)
	if err != nil {
		problem(w, 500, "Could not create a search ID.")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	audit := Audit{Action: "deepen", Parent: parent, Seeds: seedIDs, At: now, Authorization: input.Authorization,
		Scope: "Synthetic Deep Search replay of fixtures/" + demoDeepSearchFixture + "; no URL was fetched",
		Rules: "Offline sample replay; no network requests"}
	if err := s.save(id, merged, audit); err != nil {
		problem(w, 500, err.Error())
		return
	}
	job := &Job{ID: id, Status: "complete", StartedAt: now, CaseID: id, Merge: &summary,
		Note: "Sample results: this Deep Search replayed prepared synthetic results without using the network."}
	if summary.NewEvidence == 0 {
		job.Note = fmt.Sprintf("Sample results: the prepared Deep Search only has results for the GitHub account, so nothing was added for %d saved candidate(s).", len(seedIDs))
	}
	if err := storage.WriteNew(filepath.Join(s.options.DataDir, id+".job.json"), job); err != nil {
		job.Note += " Search status could not be persisted."
	}
	s.mu.Lock()
	s.jobs[id] = job
	s.mu.Unlock()
	reply(w, 202, *job)
}
