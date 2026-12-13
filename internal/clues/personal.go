package clues

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Schools below university level, Indonesian and English forms:
// "SMP Nasional Satu", "SMAN 8 Jakarta", "Pondok Pesantren Darussalam",
// "Jakarta International School", "Lincoln High School".
var schoolPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\b(?i:SDN?|SDIT|SMPN?|SMPIT|SMAN?|SMAIT|SMKN?|MTsN?)\s+[A-Z0-9][\w'.-]*(?:\s+[A-Za-z0-9][\w'.-]*){0,3}`),
	regexp.MustCompile(`\b(?:Sekolah|Pondok Pesantren|Pesantren|Ponpes)(?:\s+[A-Z0-9][\w'.-]*){1,4}`),
	regexp.MustCompile(`(?:\b[A-Z][\w'.-]*\s+){1,3}(?i:(?:junior |senior )?high school|elementary school|primary school|secondary school|middle school|international school)\b`),
}

// "Lokasi: Bekasi", "Pendidikan: SMAN 8", "Hobi: futsal, catur". Keys are
// matched in Indonesian and English; values end at the next separator.
// "tempat" is last in the alternation so "tempat kerja" and
// "tempat, tanggal lahir" win before it: a bare "Tempat:" is a place the post
// pinned, not where the subject lives.
var labeledField = regexp.MustCompile(`(?i)\b(pendidikan|education|pengalaman|experience|lokasi|location|domisili|alamat|address|hometown|kota asal|hobi|hobby|hobbies|interests?|minat dan hobi|sekolah|school|kampus|campus|bekerja di|works? at|tempat kerja|pekerjaan|occupation|jabatan|position|ttl|tempat,? tanggal lahir|tanggal lahir|lahir|born|birthday|nim|npm|nrp|tempat)\s*[:：]\s*([^·|\n•;]{2,90})`)

var labelKind = map[string]string{
	"pendidikan": "education", "education": "education", "sekolah": "education", "school": "education", "kampus": "education", "campus": "education",
	"pengalaman": "organization_label", "experience": "organization_label", "bekerja di": "organization_label", "works at": "organization_label",
	"work at": "organization_label", "tempat kerja": "organization_label",
	"pekerjaan": "role", "occupation": "role", "jabatan": "role", "position": "role",
	"lokasi": "location", "location": "location", "domisili": "location", "alamat": "location", "address": "location",
	"hometown": "location", "kota asal": "location",
	"hobi": "hobby", "hobby": "hobby", "hobbies": "hobby", "interest": "hobby", "interests": "hobby", "minat dan hobi": "hobby",
	"ttl": "birth_info", "tempat, tanggal lahir": "birth_info", "tempat tanggal lahir": "birth_info", "tanggal lahir": "birth_info",
	"lahir": "birth_info", "born": "birth_info", "birthday": "birth_info",
	"nim": "identifier", "npm": "identifier", "nrp": "identifier",
	// A pinned or tagged place ("📍 Nara, Japan") is somewhere the post was
	// made, not where the subject lives.
	"tempat": "place_visited",
}

var leadingHandles = regexp.MustCompile(`^\s*@[A-Za-z0-9_.]+\s*`)

// StripLeadingHandles removes @accounts that a location tag puts before a
// place ("@shop Green Lake City"): the mention is not part of the place. A
// value that is only a handle becomes empty.
func StripLeadingHandles(s string) string {
	for {
		loc := leadingHandles.FindStringIndex(s)
		if loc == nil {
			return strings.TrimSpace(s)
		}
		s = s[loc[1]:]
	}
}

var idDigits = regexp.MustCompile(`^\s*(\d{8,16})\b`)

var listSplit = regexp.MustCompile(`\s*(?:,|/|;|&|\band\b|\bdan\b)\s*`)

var valueEnd = regexp.MustCompile(`\s+[-–—]\s+|\.\s|\s{2,}`)

// "Daerah jakbar", "Lok. Ciledug", "tinggal di Depok", "based in Surabaya".
var placeAfter = regexp.MustCompile(`(?i)(?:\blok\.\s*|\b(?:daerah|lokasi|domisili|berdomisili di|tinggal di|lives in|living in|based in|located in|berasal dari)\s+)([A-Za-z][\w'.-]*(?:\s+[A-Z][\w'.-]*){0,2})`)

// Common Indonesian place slang, normalized so the same place merges.
var placeAlias = map[string]string{
	"jakbar": "Jakarta Barat", "jaksel": "Jakarta Selatan", "jaktim": "Jakarta Timur", "jakut": "Jakarta Utara",
	"jakpus": "Jakarta Pusat", "jkt": "Jakarta", "tangsel": "Tangerang Selatan", "jogja": "Yogyakarta",
	"jogjakarta": "Yogyakarta", "sby": "Surabaya", "bdg": "Bandung", "jabar": "Jawa Barat", "jateng": "Jawa Tengah",
	"jatim": "Jawa Timur",
}

// Hobbies and interests, each with the words that reveal it. A hobby is
// personal, so it is only read from the subject's profile or next to the name.
var hobbyLexicon = []struct {
	label string
	re    *regexp.Regexp
}{
	{"Pokémon", regexp.MustCompile(`(?i)\bpok[eé]mon\b`)},
	{"Trading card games", regexp.MustCompile(`(?i)\btcg\b|trading card|kartu koleksi|yu-?gi-?oh|one piece card|\bopcg\b|magic the gathering|\bmtg\b`)},
	{"Board games", regexp.MustCompile(`(?i)\bboard\s?games?\b|\bboardgame\b`)},
	{"Anime & manga", regexp.MustCompile(`(?i)\banime\b|\bmanga\b|\bcosplay|\bwibu\b|\bweeb\b`)},
	{"Video games", regexp.MustCompile(`(?i)\bgaming\b|\bgamer\b|\besports?\b|mobile legends|\bmlbb\b|valorant|\bdota\b|minecraft|genshin|\bpubg\b|free fire|roblox|\bbeat\s?saber\b`)},
	{"Football / futsal", regexp.MustCompile(`(?i)\bfutsal\b|sepak\s?bola|\bfootball\b|\bsoccer\b`)},
	{"Basketball", regexp.MustCompile(`(?i)\bbasket(?:ball)?\b`)},
	{"Badminton", regexp.MustCompile(`(?i)\bbadminton\b|bulu\s?tangkis`)},
	{"Volleyball", regexp.MustCompile(`(?i)\bvoli\b|\bvolley`)},
	{"Swimming", regexp.MustCompile(`(?i)\brenang\b|\bswimming\b|\bakuatik\b|\baquatic`)},
	{"Running", regexp.MustCompile(`(?i)\bmarathon\b|\bmaraton\b|\bfun\s?run\b|\brunning\s+(?:club|community|group|race|class|event)\b|\bpelari\b|\blari\b`)},
	{"Cycling", regexp.MustCompile(`(?i)\bbersepeda\b|\bcycling\b|\bgowes\b|\bsepeda\b`)},
	{"Gym / fitness", regexp.MustCompile(`(?i)\bgym\b|\bfitness\b|\bworkout\b`)},
	{"Hiking", regexp.MustCompile(`(?i)\bhiking\b|\bmendaki\b|\bpendaki(?:an)?\b|\bnaik gunung\b`)},
	{"Photography", regexp.MustCompile(`(?i)\bfotografi\b|\bphotography\b`)},
	{"Music", regexp.MustCompile(`(?i)\bmusik\b|\bmusic\b|\bgitar\b|\bguitar\b|\bpiano\b|\bdrummer\b|\bchoir\b|paduan suara|\bvokal\b|\bvocal\b|\bband\b`)},
	{"Dance", regexp.MustCompile(`(?i)\bdance\b|\bdancer\b|\bmenari\b|\btari\b|\bkoreo(?:grafi)?\b`)},
	{"Chess", regexp.MustCompile(`(?i)\bcatur\b|\bchess\b`)},
	{"Cooking & baking", regexp.MustCompile(`(?i)\bmasak\b|\bmemasak\b|\bcooking\b|\bbaking\b|\bkuliner\b`)},
	{"Travel", regexp.MustCompile(`(?i)\btravel(?:s|ed|ing|ling|led|er|ers)?\b|\btrips?\b|jalan-jalan|backpacker|city visited`)},
	{"Reading & writing", regexp.MustCompile(`(?i)\bmembaca\b|\bbook\s?club\b|\bbookworm\b|\bmenulis\b|\bblogger\b`)},
	{"Collecting", regexp.MustCompile(`(?i)\bcollector\b|\bkolektor\b|\bdiecast\b|hot\s?wheels|\bgundam\b|\blego\b|\bfunko\b`)},
	{"Automotive", regexp.MustCompile(`(?i)\botomotif\b|\bautomotive\b|\bmodifikasi\b|\bklub motor\b|\bklub mobil\b`)},
	{"Fishing", regexp.MustCompile(`(?i)\bmancing\b|\bmemancing\b|\bfishing\b`)},
	{"K-pop", regexp.MustCompile(`(?i)\bk-?pop\b|\bkpopers?\b`)},
	{"Security competitions (CTF)", regexp.MustCompile(`(?i)\bctf\b|capture the flag|bug bounty|\bhackathon\b|\bhack(?:ing|er)\b`)},
	{"Pets", regexp.MustCompile(`(?i)\bkucing\b|\banabul\b|\bcat lover\b|\bdog lover\b|\bpecinta (?:kucing|anjing)\b`)},
}

// "Mira Putri ▻ Board Game Club" (Facebook's arrow becomes "posted in"),
// "Mira Putri shared a post in ...".
var groupPost = regexp.MustCompile(`(?i)^[\s,:]*(?:posted in|shared a post in|shared in|commented in|memposting di|membagikan(?: sebuah)? postingan di|di grup|in group)\s+(.{3,90}?)\s*(?:\s\.\s|\.\s|·|\||\n|$)`)

var (
	engagement    = regexp.MustCompile(`(?i)^[\s.,]*(?:and \d+ others?[\s.,]*)?\d*\s*(?:reactions?|likes?|comments?|komentar|reaksi|suka|menyukai|replied|membalas)\b`)
	groupAnywhere = regexp.MustCompile(`(?i)\bposted in\s+(.{3,90}?)\s*(?:\s\.\s|\.\s|\.{3}|…|·|\||\n|$)`)
	// "I am a member of KILAT", "anggota dari Paduan Suara Kampus".
	memberOf = regexp.MustCompile(`(?i)\b(?:member of|anggota(?: dari)?|bergabung (?:dengan|di)|joined)\s+((?:the\s+)?[A-Z][\w&.'-]*(?:\s+[\w&.'?!-]+){0,5})`)
	// Template captions: "[Nama Kamu] dari [Universitas Kamu]", "tag @teman".
	placeholder = regexp.MustCompile(`(?i)\[[^\]]*\b(?:kamu|kalian|nama|isi|your|name|team name|cabang)\b[^\]]*\]?`)
)

var clauseEnd = regexp.MustCompile(`\s+(?:and|dan|from|dari|to|untuk)\s|[,;.!]\s`)

// Handles that template captions ask readers to fill in or tag.

// A long number touching the name is usually a student, member or employee
// number: "MIRA PUTRI 2802459600", "2802459600 - Mira Putri".
var (
	// The number may follow a table or byline separator and its own label:
	// "Brian Chaya | NIM 2702275251", "| Aaron Hartono\n| 2902591220".
	idAfter  = regexp.MustCompile(`^[\s,:;()\-–/|]*(?:(?i:nim|npm|nrp|nis|nisn|student\s+id|id\s+mahasiswa)\b[\s.:#\-–|]*)?(\d{8,16})\b`)
	idBefore = regexp.MustCompile(`\b(\d{8,16})[\s,:;()\-–/]*$`)
)

type span struct{ start, end int }

// nameSpans finds runs of consecutive words that are tokens of the subject's
// name, in any order and case, with accents ignored. A run needs as many
// tokens as mentions does.
func (x *extractor) nameSpans(text string) []span {
	type word struct {
		start, end int
		key        string
	}
	var words []word
	start := -1
	for i, r := range text {
		in := unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Mn, r)
		if in && start < 0 {
			start = i
		}
		if !in && start >= 0 {
			words = append(words, word{start, i, fold(text[start:i])})
			start = -1
		}
	}
	if start >= 0 {
		words = append(words, word{start, len(text), fold(text[start:])})
	}
	var out []span
	for i := 0; i < len(words); {
		j, seen := i, map[string]bool{}
		for j < len(words) && (x.tokens[words[j].key] || x.words[words[j].key]) {
			if x.tokens[words[j].key] {
				seen[words[j].key] = true
			}
			j++
		}
		if j > i && len(seen) >= x.need {
			out = append(out, span{words[i].start, words[j-1].end})
		}
		if j == i {
			j++
		}
		i = j
	}
	return out
}

// ownName reads the full name as the subject's own post spells it. The caption
// is the subject speaking; their stated name belongs with their facts even
// without a student number beside it.
func (x *extractor) ownName(candidate, evidenceID, text string) {
	for _, sp := range x.nameSpans(text) {
		if name := x.spelledName(text[sp.start:sp.end]); name != "" {
			x.add(candidate, "name", name, window(text, sp.start, sp.end), "name-own-words", evidenceID, ScopeProfile)
		}
	}
}

// spelledName reports whether a name span spells every token of the subject's
// name. The span already matches tokens of the name; a full spelling becomes a
// "name" clue that the graph can show as an identity fact. A span that only
// covers part of the name stays an account-level fact, not a name clue.
func (x *extractor) spelledName(spanText string) string {
	hits := map[string]bool{}
	for _, w := range strings.Fields(fold(spanText)) {
		if x.tokens[w] {
			hits[w] = true
		}
	}
	if len(hits) < len(x.tokens) || len(x.tokens) < 2 {
		return ""
	}
	return strings.Join(strings.Fields(spanText), " ")
}

// nearName reads the text around each mention of the subject's name.
func (x *extractor) nearName(candidate, evidenceID, text string) {
	for _, sp := range x.nameSpans(text) {
		head := text[:sp.start]
		if i := strings.LastIndexAny(head, "·|\n•"); i >= 0 {
			head = head[i+1:]
		}
		if i := strings.LastIndex(head, ". "); i >= 0 {
			head = head[i+2:]
		}
		if len(head) > 120 {
			head = head[len(head)-120:]
			for len(head) > 0 && !utf8Start(head[0]) {
				head = head[1:]
			}
		}
		tail := text[sp.end:]
		if len(tail) > 220 {
			cut := 220
			for cut < len(tail) && !utf8Start(tail[cut]) {
				cut++
			}
			tail = tail[:cut]
		}
		q := window(text, sp.start, sp.end)
		number := ""
		if m := idAfter.FindStringSubmatch(tail); m != nil && !phoneLike(m[1]) {
			number = m[1]
		} else if m := idBefore.FindStringSubmatch(head); m != nil && !phoneLike(m[1]) {
			number = m[1]
		}
		if number != "" {
			x.add(candidate, "identifier", number, q, "number-next-to-name", evidenceID, ScopeNearName)
			// A source that writes the subject's full name beside a student or
			// employee number states both: the spelling is a public identity
			// fact, not a repetition of the name the account already carries.
			if name := x.spelledName(text[sp.start:sp.end]); name != "" {
				x.add(candidate, "name", name, q, "name-with-identifier", evidenceID, ScopeNearName)
			}
		}
		if m := groupPost.FindStringSubmatch(tail); m != nil {
			group := trimValue(m[1])
			x.add(candidate, "community", group, q, "group-post", evidenceID, ScopeNearName)
			x.hobbies(candidate, evidenceID, group, q, ScopeNearName)
		} else if loc := engagement.FindStringIndex(tail); loc != nil {
			// "Rina and Mira Putri. 2 reactions. Budi ▻ Board Game Club": the
			// subject reacted to or commented on a post in that group.
			if m := groupAnywhere.FindStringSubmatch(tail[loc[1]:]); m != nil {
				group := trimValue(m[1])
				x.add(candidate, "community", group, q, "group-activity", evidenceID, ScopeNearName)
				x.hobbies(candidate, evidenceID, group, q, ScopeNearName)
			}
		}
		// In a roster of names ("... ATTALAH MIRA PUTRI MUSIK TRADISIONAL")
		// the neighbouring words belong to the list, not to the subject.
		if roster(head + " " + tail) {
			continue
		}
		win := head + text[sp.start:sp.end] + tail
		x.personal(candidate, evidenceID, win, q, ScopeNearName, true)
	}
}

func phoneLike(d string) bool {
	return strings.HasPrefix(d, "08") || strings.HasPrefix(d, "628") || strings.HasPrefix(d, "+")
}

// roster reports text that is mostly upper-case letters, as in lists of names.
func roster(s string) bool {
	upper, letters := 0, 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				upper++
			}
		}
	}
	return letters >= 20 && upper*4 >= letters*3
}

var (
	// A birth detail needs a four-digit year: a caption can label anything
	// "born" ("Born : Kyoto, 18 May 23" for a lost tumbler).
	birthYear = regexp.MustCompile(`\b(?:1[89]\d{2}|20\d{2})\b`)
	// Wording around a "Born :" label that marks a labelled object or a
	// fictional character rather than the subject.
	birthNoise = regexp.MustCompile(`(?i)\btumblers?\b|\bbottles?\b|\bflasks?\b|\blost items?\b|\bfictional\b|\bcharacters?\b|\bspecies\b|\bvoiced by\b|\bepisodes?\b|\bseries\b|\bnovels?\b|\bcomics?\b|\banime\b|\bmanga\b|\bmovie\b|\bvideo games?\b`)
)

// birthDate accepts a labelled birth detail only when the value reads as a
// date a living person could have been born on and nothing around it marks an
// object or a work of fiction: a lost tumbler's "birth" or a character's
// fictional birthday is not the subject's.
func birthDate(value, context string) bool {
	m := birthYear.FindString(value)
	if m == "" {
		return false
	}
	year, err := strconv.Atoi(m)
	if err != nil || year < 1930 || year > time.Now().Year() {
		return false
	}
	return !birthNoise.MatchString(context)
}

func (x *extractor) labeled(candidate, evidenceID, text, scope string) {
	for _, m := range labeledField.FindAllStringSubmatchIndex(text, -1) {
		key := strings.ToLower(strings.Join(strings.Fields(text[m[2]:m[3]]), " "))
		kind := labelKind[key]
		if kind == "" {
			continue
		}
		value := text[m[4]:m[5]]
		if loc := valueEnd.FindStringIndex(value); loc != nil {
			value = value[:loc[0]]
		}
		q := window(text, m[0], m[1])
		switch kind {
		case "hobby":
			for _, item := range listSplit.Split(value, -1) {
				item = trimValue(item)
				if item == "" {
					continue
				}
				if label := hobbyLabel(item); label != "" {
					item = label
				}
				x.add(candidate, "hobby", item, q, "labeled-field", evidenceID, scope)
			}
		case "identifier":
			if d := idDigits.FindStringSubmatch(value); d != nil && !phoneLike(d[1]) {
				x.add(candidate, "identifier", d[1], q, "labeled-field", evidenceID, scope)
			}
		case "location":
			if v := trimValue(value); hasLetter(v) {
				x.add(candidate, "location", normalizePlace(v), q, "labeled-field", evidenceID, scope)
			}
		case "place_visited":
			v := StripLeadingHandles(value)
			if hasLetter(v) {
				x.add(candidate, "place_visited", trimValue(v), q, "labeled-field", evidenceID, scope)
			}
		case "birth_info":
			if v := trimValue(value); birthDate(v, q) {
				x.add(candidate, kind, v, q, "labeled-field", evidenceID, scope)
			}
		default:
			x.add(candidate, kind, trimValue(value), q, "labeled-field", evidenceID, scope)
		}
	}
}

func (x *extractor) places(candidate, evidenceID, text, q, scope string) {
	for _, m := range placeAfter.FindAllStringSubmatch(text, -1) {
		v := trimStops(m[1])
		// "Daerah Istimewa Yogyakarta", "Daerah Khusus Ibukota" are names.
		if w := strings.ToLower(strings.Fields(v + " x")[0]); w == "istimewa" || w == "khusus" {
			v = "Daerah " + v
		}
		if len([]rune(v)) < 3 || !placeLike(v) {
			continue
		}
		x.add(candidate, "location", normalizePlace(v), q, "place-phrase", evidenceID, scope)
	}
}

// placeLike accepts a capitalized place or known slang ("jakbar"), not an
// ordinary lowercase word that follows "daerah".
func placeLike(v string) bool {
	if _, ok := placeAlias[strings.ToLower(v)]; ok {
		return true
	}
	r := []rune(v)
	return unicode.IsUpper(r[0])
}

func normalizePlace(v string) string {
	if canonical, ok := placeAlias[strings.ToLower(v)]; ok {
		return canonical
	}
	return v
}

func hobbyLabel(text string) string {
	for _, h := range hobbyLexicon {
		if h.re.MatchString(text) {
			return h.label
		}
	}
	return ""
}

// KnownHobby reports whether a value names a hobby the lexicon knows. It lets
// a caption reading be checked against the same vocabulary the rules use.
func KnownHobby(value string) bool {
	return hobbyLabel(value) != ""
}

var hashtag = regexp.MustCompile(`#[\p{L}\p{N}_]+`)

// A shop or theme park named after a game ("Pokemon Center") is a place a post
// was made at, not evidence that the owner collects or plays it.
var namedVenue = regexp.MustCompile(`(?i)\bpok[eé]mon\s+center\b|\bnintendo\s+world\b`)

func (x *extractor) hobbies(candidate, evidenceID, text, q, scope string) {
	// Hashtags are labels, not statements: "#photography" under a photo
	// credited to someone else does not make photography the owner's hobby.
	prose := hashtag.ReplaceAllString(text, " ")
	prose = namedVenue.ReplaceAllString(prose, " ")
	for _, h := range hobbyLexicon {
		if h.re.MatchString(prose) {
			x.add(candidate, "hobby", h.label, q, "hobby-lexicon", evidenceID, scope)
		}
	}
}

func hasLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}
