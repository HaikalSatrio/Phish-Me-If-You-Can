package webui

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/captions"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scenario"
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

// withRequestsUsed records requests spent outside the search session, so the
// budget a later Deep Search sees stays honest. It copies the session rather
// than changing the parent snapshot the case was read from.
func withRequestsUsed(c domain.Case, n int) domain.Case {
	if n <= 0 || c.Search == nil {
		return c
	}
	session := *c.Search
	session.RequestsUsed += n
	c.Search = &session
	return c
}

// curatorConfig is the model a Deep Search reads collected pages and posts
// with: the Curator when it is enabled, else the Narrator, which also writes
// the report narratives. A slower narrator is a safe fallback; a small model
// can curate because every proposal is checked against the source text.
func (s *Server) curatorConfig() scenario.Config {
	if s.options.Curator.Enabled() {
		return s.options.Curator
	}
	return s.options.Narrator
}

// captionTopicsFor is the up-to-max details from the confirmed seeds'
// caption and curation facts, the ones seen in the most sources first.
func captionTopicsFor(c domain.Case, seeds []string, max int) []string {
	chosen := map[string]bool{}
	for _, id := range seeds {
		chosen[id] = true
	}
	var facts []domain.CaptionFact
	for _, f := range c.CaptionFacts {
		if chosen[f.CandidateID] {
			facts = append(facts, f)
		}
	}
	return captions.Topics(facts, max)
}

// curatePages runs the curation pass over the confirmed candidates' collected
// page text, snippets and descriptions. It runs inside a Deep Search, so the
// details it reads can become follow-up search topics before the search ends,
// and it runs again in launch to read the pages the follow-up search found. It
// reads only evidence no earlier pass covered.
func (s *Server) curatePages(ctx context.Context, job *Job, c *domain.Case, seeds []string) {
	s.setStage(job, "curating what the collected pages reveal")
	subject := c.Target.Name
	if c.Search != nil && c.Search.Name != "" {
		subject = c.Search.Name
	}
	facts, runs := captions.Curate(ctx, s.curatorConfig(), subject, *c, seeds)
	if len(runs) == 0 {
		return
	}
	c.CaptionFacts = captions.Merge(c.CaptionFacts, facts)
	c.CaptionReads = append(c.CaptionReads, runs...)
	for _, r := range runs {
		fmt.Printf("Curation %s: %d sources, %d read, %d details, %s, %.1fs%s\n", r.CandidateID, r.Posts, r.Read, r.Facts, r.Status, float64(r.DurationMS)/1000, noteSuffix(r.Note))
	}
}

// readCaptions reads the posts of the confirmed seeds: places and tagged
// accounts from the platforms' own fields, and the captions the local model
// has not read before. Every detail is kept in the snapshot, useful or not. It
// returns the useful details worth searching the web for next to the name, and
// a fuller name the owner stated for themselves in a caption, if one extends
// the search name.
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
	for _, cand := range c.Candidates {
		if !chosen[cand.ID] || cand.Decision != "CONFIRM" {
			continue
		}
		posts := captions.Posts(*c, cand.ID)
		if len(posts) == 0 {
			continue
		}
		facts := captions.FromTags(posts)
		readCtx, cancel := context.WithTimeout(ctx, captionDeadline)
		modelFacts, run := captions.Read(readCtx, s.curatorConfig(), subject, cand.ID, captions.Unread(*c, posts))
		cancel()
		facts = append(facts, modelFacts...)
		// A caption that literally states the owner's own name is a stronger
		// source than the model's person facts, which do not always label the
		// owner themself. Read it from the caption text, not the model answer.
		if stated, ok := captions.SelfStatedFact(posts, subject); ok {
			facts = append(facts, stated)
		}
		c.CaptionFacts = captions.Merge(c.CaptionFacts, facts)
		c.CaptionReads = append(c.CaptionReads, run)
		fmt.Printf("Captions %s: %d posts, %d captions read, %d details, %s, %.1fs%s\n", cand.ID, run.Posts, run.Read, len(facts), run.Status, float64(run.DurationMS)/1000, noteSuffix(run.Note))
	}
	for _, f := range c.CaptionFacts {
		if chosen[f.CandidateID] {
			read = append(read, f)
		}
	}
	return captions.Topics(read, postTopics), captions.OwnerName(read, subject)
}

func noteSuffix(note string) string {
	if note == "" {
		return ""
	}
	return " · " + note
}

// maxTaggedProfiles bounds how many tagged people's own pages one Deep Search
// reads. Each read costs about one request and only labels someone the posts
// already named, so a few is enough.
const maxTaggedProfiles = 3

// lettersOnly reduces a name or an @handle to lowercase letters and digits, so
// "Rudy" and "hieronimusrudy" can be compared without punctuation.
func lettersOnly(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// applyTaggedName rewrites the facts about one tagged person to the name their
// own page states, keeping the @handle beside it so the caption's tag is still
// visible: "Rudy Hieronimus (@hieronimusrudy)". A caption that names the same
// person by first name ("rudy") is folded into that one value too, so the
// report does not list the same person twice.
func applyTaggedName(facts []domain.CaptionFact, chosen map[string]bool, handle, name string) []domain.CaptionFact {
	display := strings.TrimSpace(name) + " (@" + handle + ")"
	want := lettersOnly(handle)
	var words []string
	for _, w := range strings.Fields(name) {
		if len(lettersOnly(w)) >= 3 {
			words = append(words, lettersOnly(w))
		}
	}
	out := append([]domain.CaptionFact(nil), facts...)
	for i := range out {
		f := &out[i]
		if !chosen[f.CandidateID] || f.Kind != domain.CaptionPerson {
			continue
		}
		v := strings.TrimSpace(f.Value)
		if strings.HasPrefix(v, "@") {
			// A caption that lists several accounts names several people;
			// only the bare tag of this one person is rewritten.
			if strings.ContainsAny(v, " \t") || lettersOnly(strings.TrimPrefix(v, "@")) != want {
				continue
			}
			f.Value = display
			continue
		}
		lv := lettersOnly(v)
		if len(lv) < 3 {
			continue
		}
		for _, w := range words {
			if w == lv {
				f.Value = display
				break
			}
		}
	}
	return out
}

// readTaggedProfiles reads the public page of people the captions tag, so a
// partner or a friend is labelled with the name their own page states instead
// of only the @handle a caption happens to know. The posts already named the
// person; the page only supplies that name. It returns the requests it used.
func (s *Server) readTaggedProfiles(ctx context.Context, client collector.Collector, c *domain.Case, seeds []string, budget int) int {
	// Keep enough budget for the follow-up search that runs after this.
	allowed := budget - 4
	if allowed > maxTaggedProfiles {
		allowed = maxTaggedProfiles
	}
	if client == nil || allowed < 1 {
		return 0
	}
	chosen := map[string]bool{}
	for _, id := range seeds {
		chosen[id] = true
	}
	own := map[string]bool{}
	for _, cand := range c.Candidates {
		if cand.Decision != "CONFIRM" {
			continue
		}
		if u := strings.TrimPrefix(strings.TrimSpace(cand.Username), "@"); u != "" {
			own[strings.ToLower(u)] = true
		}
		if platform, user, ok := collector.AccountRoute(cand.ProfileURL); ok && platform == "instagram" {
			own[strings.ToLower(user)] = true
		}
	}
	var wanted []string
	seen := map[string]bool{}
	for _, f := range c.CaptionFacts {
		if !chosen[f.CandidateID] || !f.Useful || f.Kind != domain.CaptionPerson || domain.SelfRelation(f.Relation) {
			continue
		}
		// Only someone the posts call a partner, family, friend or colleague
		// is worth opening a page for; a bare tag may be a stranger.
		if domain.RelationClass(f.Relation) == "" {
			continue
		}
		v := strings.TrimSpace(f.Value)
		if !strings.HasPrefix(v, "@") || strings.ContainsAny(v, " \t") {
			continue
		}
		h := strings.TrimPrefix(v, "@")
		key := strings.ToLower(h)
		if len(lettersOnly(h)) < 3 || own[key] || seen[key] {
			continue
		}
		seen[key] = true
		wanted = append(wanted, h)
	}
	used := 0
	for _, handle := range wanted {
		if used >= allowed || ctx.Err() != nil {
			break
		}
		raw := "https://www.instagram.com/" + url.PathEscape(handle) + "/"
		part := client.Collect(ctx, collector.Query{URL: raw, Limit: 1, Budget: 1})
		used += part.Requests
		if part.Status == "BLOCKED" {
			break
		}
		if len(part.Profiles) == 0 {
			continue
		}
		p := part.Profiles[0]
		name := strings.TrimSpace(p.Name)
		// Only the page of this same handle labels this person; a login wall
		// or a redirect says nothing about who they are.
		if name == "" || strings.EqualFold(name, handle) || p.Login != "" && !strings.EqualFold(p.Login, handle) {
			continue
		}
		c.CaptionFacts = applyTaggedName(c.CaptionFacts, chosen, handle, name)
	}
	return used
}

// deepenFromPosts runs the second half of a Deep Search from confirmed social
// profiles: it reads the posts collected by the first half, then searches
// the web for the name next to the places, events, people and groups they
// reveal, on what is left of the request budget. Its results join the same
// snapshot. It returns the case and a note when the follow-up could not run.
func (s *Server) deepenFromPosts(ctx context.Context, client collector.Collector, job *Job, in search.Input, config search.Config, audit Audit, c, found domain.Case, merge *MergeSummary) (domain.Case, string) {
	s.setStage(job, "reading what the social posts reveal")
	_, owner := s.readCaptions(ctx, &c, audit.Seeds)
	// Curate the collected page text before the follow-up search, so a boss,
	// a close friend or a plan read from a page can become a search topic.
	s.curatePages(ctx, job, &c, audit.Seeds)
	left := config.RequestBudget
	if found.Search != nil {
		left -= found.Search.RequestsUsed
	}
	// A partner or a friend is often named only by an @handle in a caption.
	// Their own public page carries the name a scammer would use, so read it
	// before deciding what to search next.
	s.setStage(job, "reading the pages of people your posts tag")
	used := s.readTaggedProfiles(ctx, client, &c, audit.Seeds, left)
	left -= used
	c = withRequestsUsed(c, used)
	topics := captionTopicsFor(c, audit.Seeds, postTopics)
	if len(topics) == 0 || ctx.Err() != nil {
		return c, ""
	}
	if left < 4 {
		return c, "The posts were read, but no request budget was left to search the web for what they reveal. Run Deep Search again."
	}
	follow := config
	follow.RequestBudget = left
	name := in.Name
	names := []string{}
	stage := fmt.Sprintf("searching the web for %s", strings.Join(topics, ", "))
	if owner != "" {
		// The owner's own posts state a fuller name than the clue this search
		// started from. Adopt it as the subject's name, so the report, the
		// narrator and later Deep Searches use it instead of the short clue,
		// and make it the primary name of the follow-up search.
		if captions.ExtendsName(owner, c.Target.Name) {
			c.Target.Name = owner
		}
		if name == "" || captions.ExtendsName(owner, name) {
			if name != "" && !strings.EqualFold(name, owner) {
				names = append(names, name)
			}
			name = owner
		} else if !strings.EqualFold(name, owner) {
			names = append(names, owner)
		}
		stage = fmt.Sprintf("searching the web for %s with %s", name, strings.Join(topics, ", "))
	}
	s.setStage(job, stage)
	more, err := search.Run(ctx, client, search.Input{Provider: in.Provider, Name: name, Focused: true, Topics: topics, Names: names}, follow, nil)
	if err != nil {
		return c, "The posts were read, but the web search for what they reveal did not run: " + err.Error()
	}
	merged, summary, err := mergeDeeper(c, more, audit.Parent, time.Now())
	if err != nil {
		return c, "The posts were read, but the web search for what they reveal could not be added: " + err.Error()
	}
	if owner != "" && merged.Search != nil && !strings.Contains(merged.Search.Scope, owner) {
		// Keep the discovery with the snapshot, so the report and later
		// searches can explain where the fuller name came from.
		merged.Search.Scope = strings.TrimSpace(merged.Search.Scope) + " The subject's own posts state the fuller name " + owner + "."
	}
	merge.NewCandidates += summary.NewCandidates
	merge.NewEvidence += summary.NewEvidence
	return merged, ""
}
