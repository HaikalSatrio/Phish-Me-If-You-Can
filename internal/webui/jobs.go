package webui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

func normalizeContextClue(raw string) (string, error) {
	v := strings.Join(strings.Fields(raw), " ")
	if len(v) > 150 || strings.IndexFunc(raw, func(r rune) bool { return unicode.IsControl(r) && r != '\t' }) >= 0 {
		return "", fmt.Errorf("Context clues must fit within 150 bytes on one line, without control characters.")
	}
	return v, nil
}

func (s *Server) savedJob(id string) (Job, error) {
	if !caseID.MatchString(id) {
		return Job{}, fmt.Errorf("invalid search id")
	}
	var audit Audit
	if err := storage.Read(filepath.Join(s.options.DataDir, id+".audit.json"), &audit); err != nil {
		return Job{}, err
	}
	if audit.Action != "search" && audit.Action != "deepen" {
		return Job{}, fmt.Errorf("not a search job")
	}
	var job Job
	err := storage.Read(filepath.Join(s.options.DataDir, id+".job.json"), &job)
	terminal := job.Status == "complete" || job.Status == "cancelled" || job.Status == "error"
	if err == nil && job.ID == id && terminal && (job.CaseID == "" || job.CaseID == id) && (job.Status != "complete" || job.CaseID == id) {
		if job.CaseID != "" {
			if _, err := s.read(id); err != nil {
				job.Status, job.CaseID, job.Error = "error", "", "The saved search result is unavailable or invalid."
			}
		}
		return job, nil
	}
	note := ""
	if err == nil || !os.IsNotExist(err) {
		note = "Search status metadata is invalid. "
	}
	job = Job{ID: id, StartedAt: audit.At}
	if _, err := s.read(id); err == nil {
		job.Status, job.CaseID = "complete", id
		job.Note = note + "Recovered a saved snapshot; check its collection status. The original job status is unavailable."
	} else {
		job.Status = "interrupted"
		job.Error = note + "The server stopped before a result was saved. Start a new search to continue."
	}
	return job, nil
}
