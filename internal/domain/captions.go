package domain

import (
	"regexp"
	"strings"
)

// SelfRelation reports whether a caption person fact's relation marks it as
// the account owner themself rather than someone close to them. A caption
// such as "I'm Haikal Satrio Dewandaru" names the owner, so it is identity
// material for widening the search, not a person close to them to show under
// "People close to you".
func SelfRelation(relation string) bool {
	switch strings.Join(strings.Fields(strings.ToLower(relation)), " ") {
	case "identity", "self", "himself", "herself", "themself", "themselves",
		"the owner", "owner", "account owner", "me", "myself",
		"dirinya", "diri sendiri", "pemilik akun", "pemilik":
		return true
	}
	return false
}

// Caption fact kinds: what a detail in a post or page says about the account
// owner.
const (
	CaptionPlace        = "place"
	CaptionPerson       = "person"
	CaptionEvent        = "event"
	CaptionOrganization = "organization"
	CaptionSchool       = "school"
	CaptionWorkplace    = "workplace"
	CaptionHobby        = "hobby"
	CaptionPlan         = "plan"
	CaptionRoutine      = "routine"
)

// CaptionKinds lists every caption fact kind.
var CaptionKinds = []string{CaptionPlace, CaptionPerson, CaptionEvent, CaptionOrganization, CaptionSchool, CaptionWorkplace, CaptionHobby, CaptionPlan, CaptionRoutine}

// Caption fact sources: the place Instagram attached to the post, an account
// tagged in its photo, or a local model reading the caption or a page.
const (
	CaptionFromLocationTag = "location_tag"
	CaptionFromTag         = "tagged_account"
	CaptionFromModel       = "model"
	// CaptionFromSelfStated is a name the owner states for themself in the
	// caption text, read without the model.
	CaptionFromSelfStated = "self_stated"
	// CaptionFromPageModel is a detail a local model read from a confirmed
	// candidate's collected page text, search snippet or description, after the
	// profile was confirmed. It is grounded the same way a caption fact is:
	// the value must appear in a quote that appears in the source text.
	CaptionFromPageModel = "page_model"
)

// CaptionFact is one detail of the account owner's life read from one of
// their own posts or collected pages: a place they went, a person close to
// them, an event, a group, a school or workplace, a hobby, a plan or a routine.
// Quote is the exact text it was read from. Useful says whether a scammer could
// name it to sound like someone who knows them; Use says how. Facts that are
// not useful are kept too, so a later reading can reconsider them.
type CaptionFact struct {
	ID          string `json:"id"`
	CandidateID string `json:"candidate_id"`
	EvidenceID  string `json:"evidence_id"`
	PostURL     string `json:"post_url"`
	// EvidenceType is the kind of evidence the fact was read from, such as
	// "instagram_post" or "page_text". It is empty for older facts, which all
	// came from Instagram posts.
	EvidenceType string `json:"evidence_type,omitempty"`
	PublishedAt  string `json:"published_at,omitempty"`
	Kind         string `json:"kind"`
	Value        string `json:"value"`
	Relation     string `json:"relation,omitempty"`
	Quote        string `json:"quote"`
	Useful       bool   `json:"useful"`
	Use          string `json:"use,omitempty"`
	Source       string `json:"source"`
}

// CaptionRead records one reading of an account's posts or collected pages:
// how many sources there were, how many the model read, and how it went.
type CaptionRead struct {
	CandidateID string `json:"candidate_id"`
	Model       string `json:"model,omitempty"`
	Status      string `json:"status"`
	Posts       int    `json:"posts"`
	Read        int    `json:"read"`
	Facts       int    `json:"facts"`
	DurationMS  int64  `json:"duration_ms"`
	At          string `json:"at"`
	Note        string `json:"note,omitempty"`
	// Source names what was read: "posts" for Instagram captions, "pages" for
	// the confirmed candidate's collected page text, snippets and descriptions.
	Source string `json:"source,omitempty"`
	// ReadPosts are the addresses of the posts whose captions the model
	// read, so a later Deep Search reads only the new ones.
	ReadPosts []string `json:"read_posts,omitempty"`
	// ReadEvidence are the IDs of the page-type evidence the model read, so a
	// later curation pass reads only new evidence.
	ReadEvidence []string `json:"read_evidence,omitempty"`
}

// Relation words are matched as whole words: "person" is a bare tag, not a
// "son".
var (
	professionalRelation = regexp.MustCompile(`(?i)\b(?:boss(?:es)?|managers?|supervisors?|employers?|colleagues?|co-?workers?|teammates?|team mates?|clients?|customers?|mentors?|coach(?:es)?|lecturers?|professors?|teachers?|atasan|rekan kerja|teman kerja|klien|dosen|pembimbing|manajer|recruiters?|interviewers?)\b`)
	personalRelation     = regexp.MustCompile(`(?i)\b(?:friends?|best ?friends?|sisters?|brothers?|siblings?|mothers?|moms?|fathers?|dads?|parents?|family|boyfriends?|girlfriends?|partners?|wives|wife|husbands?|cousins?|nieces?|nephews?|grandmothers?|grandfathers?|teman|sahabat|kakak|adik|ibu|ayah|ortu|keluarga|pacar|keponakan|sepupu|cucu|child(?:ren)?|sons?|daughters?|bab(?:y|ies)|anak|putra|putri|bayi)\b`)
)

// PersonRelationKind names the tie a caption states for someone close, so a
// report or a graph can group people by kind instead of printing whatever
// words the caption used: "bapak" and "father" are both family, "paksu" and
// "suami" are both a partner. It returns "" when the relation names no tie,
// such as a bare tag.
func PersonRelationKind(relation string) string {
	r := strings.ToLower(strings.Join(strings.Fields(relation), " "))
	if r == "" || SelfRelation(r) || bareTag.MatchString(r) {
		return ""
	}
	switch {
	case familyWords.MatchString(r):
		return "family"
	case partnerWords.MatchString(r):
		return "partner"
	case professionalRelation.MatchString(r):
		// "teman kerja" is a colleague, not a friend; read the more
		// specific tie first.
		return "colleague"
	case friendWords.MatchString(r):
		return "friend"
	}
	return "other"
}

var (
	familyWords  = regexp.MustCompile(`\b(?:family|keluarga|child(?:ren)?|sons?|daughters?|bab(?:y|ies)|anak|putra|putri|bayi|parents?|mothers?|fathers?|moms?|dads?|ibu|ayah|bapak|ortu|siblings?|brothers?|sisters?|kakak|adik|keponakan|sepupu|cucu|grandmothers?|grandfathers?|cousins?|nieces?|nephews?)\b`)
	partnerWords = regexp.MustCompile(`\b(?:partners?|spouses?|husbands?|wives|wife|boyfriends?|girlfriends?|suami|istri|pacar|paksu|hubby)\b`)
	friendWords  = regexp.MustCompile(`\b(?:friends?|best ?friends?|teman|sahabat|kawan)\b`)
	// bareTag is a relation field that names no tie at all: the person was
	// tagged or mentioned, and the caption says nothing more.
	bareTag = regexp.MustCompile(`^(?:person|people|relationship|tagged|tag|mention(?:ed)?|user|account|profile|someone|somebody|orang|seseorang)$`)
)

// RelationClass names whether a person fact's relation to the subject is
// professional or personal, so the scoring policy and the report can route it
// to the right scenario category. It returns "" for a relation that names
// neither, such as a bare tag.
func RelationClass(relation string) string {
	r := strings.ToLower(strings.Join(strings.Fields(relation), " "))
	if r == "" || SelfRelation(r) {
		return ""
	}
	if professionalRelation.MatchString(r) {
		return "professional"
	}
	if personalRelation.MatchString(r) {
		return "personal"
	}
	return ""
}
