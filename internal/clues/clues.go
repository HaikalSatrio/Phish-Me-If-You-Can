// Package clues is the step between raw collection output and the exposure
// graph. Collectors keep titles, search snippets, page descriptions and page
// text as discovery metadata: they support source review but are not typed
// personal facts, so the graph and PES used to skip them entirely. Many
// exposure-relevant details live only there ("CTF Player @ PETIR", an event
// name in an Instagram caption, the account that published a post about the
// subject).
//
// Extract reads that metadata with deterministic rules and returns typed
// clues, each with the literal quote and evidence IDs it came from. Clues are
// readings of text, not verified facts: they never change identity decisions
// and never enter PES. A candidate's text is only read when it is bound to the
// subject, either by an operator confirmation or because its own short
// metadata mentions the subject's name.
package clues

import (
	"html"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/instagram"
	"golang.org/x/text/unicode/norm"
)

const Version = "clues-v1"

type Clue struct {
	CandidateID string   `json:"candidate_id"`
	Kind        string   `json:"kind"`
	Value       string   `json:"value"`
	Quote       string   `json:"quote"`
	Rule        string   `json:"rule"`
	EvidenceIDs []string `json:"evidence_ids"`
}

// Short metadata is about the page as a whole and is read for every rule.
var shortTypes = map[string]bool{
	"search_title": true, "search_snippet": true, "page_title": true,
	"page_description": true, "profile_description": true,
}

// Per-candidate caps keep one noisy page from flooding the map.
const (
	maxPerKind = 8
	quoteLimit = 200
)

var (
	segmentSplit = regexp.MustCompile(`\s+[|·•–—-]\s+|\s*\|\s*|\.\s+|\.{3}|…|!\s+|:\s+|\[|\]|\n`)
	// "Cyber Security Student at BINUS University", "CTF Player @ PETIR".
	roleAt = regexp.MustCompile(`^(.{2,60}?)\s+(?:at|di|@)\s+(.{2,80})$`)
	// "BINUS University", "Gadjah Mada University of ...", "UNIVERSITY OF X".
	orgSuffix = regexp.MustCompile(`(?:\b[A-Z][\w&.-]*\s+){0,3}\b(?i:university|institute|college|polytechnic|academy)\b(?:\s+(?i:of)(?:\s+[A-Z][\w&.-]*){1,4})?`)
	// "Universitas Indonesia", "School of Computer Science", "PT Bank X".
	orgPrefix = regexp.MustCompile(`\b(?i:universitas|institut|politeknik|sekolah tinggi|akademi|fakultas|faculty of|school of|department of|departemen|PT\.?|CV\.?)(?:\s+[A-Z][\w&.-]*){1,4}`)
	team      = regexp.MustCompile(`\b(?i:tim|team)\s+([A-Z][\w-]*(?:\s+(?:[Xx&]|[A-Z][\w-]*)){0,3})`)
	eventWord = regexp.MustCompile(`(?i)\b[\w-]*(?:fest|hackathon|ctf|seminar|webinar|workshop|conference|konferensi|summit|expo|olimpiade|olympiad|competition|kompetisi|lomba|championship|bootcamp|meetup)\b`)
	igHeader  = regexp.MustCompile(`^\s*[\d.,]+[KkMm]?\s+likes?,\s+[\d.,]+[KkMm]?\s+comments?\s+-\s+([A-Za-z0-9_][A-Za-z0-9_.]{0,29})\s+on\s+`)
	email     = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9._%+-]{0,63}@[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9-]{1,63})*\.[A-Za-z]{2,24}`)
	// Indonesian mobile numbers and explicit international numbers.
	phone    = regexp.MustCompile(`(?:\+62|\b62|\b0)\s?8[1-9](?:[\s.-]?\d){6,10}\b|\+[1-9](?:[\s.()-]?\d){7,14}\b`)
	whatsapp = regexp.MustCompile(`(?i)(?:wa\.me/|api\.whatsapp\.com/send\?phone=)\+?(\d{8,15})`)
)

// Words that make a short "X at Y" left side read like a role.
var roleWords = regexp.MustCompile(`(?i)\b(student|mahasiswa|engineer|developer|manager|lecturer|dosen|researcher|peneliti|analyst|intern|magang|staff|officer|director|direktur|founder|co-founder|ceo|cto|head|ketua|kepala|lead|member|anggota|player|designer|consultant|konsultan|teacher|guru|professor|assistant|asisten|specialist|coordinator|koordinator|volunteer|relawan|president|presiden|secretary|sekretaris|treasurer|bendahara|scientist|architect|administrator|admin|programmer|editor|writer|penulis|alumni|alumnus|graduate|lulusan)\b`)

// Capitalized function words and headline verbs end a name phrase:
// "PETIR Kembali Ukir Prestasi" is the team PETIR, "PT X Pada ..." is PT X.
var stopWords = map[string]bool{
	"pada": true, "di": true, "dan": true, "yang": true, "untuk": true, "dalam": true, "dari": true, "ke": true,
	"raih": true, "meraih": true, "kembali": true, "ukir": true, "juara": true, "semua": true, "ini": true, "itu": true,
	"selamat": true, "berhasil": true, "prestasi": true, "membanggakan": true, "peringkat": true, "tonton": true,
	"sekarang": true, "with": true, "the": true, "in": true, "at": true, "on": true, "for": true, "and": true,
	"by": true, "name": true, "member": true, "role": true, "wins": true, "won": true, "menang": true, "bersama": true,
}

func isStop(w string) bool { return stopWords[strings.ToLower(strings.Trim(w, ".,;:!?\"'()"))] }

// trimStops removes stop words from both ends and cuts the phrase at the first
// inner stop word.
func trimStops(phrase string) string {
	words := strings.Fields(phrase)
	for len(words) > 0 && isStop(words[0]) {
		words = words[1:]
	}
	for i, w := range words {
		if isStop(w) {
			words = words[:i]
			break
		}
	}
	out := strings.Join(words, " ")
	// An unclosed bracket starts a remark, not part of the name.
	if i := strings.Index(out, "("); i >= 0 && !strings.Contains(out[i:], ")") {
		out = out[:i]
	}
	return trimValue(out)
}

// A single-word organization or team must look like a name (PETIR, iFEST),
// not an ordinary capitalized word (Juara, Solid).
func nameLike(v string) bool {
	words := strings.Fields(v)
	if len(words) != 1 {
		return len(words) > 1
	}
	r := []rune(words[0])
	if len(r) < 2 {
		return false
	}
	upper := 0
	for _, c := range r {
		if unicode.IsUpper(c) {
			upper++
		}
	}
	return upper >= 2
}

var roleConnector = map[string]bool{"of": true, "for": true, "and": true, "&": true, "dan": true, "bidang": true}

// trimRole keeps a role up to its last role word and, after that, only an
// "of ..." style complement: "Deputy Project Manager Tonton sekarang" becomes
// "Deputy Project Manager"; "Head of Strategic Planning & Assurance" stays.
func trimRole(role string) string {
	words := strings.Fields(role)
	last := -1
	for i, w := range words {
		if roleWords.MatchString(w) {
			last = i
		}
	}
	if last < 0 {
		return ""
	}
	end := last + 1
	if end < len(words) && roleConnector[strings.ToLower(words[end])] {
		for end < len(words) && !isStop(words[end]) || end < len(words) && roleConnector[strings.ToLower(words[end])] {
			w := words[end]
			if !roleConnector[strings.ToLower(w)] && !hasUpper(w) {
				break
			}
			end++
		}
	}
	// Lead-ins such as "Beliau merupakan" or "Memiliki pengalaman sebagai".
	start := 0
	for i := 0; i < last; i++ {
		if roleLeadIn[strings.ToLower(words[i])] {
			start = i + 1
		}
	}
	words = words[start:end]
	// A sentence fragment ("Designer selama magang") is not a headline role.
	for _, w := range words {
		lw := strings.ToLower(w)
		if !hasUpper(w) && !roleConnector[lw] && !roleWords.MatchString(w) && !strings.ContainsAny(w, "/&-0123456789") {
			return ""
		}
	}
	return strings.Join(words, " ")
}

var roleLeadIn = map[string]bool{"sebagai": true, "merupakan": true, "adalah": true, "menjadi": true, "as": true, "is": true, "was": true, "jadi": true}

// orgStart accepts "BINUS University", "PETIR" or "iFEST", not a clause such
// as "bidang System Defense, dosen ..." or a bare legal form ("PT").
func orgStart(v string) bool {
	words := strings.Fields(v)
	if len(words) == 0 || len(words) > 8 || strings.Contains(v, ",") || legalForm[strings.ToLower(strings.Trim(v, "."))] {
		return false
	}
	r := []rune(words[0])
	return unicode.IsUpper(r[0]) || unicode.IsDigit(r[0]) || hasUpper(words[0])
}

var legalForm = map[string]bool{"pt": true, "cv": true, "tbk": true, "inc": true, "ltd": true, "llc": true}

var teamOrEvent = regexp.MustCompile(`(?i)\b(team|tim|player)\b`)

var schoolWord = regexp.MustCompile(`(?i)\b(universit|institut|college|politeknik|polytechnic|academy|akademi|sekolah|school of|fakultas|faculty)`)

// Role mailboxes describe an organization, not the person.
var genericMailbox = map[string]bool{
	"info": true, "admin": true, "contact": true, "kontak": true, "support": true, "help": true, "noreply": true,
	"no-reply": true, "humas": true, "marketing": true, "sales": true, "cs": true, "hello": true, "office": true,
	"webmaster": true, "privacy": true, "press": true, "media": true, "redaksi": true, "sekretariat": true,
}

type extractor struct {
	tokens []string
	out    []Clue
	index  map[string]int
	count  map[string]int
}

// Extract returns clues for every candidate bound to the subject. Output order
// is stable for identical input.
func Extract(c domain.Case) []Clue {
	name := c.Target.Name
	if c.Search != nil && c.Search.Name != "" {
		name = c.Search.Name
	}
	x := &extractor{tokens: nameTokens(collector.MatchName(name)), index: map[string]int{}, count: map[string]int{}}
	byCandidate := map[string][]domain.Evidence{}
	for _, e := range c.Evidence {
		if e.SupersededBy == "" && e.Status == "OBSERVED" && strings.TrimSpace(e.Value) != "" {
			byCandidate[e.CandidateID] = append(byCandidate[e.CandidateID], e)
		}
	}
	for _, cand := range c.Candidates {
		if cand.Decision == "REJECT" {
			continue
		}
		ev := byCandidate[cand.ID]
		if !x.bound(cand, ev) {
			continue
		}
		for _, e := range ev {
			text := clean(e.Value)
			switch {
			case shortTypes[e.Type]:
				x.headline(cand.ID, e.ID, text)
				x.tags(cand.ID, e.ID, text)
				x.contacts(cand.ID, e.ID, text, false)
			case e.Type == "page_text":
				x.contacts(cand.ID, e.ID, text, true)
			case e.Type == "page_links":
				for _, m := range whatsapp.FindAllStringSubmatch(e.Value, -1) {
					x.add(cand.ID, "phone", "+"+strings.TrimPrefix(m[1], "+"), m[0], "whatsapp-link", e.ID)
				}
			}
		}
	}
	x.out = dropLongerOrgs(x.out)
	sort.SliceStable(x.out, func(i, j int) bool {
		a, b := x.out[i], x.out[j]
		if a.CandidateID != b.CandidateID {
			return a.CandidateID < b.CandidateID
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return strings.ToLower(a.Value) < strings.ToLower(b.Value)
	})
	return x.out
}

func nameTokens(name string) []string {
	var out []string
	for _, w := range strings.Fields(fold(name)) {
		if len([]rune(w)) >= 3 {
			out = append(out, w)
		}
	}
	if len(out) == 0 {
		for _, w := range strings.Fields(fold(name)) {
			out = append(out, w)
		}
	}
	return out
}

// fold lowercases and reduces text to letters, digits and single spaces.
func fold(s string) string {
	s = strings.ToLower(norm.NFKC.String(s))
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ")
}

// mentions reports whether text names the subject: every token of a short
// name, or at least two tokens of a longer one.
func (x *extractor) mentions(text string) bool {
	if len(x.tokens) == 0 {
		return false
	}
	words := " " + fold(text) + " "
	hits := 0
	for _, t := range x.tokens {
		if strings.Contains(words, " "+t+" ") {
			hits++
		}
	}
	need := len(x.tokens)
	if need > 2 {
		need = 2
	}
	return hits >= need
}

func (x *extractor) bound(cand domain.Candidate, ev []domain.Evidence) bool {
	if cand.Decision == "CONFIRM" {
		return true
	}
	if x.mentions(cand.DisplayName) || x.mentions(cand.Label) {
		return true
	}
	for _, e := range ev {
		if shortTypes[e.Type] && x.mentions(e.Value) {
			return true
		}
	}
	return false
}

// clean folds styled Unicode (mathematical bold captions) to plain letters and
// drops symbols such as emoji so patterns see ordinary text.
func clean(s string) string {
	s = norm.NFKC.String(html.UnescapeString(s))
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.So, r) || unicode.Is(unicode.Cs, r) || r == '️' || r == '‍' {
			return ' '
		}
		return r
	}, s)
}

func trimValue(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.Trim(s, " .,;:!?\"'[]{}-–—|·")
	// Keep a closing bracket that ends an abbreviation: "Aquatic (IOAC)".
	for {
		before := s
		if strings.HasSuffix(s, ")") && strings.Count(s, "(") < strings.Count(s, ")") {
			s = strings.TrimSuffix(s, ")")
		}
		if strings.HasPrefix(s, "(") && strings.Count(s, ")") < strings.Count(s, "(") {
			s = strings.TrimPrefix(s, "(")
		}
		s = strings.Trim(s, " .,;:!?\"'[]{}-–—|·")
		if s == before {
			return s
		}
	}
}

func quote(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > quoteLimit {
		return string(r[:quoteLimit-1]) + "…"
	}
	return s
}

func (x *extractor) add(candidate, kind, value, q, rule, evidenceID string) {
	value = trimValue(value)
	if len([]rune(value)) < 2 || len([]rune(value)) > 90 {
		return
	}
	// The subject's own name is identity, already on the account node.
	if kind != "email" && kind != "phone" && kind != "mention" && x.mentions(value) {
		return
	}
	key := candidate + "\x00" + kind + "\x00" + fold(value)
	if i, ok := x.index[key]; ok {
		for _, id := range x.out[i].EvidenceIDs {
			if id == evidenceID {
				return
			}
		}
		x.out[i].EvidenceIDs = append(x.out[i].EvidenceIDs, evidenceID)
		return
	}
	ck := candidate + "\x00" + kind
	if x.count[ck] >= maxPerKind {
		return
	}
	x.count[ck]++
	x.index[key] = len(x.out)
	x.out = append(x.out, Clue{CandidateID: candidate, Kind: kind, Value: value, Quote: quote(q), Rule: rule, EvidenceIDs: []string{evidenceID}})
}

func orgKind(v string) string {
	if schoolWord.MatchString(v) {
		return "education"
	}
	return "organization_label"
}

func hasUpper(s string) bool {
	for _, r := range s {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// headline reads role, organization, team and event phrases from titles,
// snippets and descriptions.
func (x *extractor) headline(candidate, evidenceID, text string) {
	if m := igHeader.FindStringSubmatch(text); m != nil {
		x.add(candidate, "mention", strings.ToLower(m[1]), text, "instagram-publisher", evidenceID)
	}
	for _, raw := range segmentSplit.Split(text, -1) {
		seg := strings.TrimSpace(raw)
		if seg == "" {
			continue
		}
		// Short segments ("iFEST UAJY 2025") are quoted with their surroundings.
		q := seg
		if len([]rune(seg)) < 60 {
			if i := strings.Index(text, seg); i >= 0 {
				q = window(text, i, i+len(seg))
			}
		}
		if m := roleAt.FindStringSubmatch(seg); m != nil {
			left, right := trimValue(m[1]), trimValue(m[2])
			// "Mira Putri, Student at X" or "Mira Putri & Head of ...": drop the leading name.
			left = x.dropLeadingName(left)
			left, right = trimRole(left), trimStops(right)
			if left != "" && len(strings.Fields(left)) <= 8 && !x.mentions(left) && orgStart(right) && (nameLike(right) || orgSuffix.MatchString(right)) {
				x.add(candidate, "role", left, q, "headline-role-at", evidenceID)
				x.add(candidate, orgKind(right), right, q, "headline-role-at", evidenceID)
			}
		}
		for _, m := range orgSuffix.FindAllString(seg, -1) {
			x.addOrg(candidate, m, q, evidenceID)
		}
		for _, m := range orgPrefix.FindAllString(seg, -1) {
			x.addOrg(candidate, m, q, evidenceID)
		}
		for _, m := range team.FindAllStringSubmatch(seg, -1) {
			if v := trimStops(m[1]); nameLike(v) {
				x.add(candidate, "membership", v, q, "team-phrase", evidenceID)
			}
		}
		x.events(candidate, evidenceID, seg, q)
	}
}

// addOrg drops leading words that only describe the subject ("Cyber Security
// BINUS University" keeps "BINUS University" when the shorter form was read
// elsewhere; see dropLongerOrgs) and stop words.
func (x *extractor) addOrg(candidate, m, seg, evidenceID string) {
	words := strings.Fields(m)
	for len(words) > 0 && isStop(words[0]) {
		words = words[1:]
	}
	v := strings.Join(words, " ")
	if !orgSuffix.MatchString(v) {
		v = trimStops(v)
	}
	if len(strings.Fields(v)) >= 2 {
		x.add(candidate, orgKind(v), v, seg, "organization-pattern", evidenceID)
	}
}

// events widens an event keyword to the capitalized words and years around it:
// "iFEST UAJY 2025", "Lomba Cyber Security Nasional 2025".
func (x *extractor) events(candidate, evidenceID, seg, q string) {
	words := strings.Fields(seg)
	eventLike := func(w string) bool {
		w = strings.Trim(w, ".,;:!?\"'()")
		if w == "" {
			return false
		}
		r := []rune(w)
		return unicode.IsUpper(r[0]) || unicode.IsNumber(r[0]) || strings.ToUpper(w) == w && unicode.IsLetter(r[0]) || hasUpper(w) && unicode.IsLower(r[0])
	}
	for i, w := range words {
		if !eventWord.MatchString(w) {
			continue
		}
		start, end := i, i+1
		for start > 0 && i-start < 3 && eventLike(words[start-1]) && !isStop(words[start-1]) {
			start--
		}
		for end < len(words) && end-i < 4 && eventLike(words[end]) && !isStop(words[end]) {
			end++
		}
		phrase := trimStops(strings.Join(words[start:end], " "))
		// A bare keyword ("seminar") says nothing specific; "CTF Player" is a role.
		if len(strings.Fields(phrase)) < 2 || roleWords.MatchString(phrase) || teamOrEvent.MatchString(phrase) || strings.Contains(phrase, "@") {
			continue
		}
		x.add(candidate, "event_label", phrase, q, "event-phrase", evidenceID)
	}
}

func (x *extractor) tags(candidate, evidenceID, text string) {
	mentions, hashtags := instagram.CaptionTags(text)
	for _, m := range mentions {
		x.add(candidate, "mention", m, text, "at-mention", evidenceID)
	}
	for _, h := range hashtags {
		x.add(candidate, "hashtag", h, text, "hashtag", evidenceID)
	}
}

// contacts keeps personal emails and phone numbers. Long page text lists many
// people, so there an email must carry a name token in its local part and a
// phone number must sit near a mention of the subject.
func (x *extractor) contacts(candidate, evidenceID, text string, long bool) {
	for _, loc := range email.FindAllStringIndex(text, -1) {
		addr := strings.ToLower(text[loc[0]:loc[1]])
		local := addr[:strings.Index(addr, "@")]
		if genericMailbox[local] || strings.HasPrefix(local, "noreply") {
			continue
		}
		if long && !x.localPartNamed(local) {
			continue
		}
		x.add(candidate, "email", addr, window(text, loc[0], loc[1]), "email-pattern", evidenceID)
	}
	for _, loc := range phone.FindAllStringIndex(text, -1) {
		around := window(text, loc[0], loc[1])
		// In long text the number must share a sentence with the subject's name.
		if long && !x.mentions(sentence(text, loc[0], loc[1])) {
			continue
		}
		digits := strings.Map(func(r rune) rune {
			if unicode.IsDigit(r) || r == '+' {
				return r
			}
			return -1
		}, text[loc[0]:loc[1]])
		x.add(candidate, "phone", digits, around, "phone-pattern", evidenceID)
	}
}

func (x *extractor) dropLeadingName(s string) string {
	if !x.mentions(s) {
		return s
	}
	words := strings.Fields(s)
	cut := -1
	for i, w := range words {
		for _, t := range x.tokens {
			if fold(w) == t {
				cut = i
			}
		}
	}
	rest := words[cut+1:]
	for len(rest) > 0 && strings.Trim(rest[0], "&,-–—|:") == "" {
		rest = rest[1:]
	}
	return trimValue(strings.Join(rest, " "))
}

func (x *extractor) localPartNamed(local string) bool {
	for _, t := range x.tokens {
		if len([]rune(t)) >= 3 && strings.Contains(local, t) {
			return true
		}
	}
	return false
}

func window(text string, start, end int) string {
	const pad = 80
	a, b := start-pad, end+pad
	if a < 0 {
		a = 0
	}
	if b > len(text) {
		b = len(text)
	}
	// Move to rune boundaries.
	for a > 0 && !utf8Start(text[a]) {
		a--
	}
	for b < len(text) && !utf8Start(text[b]) {
		b++
	}
	return text[a:b]
}

func sentence(text string, start, end int) string {
	a := strings.LastIndex(text[:start], "\n") + 1
	if i := strings.LastIndex(text[:start], ". "); i+2 > a {
		a = i + 2
	}
	b := len(text)
	if i := strings.Index(text[end:], ". "); i >= 0 {
		b = end + i
	}
	if i := strings.Index(text[end:], "\n"); i >= 0 && end+i < b {
		b = end + i
	}
	return text[a:b]
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

// dropLongerOrgs removes "Cyber Security BINUS University" when the same
// candidate also has "BINUS University": the longer form only adds words
// read from the surrounding headline.
func dropLongerOrgs(in []Clue) []Clue {
	out := in[:0]
	for _, a := range in {
		longer := false
		if a.Kind == "education" || a.Kind == "organization_label" {
			fa := " " + fold(a.Value)
			for _, b := range in {
				if b.CandidateID != a.CandidateID || b.Kind != a.Kind {
					continue
				}
				fb := fold(b.Value)
				if len(fb) < len(fa)-1 && strings.HasSuffix(fa, " "+fb) && len(strings.Fields(fb)) >= 2 {
					longer = true
					break
				}
			}
		}
		if !longer {
			out = append(out, a)
		}
	}
	return out
}
