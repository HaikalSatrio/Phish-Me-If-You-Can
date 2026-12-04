package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/enrich"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/extract"
)

func importClaimCase(t *testing.T, s *Server) View {
	t.Helper()
	c := domain.Case{SchemaVersion: "1", Target: domain.Target{ID: "test", Name: "Ayu Lestari"}, Candidates: []domain.Candidate{{ID: "ayu", Decision: "PENDING"}}, Evidence: []domain.Evidence{{ID: "doc", CandidateID: "ayu", Type: "page_text", Value: "Ayu Lestari works as Engineer at Orbit Labs.", Status: "OBSERVED", Sources: []domain.Source{{URL: "https://example.org/ayu", ObservedAt: "2026-10-24T00:00:00Z", Collector: "fixture"}}}}}
	c, err := enrich.Run(context.Background(), c, extract.Config{})
	if err != nil || len(c.Relations) == 0 {
		t.Fatalf("fixture produced no claim: %v", err)
	}
	c.Relations[0].Method = "ollama/" + extract.RelationVersion
	enrich.Reproject(&c)
	w := request(s, "POST", "/api/import", c, true)
	var v View
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatalf("import: %s", w.Body.String())
	}
	return v
}

func reviewClaim(t *testing.T, s *Server, caseID, relationID, decision string) View {
	t.Helper()
	body := map[string]any{"decisions": []map[string]string{{"relation_id": relationID, "decision": decision}}, "reason": "Checked the quote"}
	w := request(s, "POST", "/api/cases/"+caseID+"/relations", body, true)
	var v View
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatalf("%s claim: %d %s", decision, w.Code, w.Body.String())
	}
	return v
}

func TestClaimReviewSavesNewSnapshotAndCanBeUndone(t *testing.T) {
	s := newTestServer(t)
	imported := importClaimCase(t, s)
	claim := imported.Cards[0].Claims[0]
	if claim.Review != "PENDING" {
		t.Fatalf("claim starts reviewed: %+v", claim)
	}
	body := map[string]any{"decisions": []map[string]string{{"relation_id": claim.RelationID, "decision": "ACCEPT"}}, "reason": "Checked the quote"}
	if w := request(s, "POST", "/api/cases/"+imported.ID+"/relations", body, false); w.Code != 403 {
		t.Fatalf("claim review without token: %d", w.Code)
	}

	accepted := reviewClaim(t, s, imported.ID, claim.RelationID, "ACCEPT")
	if accepted.ID == imported.ID || accepted.Cards[0].Claims[0].Review != "ACCEPT" || accepted.Snapshot.Candidates[0].Role != "Engineer" {
		t.Fatalf("accepted claim not saved or projected: %+v", accepted.Cards[0])
	}
	parent, err := s.read(imported.ID)
	if err != nil || domain.RelationDecision(parent.Relations[0]) != "PENDING" {
		t.Fatal("parent snapshot was modified")
	}
	audit, err := os.ReadFile(filepath.Join(s.options.DataDir, accepted.ID+".audit.json"))
	if err != nil || !bytes.Contains(audit, []byte(`"action": "review-relations"`)) || !bytes.Contains(audit, []byte(`"parent": "`+imported.ID+`"`)) {
		t.Fatalf("audit: %s, %v", audit, err)
	}

	rejected := reviewClaim(t, s, accepted.ID, claim.RelationID, "REJECT")
	card := rejected.Cards[0]
	if len(card.Claims) != 0 || len(card.RejectedClaims) != 1 || card.RejectedClaims[0].Review != "REJECT" || rejected.Snapshot.Candidates[0].Role != "" {
		t.Fatalf("rejected claim not set aside: %+v", card)
	}
	restored := reviewClaim(t, s, rejected.ID, claim.RelationID, "PENDING")
	if len(restored.Cards[0].Claims) != 1 || len(restored.Cards[0].RejectedClaims) != 0 {
		t.Fatalf("rejected claim could not be reopened: %+v", restored.Cards[0])
	}

	if w := request(s, "POST", "/api/cases/"+restored.ID+"/relations", map[string]any{"decisions": []map[string]string{{"relation_id": claim.RelationID, "decision": "PENDING"}}, "reason": "no change"}, true); w.Code != 422 {
		t.Fatalf("unchanged decision saved: %d", w.Code)
	}
	if w := request(s, "POST", "/api/cases/"+restored.ID+"/relations", map[string]any{"decisions": []map[string]string{{"relation_id": "missing", "decision": "ACCEPT"}}, "reason": "x"}, true); w.Code != 422 {
		t.Fatalf("unknown claim accepted: %d", w.Code)
	}
	if w := request(s, "POST", "/api/cases/"+restored.ID+"/relations", map[string]any{"decisions": []any{}, "reason": "x", "extra": true}, true); w.Code != 400 {
		t.Fatalf("unknown field accepted: %d", w.Code)
	}
}
