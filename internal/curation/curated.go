package curation

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/clues"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

var (
	// A year, a version or an ordinal (9.0, 2nd) marks a named edition of an
	// event or trip; a stray number in a sentence ("140 juta") does not.
	eventNumber  = regexp.MustCompile(`\b(?:19|20)\d{2}\b|\b\d+\.\d+\b|(?i)\b\d+(?:st|nd|rd|th)\b`)
	eventSuffix  = regexp.MustCompile(`(?i)\b(fest(?:ival)?|competition|conference|summit|workshop|expo|bootcamp|hackathon|championship|tournament|ctf|symposium|seminar|webinar|meetup)\b`)
	monthOrYear  = regexp.MustCompile(`(?i)^(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:tember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?|januari|februari|maret|april|mei|juni|juli|agustus|september|oktober|november|desember)?(?:\s*(?:19|20)\d{2})?$`)
	placeOrPhone = regexp.MustCompile(`^[\s0-9+()\-.]+$`)
	institution  = regexp.MustCompile(`(?i)\b(universit\w*|institut\w*|institute|college|school|sekolah|academy|akademi|polytechnic|politeknik|foundation|yayasan|komunitas|community|club|team|tim|company|perusahaan|inc|ltd|corp(?:oration)?|group|grup|department|faculty|fakultas|division|divisi|program)\b`)
	handle       = regexp.MustCompile(`@[\p{L}\p{N}_.]+`)
	// A holiday "event" is usually a greeting, not something the person took
	// part in: "hari raya Idul Fitri" names a day, not a place to meet them.
	holidayWords  = map[string]bool{"hari": true, "raya": true, "idul": true, "fitri": true, "adha": true, "lebaran": true, "natal": true, "christmas": true, "xmas": true, "tahun": true, "baru": true, "new": true, "year": true, "imlek": true, "gong": true, "xi": true, "fat": true, "chai": true, "cai": true, "nyepi": true, "waisak": true, "paskah": true, "easter": true, "valentine": true, "valentines": true, "halloween": true, "thanksgiving": true, "maulid": true, "isra": true, "miraj": true, "ramadhan": true, "ramadan": true, "eid": true, "mubarak": true}
	greetingWords = map[string]bool{"selamat": true, "happy": true, "merry": true, "ucapan": true, "wish": true, "wishes": true, "greeting": true, "greetings": true, "maaf": true, "mohon": true, "lahir": true, "batin": true, "blessed": true, "and": true, "the": true, "of": true}
	spaceBefore   = regexp.MustCompile(`\s+([,.;:!?])`)
	dateWord      = map[string]bool{
		"jan": true, "january": true, "januari": true, "feb": true, "february": true, "februari": true,
		"mar": true, "march": true, "maret": true, "apr": true, "april": true, "may": true, "mei": true,
		"jun": true, "june": true, "juni": true, "jul": true, "july": true, "juli": true,
		"aug": true, "august": true, "agustus": true, "sep": true, "sept": true, "september": true,
		"oct": true, "october": true, "oktober": true, "nov": true, "november": true,
		"dec": true, "december": true, "desember": true,
	}
)

// Curated reports whether a caption fact names something specific enough to
// show and score. A small model often copies a hashtag, a metaphor, a praise
// phrase or a bare handle; the value must name a person, a place, an event or
// a thing a stranger could actually mention.
func Curated(f domain.CaptionFact) bool {
	v := strings.TrimSpace(f.Value)
	if v == "" || placeOrPhone.MatchString(v) {
		return false
	}
	switch f.Kind {
	case domain.CaptionPerson:
		// A named person or an @account; "my baby", "three of us" name nobody.
		return strings.HasPrefix(v, "@") || hasUpper(v)
	case domain.CaptionPlace:
		return properName(clues.StripLeadingHandles(v))
	case domain.CaptionEvent:
		return eventLike(v)
	case domain.CaptionOrganization, domain.CaptionWorkplace, domain.CaptionSchool:
		return properName(v) || institution.MatchString(v)
	case domain.CaptionHobby:
		return clues.KnownHobby(v)
	case domain.CaptionPlan:
		return !dateOnly(v)
	}
	return true
}

// Facts returns the facts f stands for. A value that lists several @accounts
// names several people, so it becomes one fact per person; a place drops a
// leading tag and stray spaces before punctuation.
func Facts(f domain.CaptionFact) []domain.CaptionFact {
	f.Value = tidy(f)
	if f.Kind != domain.CaptionPerson {
		return []domain.CaptionFact{f}
	}
	hs := handle.FindAllString(f.Value, -1)
	if len(hs) < 2 {
		return []domain.CaptionFact{f}
	}
	out := make([]domain.CaptionFact, 0, len(hs))
	for _, h := range hs {
		g := f
		g.Value = h
		out = append(out, g)
	}
	return out
}

func tidy(f domain.CaptionFact) string {
	v := strings.TrimSpace(f.Value)
	if f.Kind == domain.CaptionPlace {
		v = clues.StripLeadingHandles(v)
	}
	return strings.TrimSpace(spaceBefore.ReplaceAllString(v, "$1"))
}

// dateOnly reports whether a value is just a date ("Oct 23", "september
// 2021"), which is a time, not a plan someone could ask about.
func dateOnly(v string) bool {
	for _, w := range strings.Fields(strings.ToLower(v)) {
		w = strings.Trim(w, `.,;:!?()`)
		if w == "" || dateWord[w] {
			continue
		}
		if _, err := strconv.Atoi(w); err == nil {
			continue
		}
		return false
	}
	return true
}

// properName requires a name: a capitalized word that is not only the
// sentence's first word, an acronym, or a single capitalized word ("Tokyo").
func properName(v string) bool {
	fields := strings.Fields(v)
	for i, w := range fields {
		w = strings.Trim(w, `.,;:!?()[]{}"'“”‘’#@-–—/`)
		if w == "" {
			continue
		}
		r, _ := utf8.DecodeRuneInString(w)
		if !unicode.IsUpper(r) {
			continue
		}
		if i > 0 || len(strings.Fields(v)) == 1 || acronym(w) {
			return true
		}
	}
	return false
}

func acronym(w string) bool {
	letters, upper := 0, 0
	for _, r := range w {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				upper++
			}
		}
	}
	return letters >= 2 && upper == letters
}

func hasUpper(v string) bool {
	for _, r := range v {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// holidayGreeting reports whether a value only names a holiday, with nothing
// else: a greeting such as "hari raya Idul Fitri" or "Merry Christmas" says
// nothing about where the person was or who they were with.
func holidayGreeting(v string) bool {
	holiday := false
	for _, w := range strings.Fields(strings.ToLower(v)) {
		w = strings.Trim(w, `.,;:!?()[]{}"'#@-–—/…`)
		if w == "" || greetingWords[w] {
			continue
		}
		if !holidayWords[w] {
			return false
		}
		holiday = true
	}
	return holiday
}

// eventLike keeps a named event, a dated trip or a competition. "first family
// photoshoot", "working mom" and "drama kehidupan" are phrases, not events.
func eventLike(v string) bool {
	if monthOrYear.MatchString(v) || holidayGreeting(v) {
		return false
	}
	if eventNumber.MatchString(v) || eventSuffix.MatchString(v) {
		return true
	}
	return properName(v)
}
