package domain

type Target struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Candidate struct {
	EducationClaims     []SummaryClaim `json:"education_claims,omitempty"`
	DiscoveryBasis      string         `json:"discovery_basis,omitempty"`
	LinkedFrom          string         `json:"linked_from,omitempty"`
	RoleClaims          []SummaryClaim `json:"role_claims,omitempty"`
	CompanyClaims       []SummaryClaim `json:"company_claims,omitempty"`
	Label               string         `json:"label,omitempty"`
	RequiresReview      bool           `json:"requires_review,omitempty"`
	ProfileURL          string         `json:"profile_url,omitempty"`
	Username            string         `json:"username,omitempty"`
	DisplayName         string         `json:"display_name,omitempty"`
	Company             string         `json:"company,omitempty"`
	CompanyStatus       string         `json:"company_status,omitempty"`
	CompanyInferred     bool           `json:"company_inferred,omitempty"`
	CompanyTemporal     string         `json:"company_temporal,omitempty"`
	CompanyRelationIDs  []string       `json:"company_relation_ids,omitempty"`
	CompanyAmbiguous    bool           `json:"company_ambiguous,omitempty"`
	CompanyAlternatives []string       `json:"company_alternatives,omitempty"`
	Role                string         `json:"role,omitempty"`
	RoleInferred        bool           `json:"role_inferred,omitempty"`
	RoleTemporal        string         `json:"role_temporal,omitempty"`
	RoleRelationIDs     []string       `json:"role_relation_ids,omitempty"`
	RoleAlternatives    []string       `json:"role_alternatives,omitempty"`
	Location            string         `json:"location,omitempty"`
	ID                  string         `json:"id"`
	Matches             []string       `json:"matches"`
	Contradictions      []string       `json:"contradictions"`
	Missing             []string       `json:"missing"`
	Confidence          float64        `json:"confidence"`
	Decision            string         `json:"decision"`
}

type SummaryClaim struct {
	Value       string   `json:"value"`
	Kind        string   `json:"kind"`
	Temporal    string   `json:"temporal"`
	RelationIDs []string `json:"relation_ids"`
}

type Source struct {
	RequestURL     string `json:"request_url,omitempty"`
	ResponseSHA256 string `json:"response_sha256,omitempty"`
	Rule           string `json:"rule,omitempty"`
	URL            string `json:"url"`
	ObservedAt     string `json:"observed_at"`
	Collector      string `json:"collector"`
}

type InferenceAlternative struct {
	Value      string  `json:"value"`
	Rule       string  `json:"rule"`
	Confidence float64 `json:"confidence"`
}

type Evidence struct {
	SupersededBy          string                 `json:"superseded_by,omitempty"`
	ID                    string                 `json:"id"`
	CandidateID           string                 `json:"candidate_id"`
	Type                  string                 `json:"type"`
	Value                 string                 `json:"value"`
	Status                string                 `json:"status"`
	Confidence            float64                `json:"confidence"`
	Discoverability       float64                `json:"discoverability"`
	Sources               []Source               `json:"sources"`
	SupportingIDs         []string               `json:"supporting_ids,omitempty"`
	InferenceRule         string                 `json:"inference_rule,omitempty"`
	InferenceQuote        string                 `json:"inference_quote,omitempty"`
	InferenceQuoteType    string                 `json:"inference_quote_type,omitempty"`
	InferenceAlternatives []InferenceAlternative `json:"inference_alternatives,omitempty"`
	Aliases               []string               `json:"aliases,omitempty"`
}

type PersonRecord struct {
	Name        string   `json:"name"`
	JobTitles   []string `json:"job_titles,omitempty"`
	Employers   []string `json:"employers,omitempty"`
	Schools     []string `json:"schools,omitempty"`
	Memberships []string `json:"memberships,omitempty"`
	BirthPlaces []string `json:"birth_places,omitempty"`
}

type Coverage struct {
	Source string `json:"source"`
	Status string `json:"status"`
}

type Case struct {
	SocialPosts     []SocialPost     `json:"social_posts,omitempty"`
	NameClaims      []NameClaim      `json:"name_claims,omitempty"`
	IdentityReviews []IdentityReview `json:"identity_reviews,omitempty"`
	Relations       []Relation       `json:"relations,omitempty"`
	FactReviews     []FactReview     `json:"fact_reviews,omitempty"`
	// CaptionFacts are the details read from the subject's own Instagram
	// posts; CaptionReads record each reading.
	CaptionFacts  []CaptionFact       `json:"caption_facts,omitempty"`
	CaptionReads  []CaptionRead       `json:"caption_reads,omitempty"`
	Extraction    []ExtractionRun     `json:"extraction,omitempty"`
	Receipts      []CollectionReceipt `json:"receipts,omitempty"`
	Search        *SearchSession      `json:"search,omitempty"`
	SchemaVersion string              `json:"schema_version"`
	Target        Target              `json:"target"`
	Candidates    []Candidate         `json:"candidates"`
	Evidence      []Evidence          `json:"evidence"`
	Coverage      []Coverage          `json:"coverage"`
}

// NameClaim records an explicit public name relationship, not account ownership.
type NameClaim struct {
	ID          string `json:"id"`
	CandidateID string `json:"candidate_id"`
	Alias       string `json:"alias"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	EvidenceID  string `json:"evidence_id"`
	Quote       string `json:"quote"`
	Method      string `json:"method"`
	Status      string `json:"status"`
}

// Relation is an unverified statement about a subject, not an identity decision.
type Relation struct {
	SubjectEvidenceID string           `json:"subject_evidence_id,omitempty"`
	SubjectQuote      string           `json:"subject_quote,omitempty"`
	Reviews           []RelationReview `json:"reviews,omitempty"`
	ID                string           `json:"id"`
	CandidateID       string           `json:"candidate_id"`
	Subject           string           `json:"subject"`
	Kind              string           `json:"kind"`
	Organization      string           `json:"organization,omitempty"`
	Role              string           `json:"role,omitempty"`
	StartYear         int              `json:"start_year,omitempty"`
	EndYear           int              `json:"end_year,omitempty"`
	Temporal          string           `json:"temporal"`
	EvidenceID        string           `json:"evidence_id"`
	Quote             string           `json:"quote"`
	Method            string           `json:"method"`
	Status            string           `json:"status"`
}

type CandidateDecision struct {
	CandidateID string `json:"candidate_id"`
	Decision    string `json:"decision"`
}

type IdentityReview struct {
	At        string              `json:"at"`
	Reason    string              `json:"reason"`
	Decisions []CandidateDecision `json:"decisions"`
}

type RelationReview struct {
	Decision string `json:"decision"`
	At       string `json:"at"`
	Reason   string `json:"reason"`
}

func RelationDecision(r Relation) string {
	if len(r.Reviews) == 0 {
		return "PENDING"
	}
	return r.Reviews[len(r.Reviews)-1].Decision
}

type ExtractionRejection struct {
	Index    int      `json:"index"`
	Code     string   `json:"code"`
	Detail   string   `json:"detail"`
	Proposal Relation `json:"proposal"`
}

type ExtractionAdjustment struct {
	Index  int    `json:"index"`
	Field  string `json:"field"`
	From   string `json:"from"`
	To     string `json:"to"`
	Reason string `json:"reason"`
}

type ExtractionRun struct {
	Passages       []ExtractionPassage    `json:"passages,omitempty"`
	Adjustments    []ExtractionAdjustment `json:"adjustments,omitempty"`
	Rejections     []ExtractionRejection  `json:"rejections,omitempty"`
	PromptSHA256   string                 `json:"prompt_sha256,omitempty"`
	ModelDigest    string                 `json:"model_digest,omitempty"`
	RuntimeOptions map[string]int         `json:"runtime_options,omitempty"`
	ErrorCode      string                 `json:"error_code,omitempty"`
	RawResponse    string                 `json:"raw_response,omitempty"`
	CandidateID    string                 `json:"candidate_id"`
	Version        string                 `json:"version"`
	Mode           string                 `json:"mode"`
	Model          string                 `json:"model,omitempty"`
	Status         string                 `json:"status"`
	ObservedAt     string                 `json:"observed_at"`
	InputSHA256    string                 `json:"input_sha256"`
	OutputSHA256   string                 `json:"output_sha256,omitempty"`
	DurationMS     int64                  `json:"duration_ms"`
	Accepted       int                    `json:"accepted"`
	Rejected       int                    `json:"rejected"`
	Notes          []string               `json:"notes,omitempty"`
}

type ExtractionPassage struct {
	ID         string `json:"id"`
	EvidenceID string `json:"evidence_id"`
	Type       string `json:"type"`
	Text       string `json:"text"`
}

type CollectionReceipt struct {
	Platform       string `json:"platform"`
	URL            string `json:"url"`
	ObservedAt     string `json:"observed_at"`
	Status         string `json:"status"`
	Rule           string `json:"rule"`
	Reason         string `json:"reason"`
	ResponseSHA256 string `json:"response_sha256,omitempty"`
	Bytes          int    `json:"bytes,omitempty"`
}

type AccountClue struct {
	Platform string `json:"platform"`
	Username string `json:"username"`
}

type SearchSession struct {
	Email            string         `json:"email,omitempty"`
	Organizations    []string       `json:"organizations,omitempty"`
	DiscoverAccounts bool           `json:"discover_accounts,omitempty"`
	Access           []AccessEvent  `json:"access,omitempty"`
	Research         []ResearchStep `json:"research,omitempty"`
	Accounts         []AccountClue  `json:"accounts,omitempty"`
	Provider         string         `json:"provider,omitempty"`
	Platform         string         `json:"platform,omitempty"`
	URL              string         `json:"url,omitempty"`
	ID               string         `json:"id"`
	StartedAt        string         `json:"started_at"`
	UpdatedAt        string         `json:"updated_at"`
	Name             string         `json:"name"`
	Username         string         `json:"username,omitempty"`
	Company          string         `json:"company,omitempty"`
	Location         string         `json:"location,omitempty"`
	Attempts         int            `json:"attempts"`
	RequestsUsed     int            `json:"requests_used"`
	Status           string         `json:"status"`
	Scope            string         `json:"scope"`
	ConfigJSON       string         `json:"config_json"`
	Events           []SearchEvent  `json:"events"`
}

// Research steps describe retrieval choices, never verified identity links.
type ResearchStep struct {
	Action   string `json:"action"`
	FromURL  string `json:"from_url,omitempty"`
	URL      string `json:"url,omitempty"`
	Query    string `json:"query,omitempty"`
	Reason   string `json:"reason"`
	Status   string `json:"status"`
	Requests int    `json:"requests"`
}

type SearchEvent struct {
	At        string `json:"at"`
	Operation string `json:"operation"`
	Status    string `json:"status"`
	Detail    string `json:"detail"`
}

// Transport observations are separate from evidence coverage and identity confidence.
type AccessEvent struct {
	At         string `json:"at"`
	Host       string `json:"host"`
	Outcome    string `json:"outcome"`
	HTTPStatus int    `json:"http_status,omitempty"`
	Reason     string `json:"reason"`
	DurationMS int64  `json:"duration_ms"`
}

// FormulaPES10Draft selects the CVSS-style PES 1.0 draft (0.0-10.0 with a
// vector string). An empty formula is the experimental 0-100 weighted mean,
// kept so experimental_v1 and experimental_v2 results stay reproducible.
const FormulaPES10Draft = "pes-1.0-draft"

type Policy struct {
	Version string `json:"version"`
	// Formula names the scoring formula; see FormulaPES10Draft.
	Formula         string              `json:"formula,omitempty"`
	AcceptThreshold float64             `json:"accept_threshold"`
	ReviewThreshold float64             `json:"review_threshold"`
	MinimumCoverage float64             `json:"minimum_coverage"`
	Weights         map[string]float64  `json:"weights"`
	ContactTypes    []string            `json:"contact_types"`
	ContextTypes    []string            `json:"context_types"`
	Scenarios       map[string][]string `json:"scenarios"`
	// DerivedClues, when set, lets rule-derived clues from accepted identities
	// stand in for missing contact and context categories. Nil keeps scoring
	// on observed facts only.
	DerivedClues *DerivedCluePolicy `json:"derived_clues,omitempty"`
	// ConfirmedLinkConfidence, when positive, is the lowest candidate
	// confidence used for linkability once a reviewer confirms the identity.
	// Zero leaves linkability on the collector's confidence alone.
	ConfirmedLinkConfidence float64 `json:"confirmed_link_confidence,omitempty"`
	// CoverageExcludes lists source prefixes left out of the coverage gate,
	// such as reads of result pages a search already returned. They are
	// reported in Report.ExcludedCoverage instead.
	CoverageExcludes []string `json:"coverage_excludes,omitempty"`
	// Remediation, when set, asks for the cheapest facts to hide so that no
	// scenario keeps its support at or above the threshold.
	Remediation *RemediationPolicy `json:"remediation,omitempty"`
}

// RemediationPolicy prices hiding one fact by its category. A scenario is open
// while its support is at least ScenarioThreshold.
type RemediationPolicy struct {
	ScenarioThreshold float64            `json:"scenario_threshold"`
	DefaultCost       float64            `json:"default_cost"`
	Costs             map[string]float64 `json:"costs,omitempty"`
}

// DerivedCluePolicy names the clue scopes that may describe the subject and
// the policy category each clue kind counts as.
type DerivedCluePolicy struct {
	Scopes []string          `json:"scopes"`
	Kinds  map[string]string `json:"kinds"`
	// StaleAfterYears sets aside a category's dated clues, such as a 2015
	// competition, once they are older than this many years at collection
	// time: nobody would believably write as its organizers now. Categories
	// left out never go stale, because a school or a workplace keeps
	// classmates and colleagues who can still be impersonated.
	StaleAfterYears map[string]int `json:"stale_after_years,omitempty"`
	// CommonKnowledge sets aside a context clue that is already published
	// about the subject to everyone, such as the university on a public
	// figure's Wikipedia page: a scammer gains nothing by knowing it.
	// Contacts are never set aside this way, because a published number
	// still reaches the person.
	CommonKnowledge *CommonKnowledgePolicy `json:"common_knowledge,omitempty"`
}

// CommonKnowledgePolicy says how widely a detail must be published to be
// common knowledge: on at least Encyclopedia encyclopedia sites, or at least
// Press news sites, that name the subject. Zero turns a test off.
type CommonKnowledgePolicy struct {
	Encyclopedia int `json:"encyclopedia"`
	Press        int `json:"press"`
}

// Attributions splits a reported PES among the scored facts and, separately,
// among the accounts they belong to, by Shapley value. Each list sums to
// Total, the unrounded PES.
type Attributions struct {
	Method         string        `json:"method"`
	Samples        int           `json:"samples,omitempty"`
	AccountMethod  string        `json:"account_method"`
	AccountSamples int           `json:"account_samples,omitempty"`
	Total          float64       `json:"total"`
	Facts          []Attribution `json:"facts"`
	Accounts       []Attribution `json:"accounts"`
}

// Attribution is one player's Shapley value in PES points. Source is
// observed or derived for a fact, account for an account.
type Attribution struct {
	ID          string   `json:"id"`
	CandidateID string   `json:"candidate_id"`
	Category    string   `json:"category,omitempty"`
	Value       string   `json:"value,omitempty"`
	Source      string   `json:"source"`
	EvidenceIDs []string `json:"evidence_ids"`
	Shapley     float64  `json:"shapley"`
}

// HeldFact is a detail that was found but not scored, and why: not_mine, the
// subject said it is someone else's; needs_confirmation, a contact found away
// from the subject's own profile that they have not confirmed; stale, a dated
// detail too old to build a believable message on; common_knowledge, a detail
// published to everyone, so knowing it gives a scammer no edge.
type HeldFact struct {
	CandidateID string   `json:"candidate_id"`
	Category    string   `json:"category"`
	Value       string   `json:"value"`
	Quote       string   `json:"quote,omitempty"`
	Scope       string   `json:"scope,omitempty"`
	EvidenceIDs []string `json:"evidence_ids"`
	Reason      string   `json:"reason"`
	// Outlets are the encyclopedia and news sites that published a
	// common_knowledge detail.
	Outlets []string `json:"outlets,omitempty"`
}

// DerivedFact is a clue that counted toward a contact or context category.
type DerivedFact struct {
	CandidateID string   `json:"candidate_id"`
	Kind        string   `json:"kind"`
	Category    string   `json:"category"`
	Value       string   `json:"value"`
	Quote       string   `json:"quote"`
	Rule        string   `json:"rule"`
	Scope       string   `json:"scope"`
	EvidenceIDs []string `json:"evidence_ids"`
}

// Metric is one PES 1.0 base metric: its level code (such as D for a direct
// contact channel), the spec constant for that level, and the evidence and
// accounts that set it.
type Metric struct {
	Code         string   `json:"code"`
	Level        string   `json:"level"`
	Constant     float64  `json:"constant"`
	EvidenceIDs  []string `json:"evidence_ids"`
	CandidateIDs []string `json:"candidate_ids,omitempty"`
	Explanation  string   `json:"explanation"`
}

type Dimension struct {
	Value       float64  `json:"value"`
	EvidenceIDs []string `json:"evidence_ids"`
	Explanation string   `json:"explanation"`
}

// Scenario reports one pretext class: Met lists the prerequisite categories
// the accepted evidence covers and Missing the ones it does not.
type Scenario struct {
	ID          string   `json:"id"`
	Support     float64  `json:"support"`
	Met         []string `json:"met"`
	Missing     []string `json:"missing"`
	EvidenceIDs []string `json:"evidence_ids"`
}

type Report struct {
	SchemaVersion string   `json:"schema_version"`
	EngineVersion string   `json:"engine_version"`
	InputSHA256   string   `json:"input_sha256"`
	PolicySHA256  string   `json:"policy_sha256"`
	Target        Target   `json:"target"`
	PolicyVersion string   `json:"policy_version"`
	Status        string   `json:"status"`
	PES           *float64 `json:"pes"`
	// Vector, Severity and Metrics describe a PES 1.0 score, for example
	// PES:1.0-draft/CC:P/IL:S/PC:H/AL:O/SR:P, Medium. They are empty under
	// the experimental formula, which fills Dimensions instead.
	Vector   string            `json:"vector,omitempty"`
	Severity string            `json:"severity,omitempty"`
	Metrics  map[string]Metric `json:"metrics,omitempty"`
	// ScoredIDs are the observed evidence IDs the score counts, whatever the
	// formula. Derived facts are listed in DerivedFacts.
	ScoredIDs []string `json:"scored_ids,omitempty"`
	Coverage  float64  `json:"coverage"`
	// MinimumCoverage is the policy's coverage gate, so a reader can tell why
	// no PES was reported.
	MinimumCoverage float64 `json:"minimum_coverage"`
	// ExcludedCoverage counts the sources the policy keeps out of the gate.
	ExcludedCoverage *CoverageCount       `json:"excluded_coverage,omitempty"`
	Dimensions       map[string]Dimension `json:"dimensions"`
	IdentityStates   map[string]string    `json:"identity_states"`
	ExcludedIDs      []string             `json:"excluded_ids"`
	Scenarios        []Scenario           `json:"scenarios"`
	DerivedFacts     []DerivedFact        `json:"derived_facts,omitempty"`
	HeldFacts        []HeldFact           `json:"held_facts,omitempty"`
	// PublishedOn lists the encyclopedia and news sites with pages the
	// subject confirmed are about them, when there are enough under the
	// common-knowledge policy to put the subject in the public eye.
	PublishedOn  []string      `json:"published_on,omitempty"`
	Attributions *Attributions `json:"attributions,omitempty"`
	Remediation  *Remediation  `json:"remediation,omitempty"`
	Limitations  []string      `json:"limitations"`
}

// Remediation lists the cheapest minimal cuts: sets of fact categories whose
// facts, once hidden, leave every scenario below the threshold. PESAfter is a
// counterfactual score with coverage and identity decisions held fixed.
type Remediation struct {
	Threshold     float64             `json:"scenario_threshold"`
	Method        string              `json:"method"`
	OpenScenarios []string            `json:"open_scenarios"`
	PESBefore     float64             `json:"pes_before"`
	Options       []RemediationOption `json:"options"`
	// Targets are smaller first steps under PES 1.0: for each severity band
	// below the current score, the cheapest categories to hide so the score
	// falls into that band or lower, highest band first.
	Targets []RemediationTarget `json:"targets,omitempty"`
}

// RemediationTarget is the cheapest set of categories to hide so PES 1.0
// falls below Below, the floor of the band above Severity.
type RemediationTarget struct {
	Severity string            `json:"severity"`
	Below    float64           `json:"below"`
	Option   RemediationOption `json:"option"`
}

type RemediationOption struct {
	Categories []string `json:"categories"`
	Cost       float64  `json:"cost"`
	PESAfter   float64  `json:"pes_after"`
	// VectorAfter is the PES 1.0 vector after hiding the categories, so a
	// reader sees which metric the cut changes.
	VectorAfter string             `json:"vector_after,omitempty"`
	Support     map[string]float64 `json:"scenario_support_after"`
	Actions     []RemediationStep  `json:"actions"`
}

// RemediationStep is one fact to hide and what hiding it costs.
type RemediationStep struct {
	ID          string   `json:"id"`
	CandidateID string   `json:"candidate_id"`
	Category    string   `json:"category"`
	Value       string   `json:"value"`
	Source      string   `json:"source"`
	EvidenceIDs []string `json:"evidence_ids"`
	Cost        float64  `json:"cost"`
}

// CoverageCount is how many of a group of recorded sources completed.
type CoverageCount struct {
	Completed int `json:"completed"`
	Total     int `json:"total"`
}
