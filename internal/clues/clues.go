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
// readings of text, not verified facts: they never change identity decisions.
// They enter PES only when the scoring policy's derived_clues section names
// their scope and kind, and only for accepted identities.
//
// Every clue carries a Scope that says how it is tied to the subject:
//
//   - profile: text of the subject's own profile (a confirmed candidate, or a
//     page whose title or display name is the subject's name);
//   - near-name: text right next to the subject's name on any page, such as
//     "Mira Putri ▻ Board Game Club" or "MIRA PUTRI 2802459600";
//   - page: other text of a page that mentions the subject.
//
// Personal clues (role, location, hobby, contact, community, ID numbers, birth
// details) are only read with profile or near-name scope, so details of other
// people on the same page are not attributed to the subject. Page scope only
// yields context: schools, organizations, teams, events, mentions, hashtags.
// The rules use no name-specific data and work the same for any subject name.
package clues

import (
	"encoding/json"
	"html"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/instagram"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/pagekind"
	"golang.org/x/text/unicode/norm"
)

const Version = "clues-v2"

const (
	ScopeProfile  = "profile"
	ScopeNearName = "near-name"
	ScopePage     = "page"
)

var scopeRank = map[string]int{ScopePage: 0, ScopeNearName: 1, ScopeProfile: 2}

// Personal kinds need profile or near-name scope.
var personalKinds = map[string]bool{
	"role": true, "location": true, "place_visited": true, "hobby": true, "community": true, "identifier": true,
	"birth_info": true, "email": true, "phone": true,
}

type Clue struct {
	CandidateID string   `json:"candidate_id"`
	Kind        string   `json:"kind"`
	Value       string   `json:"value"`
	Quote       string   `json:"quote"`
	Rule        string   `json:"rule"`
	Scope       string   `json:"scope"`
	EvidenceIDs []string `json:"evidence_ids"`
	// PublishedAt is when the post a clue was read from was published, when
	// the source states it. Page text usually has no date.
	PublishedAt string `json:"published_at,omitempty"`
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
	// templateBlank is a bracketed blank in a caption template: "[Nama
	// Kamu]", "[Universitas Kamu]", "[isi nama tim kalian]", "[Cabang Lomba]",
	// "[Your Name]".
	templateBlank = regexp.MustCompile(`(?i)\[[^\[\]]{0,40}\b(kamu|kalian|anda|isi|tulis|pilih|cabang|your|insert|enter|nama tim|team name|xxx)\b[^\[\]]{0,40}\]`)
	segmentSplit  = regexp.MustCompile(`\s+[|·•–—-]\s+|\s*\|\s*|\.\s+|\.{3}|…|!\s+|:\s+|\[|\]|\n`)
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
	"kelas": true, "semester": true, "angkatan": true, "tahun": true, "class": true, "grade": true, "batch": true,
	"tugas": true, "may": true, "public": true, "yuk": true, "ya": true, "aja": true,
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

// Words right before an institution that tie it to the writer.
var affiliationLead = regexp.MustCompile(`(?i)\b(?:from|dari|at|di|student of|siswa|mahasiswa|alumni|alumnus|lulusan)\s+$`)

var teamOrEvent = regexp.MustCompile(`(?i)\b(team|tim|player)\b`)

// An institution right after an event and "di"/"at" in the same clause hosts
// the event ("iFest 2025 di Universitas Atma Jaya Yogyakarta"): it says where
// the subject competed, not where they study. Student words keep the
// affiliation ("mahasiswa di ...").
var (
	venueLead   = regexp.MustCompile(`(?i)(?:\b[\w-]*(?:fest|hackathon|ctf|seminar|webinar|workshop|conference|konferensi|summit|expo|olimpiade|olympiad|competition|kompetisi|lomba|championship|bootcamp|meetup)\b|\b(?:festival|event|acara|ajang|turnamen|tournament|contest|kontes|pameran|exhibition)\b)[^.!?,;\n]{0,60}?\b(?:di|at|in|held at|hosted by|bertempat di|diselenggarakan oleh|oleh)\s+(?:the\s+)?$`)
	studentLead = regexp.MustCompile(`(?i)\b(?:mahasiswa|mahasiswi|siswa|siswi|students?|pelajar|alumni|alumnus|lulusan|kuliah|sekolah|studying|studies)\s+(?:di|at|of|in)\s+(?:the\s+)?$`)
)

// rankNumber is a placing such as "2", "#1" or "3rd"; four-digit years are
// not ranks.
var rankNumber = regexp.MustCompile(`(?i)^#?\d{1,2}(?:st|nd|rd|th)?$`)

func venue(prefix string) bool {
	return venueLead.MatchString(prefix) && !studentLead.MatchString(prefix)
}

// organizerLead ends just before the organizer of an event: "TECHCOMFEST
// 2026 ... diselenggarakan oleh", "an annual event organized by". The
// organizer runs the event; the subject only took part, so it is neither
// where they study or work nor where they are.
var organizerLead = regexp.MustCompile(`(?i)\b(?:organi[sz]ed|hosted|held|presented|powered|sponsored|run)\s+by\s+(?:the\s+)?$|\b(?:diselenggarakan|diadakan|dipersembahkan|diinisiasi|digelar)\s+oleh\s+$|\b(?:penyelenggara|persembahan)\s*:?\s*$`)

// Organizer reports whether value appears in text right after words that
// name it as an event's organizer.
func Organizer(text, value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	lower, v := strings.ToLower(text), strings.ToLower(value)
	for from := 0; ; {
		i := strings.Index(lower[from:], v)
		if i < 0 {
			return false
		}
		i += from
		if organizerLead.MatchString(lower[:i]) {
			return true
		}
		from = i + len(v)
	}
}

var schoolWord = regexp.MustCompile(`(?i)\b(universit\w*|institut\w*|college|politeknik|polytechnic|academy|akademi|sekolah|school|fakultas|faculty|pesantren|sdn?|smpn?|sman?|smkn?|mtsn?|sdit|smpit|smait)\b`)

// A trailing parenthetical is an alias ("Universitas Bina Nusantara (Binus)"),
// not part of the name.
var trailingAlias = regexp.MustCompile(`\s*\([^()]*\)\s*$`)

// A caption often writes "Nara , Japan"; the comma belongs to the word before.
var spaceBeforePunct = regexp.MustCompile(`\s+([,.;:!?])`)

var orgKinds = map[string]bool{"education": true, "workplace": true, "organization_label": true}

// A unit ("School of Computer Science", "Fakultas Ilmu Komputer") belongs to
// the institution rather than naming a second one.
var unitName = regexp.MustCompile(`(?i)^(school|faculty|college|department|division|program|fakultas|departemen|divisi|program\s+studi|program\s+of)\b`)

// Role mailboxes describe an organization, not the person.
var genericMailbox = map[string]bool{
	"info": true, "admin": true, "contact": true, "kontak": true, "support": true, "help": true, "noreply": true,
	"no-reply": true, "humas": true, "marketing": true, "sales": true, "cs": true, "hello": true, "office": true,
	"webmaster": true, "privacy": true, "press": true, "media": true, "redaksi": true, "sekretariat": true,
}

// GenericMailbox reports whether an email address is an organization's role
// mailbox, such as info@ or humas@, rather than a person's own address.
func GenericMailbox(address string) bool {
	local, _, ok := strings.Cut(strings.ToLower(strings.TrimSpace(address)), "@")
	return ok && (genericMailbox[local] || strings.HasPrefix(local, "noreply"))
}

type extractor struct {
	tokens map[string]bool
	// words holds every word of the name, including short ones ("An" in
	// "Nguyen Van An") that are too common to count as a match on their own.
	words map[string]bool
	need  int
	out   []Clue
	index map[string]int
	count map[string]int
}

// Extract returns clues for every candidate whose text names the subject or
// that the operator confirmed. Output order is stable for identical input.
func Extract(c domain.Case) []Clue {
	x := newExtractor(c)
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
		own := x.ownProfile(cand, ev)
		if !own && !x.mentionedIn(ev) {
			continue
		}
		pageScope := ScopePage
		if own {
			pageScope = ScopeProfile
		}
		for _, e := range ev {
			text := clean(e.Value)
			if postType(e.Type) {
				// A caption is the account's own writing about itself.
				text = placeholder.ReplaceAllString(clean(caption(e.Value)), " ")
			}
			switch {
			case shortTypes[e.Type] || postType(e.Type) && text != "":
				// Captions name event hosts and other schools as often as the
				// author's own, so their institutions stay context.
				ctxScope := pageScope
				if postType(e.Type) {
					ctxScope = ScopePage
				}
				x.context(cand.ID, e.ID, text, ctxScope)
				if own {
					x.personal(cand.ID, e.ID, text, text, ScopeProfile, false)
					// The subject's own writing stating their full name
					// ("Hello everyone! I'm Haikal Satrio Dewandaru") is the
					// strongest spelling of their identity.
					if postType(e.Type) {
						x.ownName(cand.ID, e.ID, text)
					}
				}
				x.nearName(cand.ID, e.ID, text)
			case e.Type == "page_text":
				x.nearName(cand.ID, e.ID, text)
			case e.Type == "page_links" && own:
				for _, m := range whatsapp.FindAllStringSubmatch(e.Value, -1) {
					x.add(cand.ID, "phone", "+"+strings.TrimPrefix(m[1], "+"), m[0], "whatsapp-link", e.ID, ScopeProfile)
				}
			}
		}
	}
	x.out = dropUnitNames(dropLongerOrgs(x.out))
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

func newExtractor(c domain.Case) *extractor {
	// A search can start from a short clue ("haikal") and only later learn the
	// full name from the subject's own posts. Reading clues against the short
	// form makes every token a match, so a near-name rule would read the whole
	// page: the fullest name available is the one that bounds a mention.
	name := c.Target.Name
	if c.Search != nil && fullerName(c.Search.Name, name) {
		name = c.Search.Name
	}
	tokens := nameTokens(collector.MatchName(name))
	x := &extractor{tokens: map[string]bool{}, words: map[string]bool{}, need: len(tokens), index: map[string]int{}, count: map[string]int{}}
	for _, t := range tokens {
		x.tokens[t] = true
	}
	for _, w := range strings.Fields(fold(collector.MatchName(name))) {
		x.words[w] = true
	}
	if x.need > 2 {
		x.need = 2
	}
	return x
}

// Mentions returns the clue reader's test for whether a text names the case's
// subject.
func Mentions(c domain.Case) func(string) bool { return newExtractor(c).mentions }

// Fold reduces text to lowercase letters and digits separated by single
// spaces, without accents, so that values compare as the clue reader sees them.
func Fold(s string) string { return fold(s) }

// fullerName reports whether candidate names the subject more fully than
// current: it must carry every word of current and at least one more. A clue
// search can start from a one-word hint ("haikal") while the case already holds
// the full name read from the subject's own posts.
func fullerName(candidate, current string) bool {
	candidate, current = strings.TrimSpace(candidate), strings.TrimSpace(current)
	if candidate == "" {
		return false
	}
	if current == "" {
		return true
	}
	have := map[string]bool{}
	for _, w := range strings.Fields(fold(candidate)) {
		have[w] = true
	}
	need := strings.Fields(fold(current))
	for _, w := range need {
		if !have[w] {
			return false
		}
	}
	return len(strings.Fields(fold(candidate))) > len(need)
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

// fold lowercases, removes accents and reduces text to letters, digits and
// single spaces, so "JOSÉ", "José" and "jose" compare equal.
func fold(s string) string {
	s = norm.NFD.String(strings.ToLower(norm.NFKC.String(s)))
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ")
}

// mentions reports whether text names the subject: every token of a short
// name, or at least two tokens of a longer one, in any order.
func (x *extractor) mentions(text string) bool {
	if len(x.tokens) == 0 {
		return false
	}
	hits := map[string]bool{}
	for _, w := range strings.Fields(fold(text)) {
		if x.tokens[w] {
			hits[w] = true
		}
	}
	return len(hits) >= x.need
}

// ownProfile reports whether the candidate's page is the subject's own: an
// operator confirmation, or a display name or title that is essentially the
// subject's name ("Mira Putri - Data Analyst - LinkedIn").
func (x *extractor) ownProfile(cand domain.Candidate, ev []domain.Evidence) bool {
	// A post, photo, video or document only mentions the subject. Confirming
	// one says the page is about them, not that they wrote all of it: a group
	// post carries other members' numbers and the group's topic. Its personal
	// details count only when they sit next to the subject's name.
	// A confirmed candidate without an address, from a fixture or a manual
	// import, gives no sign of being a post and stays the subject's own.
	kind, profile := pagekind.Classify(cand.ProfileURL)
	switch {
	case cand.Decision == "CONFIRM" && (profile || strings.TrimSpace(cand.ProfileURL) == ""):
		return true
	case !profile && kind != pagekind.WebPage:
		return false
	}
	// Usernames such as "mira_putri" count as the name written as a handle.
	titles := []string{cand.DisplayName, cand.Label, cand.Username}
	for _, e := range ev {
		switch e.Type {
		case "profile_display_name", "name", "username", "search_title", "page_title":
			titles = append(titles, e.Value)
		}
	}
	for _, t := range titles {
		first := strings.TrimSpace(titleSplit.Split(clean(t), 2)[0])
		if first != "" && x.mentions(first) && len(strings.Fields(fold(first))) <= len(x.tokens)+2 {
			return true
		}
	}
	return false
}

var titleSplit = regexp.MustCompile(`\s+[|·•–—-]\s+|\s*\|\s*|\(|,|\.\s`)

func (x *extractor) mentionedIn(ev []domain.Evidence) bool {
	for _, e := range ev {
		if (shortTypes[e.Type] || e.Type == "page_text") && x.mentions(e.Value) {
			return true
		}
	}
	return false
}

// clean folds styled Unicode (mathematical bold captions) to plain letters and
// drops symbols such as emoji so patterns see ordinary text.
func clean(s string) string {
	s = norm.NFKC.String(html.UnescapeString(s))
	// A location pin and Facebook's post arrow carry meaning that symbol
	// removal would lose. A pin marks where a post was made, which is not the
	// subject's home, so it becomes "Tempat:" (a visited place) rather than
	// "Lokasi:" (a residence).
	s = strings.NewReplacer("📍", " Tempat: ", "▻", " posted in ", "►", " posted in ", "▸", " posted in ", "▶", " posted in ").Replace(s)
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.So, r) || unicode.Is(unicode.Cs, r) || r == '️' || r == '‍' {
			return ' '
		}
		return r
	}, s)
}

func trimValue(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = spaceBeforePunct.ReplaceAllString(s, "$1")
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

func (x *extractor) add(candidate, kind, value, q, rule, evidenceID, scope string) {
	if personalKinds[kind] && scope == ScopePage {
		return
	}
	value = trimValue(value)
	if orgKinds[kind] {
		value = strings.TrimSpace(trailingAlias.ReplaceAllString(value, ""))
	}
	if len([]rune(value)) < 2 || len([]rune(value)) > 90 {
		return
	}
	// The subject's own name is identity, already on the account node — except
	// a name clue, whose whole point is to record how the text spelled it.
	if kind != "email" && kind != "phone" && kind != "mention" && kind != "community" && kind != "name" && kind != "alias" && x.mentions(value) {
		return
	}
	key := candidate + "\x00" + kind + "\x00" + fold(value)
	if i, ok := x.index[key]; ok {
		c := &x.out[i]
		if scopeRank[scope] > scopeRank[c.Scope] {
			c.Scope, c.Quote, c.Rule = scope, quote(q), rule
		}
		for _, id := range c.EvidenceIDs {
			if id == evidenceID {
				return
			}
		}
		c.EvidenceIDs = append(c.EvidenceIDs, evidenceID)
		return
	}
	ck := candidate + "\x00" + kind
	if x.count[ck] >= maxPerKind {
		return
	}
	x.count[ck]++
	x.index[key] = len(x.out)
	x.out = append(x.out, Clue{CandidateID: candidate, Kind: kind, Value: value, Quote: quote(q), Rule: rule, Scope: scope, EvidenceIDs: []string{evidenceID}})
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

// segments splits text into headline parts, each with a quote that keeps
// short parts ("iFEST UAJY 2025") readable with their surroundings.
func segments(text string) [][2]string {
	var out [][2]string
	// Caption templates leave blanks such as "[Nama Kamu]" or "[Cabang
	// Lomba]" for the poster to fill in; they describe nobody.
	text = templateBlank.ReplaceAllString(text, " | ")
	for _, raw := range segmentSplit.Split(text, -1) {
		seg := strings.TrimSpace(raw)
		if seg == "" {
			continue
		}
		q := seg
		if len([]rune(seg)) < 60 {
			if i := strings.Index(text, seg); i >= 0 {
				q = window(text, i, i+len(seg))
			}
		}
		out = append(out, [2]string{seg, q})
	}
	return out
}

// context reads institutions and events: schools, universities, companies,
// teams, event names, mentions and hashtags. They describe the setting the
// subject appears in, so any page that names the subject may supply them.
func (x *extractor) context(candidate, evidenceID, text, scope string) {
	if m := igHeader.FindStringSubmatch(text); m != nil {
		x.add(candidate, "mention", strings.ToLower(m[1]), text, "instagram-publisher", evidenceID, scope)
	}
	for _, sq := range segments(text) {
		seg, q := sq[0], sq[1]
		for _, re := range []*regexp.Regexp{orgSuffix, orgPrefix} {
			for _, loc := range re.FindAllStringIndex(seg, -1) {
				if organizerLead.MatchString(seg[:loc[0]]) {
					continue
				}
				x.addOrg(candidate, seg[loc[0]:loc[1]], q, evidenceID, scope, venue(seg[:loc[0]]))
			}
		}
		for _, re := range schoolPatterns {
			for _, loc := range re.FindAllStringIndex(seg, -1) {
				v := trimStops(seg[loc[0]:loc[1]])
				if len(strings.Fields(v)) < 2 || organizerLead.MatchString(seg[:loc[0]]) {
					continue
				}
				if venue(seg[:loc[0]]) {
					x.add(candidate, "location_label", v, q, "event-venue", evidenceID, scope)
				} else {
					x.add(candidate, "education", v, q, "school-pattern", evidenceID, scope)
				}
			}
		}
		for _, m := range team.FindAllStringSubmatch(seg, -1) {
			if v := trimStops(m[1]); nameLike(v) {
				x.add(candidate, "membership", v, q, "team-phrase", evidenceID, scope)
			}
		}
		x.events(candidate, evidenceID, seg, q, scope)
	}
	x.tags(candidate, evidenceID, text, scope)
}

// personal reads details about the subject. text is what the rules scan; q
// quotes it. strict asks contacts to share a sentence with the subject's name.
func (x *extractor) personal(candidate, evidenceID, text, q, scope string, strict bool) {
	for _, sq := range segments(text) {
		seg := sq[0]
		// Events next to the name are ones the subject took part in.
		x.events(candidate, evidenceID, seg, sq[1], scope)
		m := roleAt.FindStringSubmatch(seg)
		if m == nil {
			continue
		}
		left, right := x.dropLeadingName(trimValue(m[1])), trimValue(m[2])
		left, right = trimRole(left), trimStops(right)
		if left != "" && len(strings.Fields(left)) <= 8 && !x.mentions(left) && orgStart(right) && (nameLike(right) || orgSuffix.MatchString(right)) {
			x.add(candidate, "role", left, sq[1], "headline-role-at", evidenceID, scope)
			x.add(candidate, orgKind(right), right, sq[1], "headline-role-at", evidenceID, scope)
		}
	}
	for _, m := range memberOf.FindAllStringSubmatch(text, -1) {
		// Team names may be whole phrases ("Ini lomba apa ya?"); keep them,
		// up to the end of the clause.
		v := strings.TrimPrefix(m[1], "the ")
		if loc := clauseEnd.FindStringIndex(v); loc != nil {
			v = v[:loc[0]]
		}
		if v = trimValue(v); nameLike(v) {
			x.add(candidate, "membership", v, q, "member-of", evidenceID, scope)
		}
	}
	// "I'm Mira Putri from Orbit University", "siswa di SMAN 8 Jakarta".
	for _, re := range append([]*regexp.Regexp{orgSuffix, orgPrefix}, schoolPatterns...) {
		for _, loc := range re.FindAllStringIndex(text, -1) {
			if !affiliationLead.MatchString(text[:loc[0]]) || venue(text[:loc[0]]) {
				continue
			}
			if v := trimStops(text[loc[0]:loc[1]]); len(strings.Fields(v)) >= 2 {
				x.add(candidate, orgKind(v), v, q, "from-organization", evidenceID, scope)
			}
		}
	}
	x.labeled(candidate, evidenceID, text, scope)
	x.places(candidate, evidenceID, text, q, scope)
	x.hobbies(candidate, evidenceID, text, q, scope)
	x.contacts(candidate, evidenceID, text, scope, strict)
}

// addOrg drops leading words that only describe the subject ("Cyber Security
// BINUS University" keeps "BINUS University" when the shorter form was read
// elsewhere; see dropLongerOrgs) and stop words.
func (x *extractor) addOrg(candidate, m, seg, evidenceID, scope string, atVenue bool) {
	words := strings.Fields(m)
	for len(words) > 0 && isStop(words[0]) {
		words = words[1:]
	}
	v := strings.Join(words, " ")
	if !orgSuffix.MatchString(v) {
		v = trimStops(v)
	}
	if len(strings.Fields(v)) < 2 {
		return
	}
	if atVenue {
		x.add(candidate, "location_label", v, seg, "event-venue", evidenceID, scope)
		return
	}
	x.add(candidate, orgKind(v), v, seg, "organization-pattern", evidenceID, scope)
}

// events widens an event keyword to the capitalized words and years around it:
// "iFEST UAJY 2025", "Lomba Cyber Security Nasional 2025".
func (x *extractor) events(candidate, evidenceID, seg, q, scope string) {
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
		// A comma or full stop ends the name: "TECHCOMFEST 2026, kompetisi ...".
		closes := func(w string) bool { return strings.HasSuffix(w, ",") || strings.HasSuffix(w, ".") }
		for start > 0 && i-start < 5 && eventLike(words[start-1]) && !isStop(words[start-1]) && !closes(words[start-1]) {
			start--
		}
		// A rank before the name is not part of it: "Juara 2 Orbit Hackfest".
		for start < i && rankNumber.MatchString(strings.Trim(words[start], ".,;:!?\"'()")) {
			start++
		}
		for end < len(words) && end-i < 4 && !closes(words[end-1]) && eventLike(words[end]) && !isStop(words[end]) {
			end++
		}
		phrase := trimStops(strings.Join(words[start:end], " "))
		// A bare keyword ("seminar") says nothing specific; "CTF Player" is a role.
		if len(strings.Fields(phrase)) < 2 || roleWords.MatchString(phrase) || teamOrEvent.MatchString(phrase) || strings.Contains(phrase, "@") {
			continue
		}
		x.add(candidate, "event_label", phrase, q, "event-phrase", evidenceID, scope)
	}
}

func (x *extractor) tags(candidate, evidenceID, text, scope string) {
	mentions, hashtags := instagram.CaptionTags(text)
	for _, m := range mentions {
		if instagram.PlaceholderMention(m) {
			continue
		}
		x.add(candidate, "mention", m, text, "at-mention", evidenceID, scope)
	}
	for _, h := range hashtags {
		x.add(candidate, "hashtag", h, text, "hashtag", evidenceID, scope)
	}
}

// contacts keeps personal emails and phone numbers. With strict set (text
// that is not the subject's own profile) an email must carry a name token in
// its local part, and a phone number must share a sentence with the name.
func (x *extractor) contacts(candidate, evidenceID, text, scope string, strict bool) {
	for _, loc := range email.FindAllStringIndex(text, -1) {
		addr := strings.ToLower(text[loc[0]:loc[1]])
		local := addr[:strings.Index(addr, "@")]
		if genericMailbox[local] || strings.HasPrefix(local, "noreply") {
			continue
		}
		// Lists of staff or students put other people's addresses next to
		// the name, so outside the subject's profile the address itself must
		// carry part of the name.
		if strict && !x.localPartNamed(local) {
			continue
		}
		x.add(candidate, "email", addr, window(text, loc[0], loc[1]), "email-pattern", evidenceID, scope)
	}
	for _, loc := range phone.FindAllStringIndex(text, -1) {
		if strict && (!x.mentions(sentence(text, loc[0], loc[1])) || !x.numberFollowsName(text[:loc[0]])) {
			continue
		}
		digits := strings.Map(func(r rune) rune {
			if unicode.IsDigit(r) || r == '+' {
				return r
			}
			return -1
		}, text[loc[0]:loc[1]])
		x.add(candidate, "phone", digits, window(text, loc[0], loc[1]), "phone-pattern", evidenceID, scope)
	}
}

// anotherPerson is a list separator followed by a capitalized name, as in
// "Mira Putri, Budi Lain 0812...".
var anotherPerson = regexp.MustCompile(`[,;:]\s*\p{Lu}\p{Ll}+\s+\p{Lu}\p{Ll}+`)

// numberFollowsName reports whether a number that starts right after before
// belongs to the subject. In lists such as "Budi 0812..., Mira 0813..." each
// number follows its owner's name, so the subject's name must come before the
// number, close to it, with no other number or person in between.
func (x *extractor) numberFollowsName(before string) bool {
	spans := x.nameSpans(before)
	if len(spans) == 0 {
		return false
	}
	between := before[spans[len(spans)-1].end:]
	return len(between) <= 80 && !phone.MatchString(between) && !anotherPerson.MatchString(between)
}

func (x *extractor) dropLeadingName(s string) string {
	if !x.mentions(s) {
		return s
	}
	words := strings.Fields(s)
	cut := -1
	for i, w := range words {
		if x.tokens[fold(w)] {
			cut = i
		}
	}
	rest := words[cut+1:]
	for len(rest) > 0 && strings.Trim(rest[0], "&,-–—|:") == "" {
		rest = rest[1:]
	}
	return trimValue(strings.Join(rest, " "))
}

func (x *extractor) localPartNamed(local string) bool {
	for t := range x.tokens {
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

// dropUnitNames removes "School of Computer Science" when the same candidate
// also has the university it belongs to: the unit only repeats the faculty.
func dropUnitNames(in []Clue) []Clue {
	out := in[:0]
	for _, a := range in {
		dup := false
		if a.Kind == "education" && unitName.MatchString(strings.TrimSpace(a.Value)) {
			for _, b := range in {
				if b.CandidateID == a.CandidateID && b.Kind == "education" && !unitName.MatchString(strings.TrimSpace(b.Value)) {
					dup = true
					break
				}
			}
		}
		if !dup {
			out = append(out, a)
		}
	}
	return out
}

// caption returns the caption of a stored social post observation.
func caption(raw string) string {
	var post struct {
		Caption string `json:"caption"`
	}
	if json.Unmarshal([]byte(raw), &post) != nil {
		return ""
	}
	return post.Caption
}

// postType reports whether an evidence type holds one social post of any
// platform that the collectors write in the Instagram post shape.
func postType(t string) bool {
	for _, platform := range []string{"instagram", "bluesky", "reddit", "devto", "threads", "x", "facebook"} {
		if t == platform+"_post" {
			return true
		}
	}
	return false
}
