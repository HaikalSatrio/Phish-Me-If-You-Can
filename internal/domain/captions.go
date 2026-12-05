package domain

import "strings"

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

// Caption fact kinds: what a detail in a post says about the account owner.
const (
	CaptionPlace        = "place"
	CaptionPerson       = "person"
	CaptionEvent        = "event"
	CaptionOrganization = "organization"
	CaptionSchool       = "school"
	CaptionWorkplace    = "workplace"
	CaptionHobby        = "hobby"
	CaptionPlan         = "plan"
)

// CaptionKinds lists every caption fact kind.
var CaptionKinds = []string{CaptionPlace, CaptionPerson, CaptionEvent, CaptionOrganization, CaptionSchool, CaptionWorkplace, CaptionHobby, CaptionPlan}

// Caption fact sources: the place Instagram attached to the post, an account
// tagged in its photo, or a local model reading the caption.
const (
	CaptionFromLocationTag = "location_tag"
	CaptionFromTag         = "tagged_account"
	CaptionFromModel       = "model"
	// CaptionFromSelfStated is a name the owner states for themself in the
	// caption text, read without the model.
	CaptionFromSelfStated = "self_stated"
)

// CaptionFact is one detail of the account owner's life read from one of
// their own Instagram posts: a place they went, a person close to them, an
// event, a group, a school or workplace, a hobby or a plan. Quote is the
// exact text it was read from. Useful says whether a scammer could name it
// to sound like someone who knows them; Use says how. Facts that are not
// useful are kept too, so a later reading can reconsider them.
type CaptionFact struct {
	ID          string `json:"id"`
	CandidateID string `json:"candidate_id"`
	EvidenceID  string `json:"evidence_id"`
	PostURL     string `json:"post_url"`
	PublishedAt string `json:"published_at,omitempty"`
	Kind        string `json:"kind"`
	Value       string `json:"value"`
	Relation    string `json:"relation,omitempty"`
	Quote       string `json:"quote"`
	Useful      bool   `json:"useful"`
	Use         string `json:"use,omitempty"`
	Source      string `json:"source"`
}

// CaptionRead records one reading of an account's posts: how many posts
// there were, how many captions the model read, and how it went.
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
	// ReadPosts are the addresses of the posts whose captions the model
	// read, so a later Deep Search reads only the new ones.
	ReadPosts []string `json:"read_posts,omitempty"`
}
