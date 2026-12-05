package webui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/captions"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/profile"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/search"
)

// captionDeadline bounds how long the local model reads captions in one
// Deep Search. What it has not read by then is read in the next one.
const captionDeadline = 4 * time.Minute

// postTopics is how many details from the posts the follow-up web search
// looks for next to the name.
const postTopics = 6

// setStage tells the operator which part of a long search is running.
func (s *Server) setStage(job *Job, stage string) {
	s.mu.Lock()
	job.Stage = stage
	s.mu.Unlock()
}

// readCaptions reads the posts of the confirmed Instagram profiles among the
// seeds: places and tagged accounts from Instagram's own fields, and the
// captions the local model has not read before. Every detail is kept in the
// snapshot, useful or not. It returns the useful details worth searching the
// web for next to the name, and a fuller name the owner stated for themselves
// in a caption, if one extends the search name.
func (s *Server) readCaptions(ctx context.Context, c *domain.Case, seeds []string) ([]string, string) {
	chosen := map[string]bool{}
	for _, id := range seeds {
		chosen[id] = true
	}
	subject := c.Target.Name
	if c.Search != nil && c.Search.Name != "" {
		subject = c.Search.Name
	}
	var read []domain.CaptionFact
	var allPosts []captions.Post
	for _, cand := range c.Candidates {
		platform, _, ok := profile.Account(cand.ProfileURL)
		if !chosen[cand.ID] || cand.Decision != "CONFIRM" || !ok || platform != "instagram" {
			continue
		}
		posts := captions.Posts(*c, cand.ID)
		allPosts = append(allPosts, posts...)
		facts := captions.FromTags(posts)
		readCtx, cancel := context.WithTimeout(ctx, captionDeadline)
		modelFacts, run := captions.Read(readCtx, s.options.Narrator, subject, cand.ID, captions.Unread(*c, posts))
		cancel()
		facts = append(facts, modelFacts...)
		c.CaptionFacts = captions.Merge(c.CaptionFacts, facts)
		c.CaptionReads = append(c.CaptionReads, run)
		fmt.Printf("Captions %s: %d posts, %d captions read, %d details, %s, %.1fs%s\n", cand.ID, run.Posts, run.Read, len(facts), run.Status, float64(run.DurationMS)/1000, noteSuffix(run.Note))
	}
	for _, f := range c.CaptionFacts {
		if chosen[f.CandidateID] {
			read = append(read, f)
		}
	}
	owner := captions.OwnerName(read, subject)
	// A caption that literally states the owner's name is a stronger source
	// than the caption model's person facts, which do not always label the
	// owner themself. Prefer the fullest name either way.
	if self := captions.SelfStatedName(allPosts, subject); len(strings.Fields(self)) > len(strings.Fields(owner)) {
		owner = self
	}
	return captions.Topics(read, postTopics), owner
}

func noteSuffix(note string) string {
	if note == "" {
		return ""
	}
	return " · " + note
}

// deepenFromPosts runs the second half of a Deep Search from an Instagram
// profile: it reads the posts collected by the first half, then searches
// the web for the name next to the places, events and groups they reveal,
// on what is left of the request budget. Its results join the same
// snapshot. It returns the case and a note when the follow-up could not run.
func (s *Server) deepenFromPosts(ctx context.Context, client collector.Collector, job *Job, in search.Input, config search.Config, audit Audit, c, found domain.Case, merge *MergeSummary) (domain.Case, string) {
	s.setStage(job, "reading what the Instagram posts reveal")
	topics, owner := s.readCaptions(ctx, &c, audit.Seeds)
	if len(topics) == 0 || ctx.Err() != nil {
		return c, ""
	}
	left := config.RequestBudget
	if found.Search != nil {
		left -= found.Search.RequestsUsed
	}
	if left < 4 {
		return c, "The posts were read, but no request budget was left to search the web for what they reveal. Run Deep Search again."
	}
	s.setStage(job, fmt.Sprintf("searching the web for %s", strings.Join(topics, ", ")))
	follow := config
	follow.RequestBudget = left
	names := []string{}
	if owner != "" {
		names = append(names, owner)
	}
	more, err := search.Run(ctx, client, search.Input{Provider: in.Provider, Name: in.Name, Focused: true, Topics: topics, Names: names}, follow, nil)
	if err != nil {
		return c, "The posts were read, but the web search for what they reveal did not run: " + err.Error()
	}
	merged, summary, err := mergeDeeper(c, more, audit.Parent, time.Now())
	if err != nil {
		return c, "The posts were read, but the web search for what they reveal could not be added: " + err.Error()
	}
	merge.NewCandidates += summary.NewCandidates
	merge.NewEvidence += summary.NewEvidence
	return merged, ""
}
