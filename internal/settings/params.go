package settings

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// Unit is the unit of a parameter, shown next to its field. It is also the
// last part of the parameter's message key, e.g. "unit.months".
type Unit string

const (
	Times      Unit = "times" // a multiplier, e.g. 3×
	Seconds    Unit = "seconds"
	Minutes    Unit = "minutes"
	Days       Unit = "days"
	Months     Unit = "months"
	Percent    Unit = "percent"
	Characters Unit = "characters"
	PerHour    Unit = "per_hour"
	Megabytes  Unit = "megabytes"
	DBFS       Unit = "dbfs" // decibels relative to digital full scale
	LUFS       Unit = "lufs" // loudness, EBU R128
	Count      Unit = ""     // a plain number, no unit
)

// Param is one appendix A parameter (D50).
type Param struct {
	// Key names the parameter in the database, in the form and in the
	// message files ("param.<key>"). It ends with the unit when there is
	// one, so the stored values read on their own.
	Key     string
	Unit    Unit
	Default float64
	// Min, Max and Step are the values the admin may enter. Step is 1 for
	// whole numbers.
	Min, Max, Step float64
}

// ParamList is every appendix A parameter, in the appendix's order. The
// ranges are the project's own choice: wide enough to tune, narrow enough
// that no value breaks the app.
var ParamList = []Param{
	{"recording_max_factor", Times, 3, 1, 10, 0.1},            // D33, FR-PRA-08
	{"recording_max_floor_s", Seconds, 5, 1, 60, 1},           // D133, FR-PRA-08
	{"recording_min_s", Seconds, 0.5, 0.1, 5, 0.1},            // FR-PRA-09
	{"slow_speed", Times, 0.75, 0.5, 0.95, 0.05},              // D32, FR-PRA-05
	{"score_red_max_pct", Percent, 33, 1, 98, 1},              // D37, FR-SCO-09
	{"score_yellow_max_pct", Percent, 66, 2, 99, 1},           // D37, FR-SCO-09
	{"learner_inactivity_months", Months, 12, 1, 36, 1},       // D42, FR-LRN-11
	{"learner_cookie_months", Months, 12, 1, 13, 1},           // FR-LRN-04; browsers cap cookies at 400 days
	{"nickname_min_chars", Characters, 3, 1, 10, 1},           // D44, FR-LRN-07
	{"nickname_max_chars", Characters, 20, 20, 50, 1},         // D44; assigned nicknames need 20 (D146)
	{"session_lifetime_days", Days, 30, 1, 365, 1},            // D25, D141
	{"lang_cookie_months", Months, 12, 1, 13, 1},              // D141, FR-I18N-04; browsers cap cookies at 400 days
	{"title_max_chars", Characters, 100, 10, 500, 1},          // FR-AUT-03
	{"description_max_chars", Characters, 500, 50, 5000, 1},   // FR-AUT-03
	{"segment_text_max_chars", Characters, 200, 20, 500, 1},   // FR-AUT-06
	{"segments_max", Count, 50, 1, 200, 1},                    // FR-AUT-06
	{"author_recording_max_s", Seconds, 30, 5, 120, 1},        // FR-AUT-11
	{"silence_threshold_dbfs", DBFS, -50, -80, -20, 1},        // D52, D175, FR-AUT-13
	{"silence_kept_s", Seconds, 0.1, 0, 1, 0.05},              // D175, FR-AUT-13
	{"loudness_lufs", LUFS, -19, -30, -10, 1},                 // D52, D175, FR-AUT-13
	{"magic_link_minutes", Minutes, 15, 5, 120, 1},            // D53, FR-ACC-04; at least 5, a mailbox can be slow
	{"recovery_link_minutes", Minutes, 15, 5, 120, 1},         // D76, FR-ACC-20
	{"invitation_days", Days, 7, 1, 30, 1},                    // D53, FR-ACC-11
	{"sign_in_per_hour", PerHour, 5, 1, 100, 1},               // D53, FR-ACC-05
	{"transcriptions_max", Count, 2, 1, 16, 1},                // D73
	{"transcription_queue_timeout_s", Seconds, 30, 5, 300, 1}, // D73
	{"tts_jobs_max", Count, 1, 1, 8, 1},                       // D117
	{"tts_retries", Count, 1, 0, 5, 1},                        // D94, NFR-REL-02
	{"tts_poll_s", Seconds, 2, 1, 30, 1},                      // D85
	{"external_timeout_s", Seconds, 60, 5, 600, 1},            // D118
	{"upload_max_mb", Megabytes, 5, 1, 50, 1},                 // D94
}

// Params holds a value for every parameter in ParamList.
type Params struct {
	values map[string]float64
}

// DefaultParams returns every parameter at its default.
func DefaultParams() Params {
	return paramsFrom(nil)
}

// paramsFrom takes the stored values that are valid, and the default for
// the others.
func paramsFrom(stored map[string]float64) Params {
	p := Params{values: map[string]float64{}}
	for _, d := range ParamList {
		v, ok := stored[d.Key]
		if !ok || d.check(v) != "" {
			v = d.Default
		}
		p.values[d.Key] = v
	}
	return p
}

// Value returns a parameter's value by key.
func (p Params) Value(key string) float64 {
	return p.values[key]
}

// FieldError is an invalid form field: Key is the message key, and Min,
// Max and Step fill its placeholders, if it has them.
type FieldError struct {
	Field          string
	Key            string
	Min, Max, Step string
}

// ParseParams reads the parameters from form values, by key. It returns the
// errors by key; Params is valid only when there are none.
func ParseParams(form map[string]string) (Params, map[string]FieldError) {
	p := Params{values: map[string]float64{}}
	errs := map[string]FieldError{}
	for _, d := range ParamList {
		raw := strings.TrimSpace(strings.ReplaceAll(form[d.Key], ",", ".")) // "0,5" in Italian
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			errs[d.Key] = d.fieldError("settings.error.number")
			continue
		}
		if key := d.check(v); key != "" {
			errs[d.Key] = d.fieldError(key)
			continue
		}
		p.values[d.Key] = v
	}
	// Rules between parameters.
	if _, ok := errs["recording_min_s"]; !ok && p.values["recording_min_s"] >= p.values["recording_max_floor_s"] {
		errs["recording_min_s"] = FieldError{Field: "recording_min_s", Key: "settings.error.min_below_floor"}
	}
	if _, ok := errs["score_red_max_pct"]; !ok && p.values["score_red_max_pct"] >= p.values["score_yellow_max_pct"] {
		errs["score_red_max_pct"] = FieldError{Field: "score_red_max_pct", Key: "settings.error.red_below_yellow"}
	}
	return p, errs
}

// check returns the message key of what is wrong with v, or "".
func (d Param) check(v float64) string {
	switch {
	case math.IsNaN(v) || v < d.Min || v > d.Max:
		return "settings.error.range"
	case !onStep(v, d.Step):
		return "settings.error.step"
	}
	return ""
}

func (d Param) fieldError(key string) FieldError {
	return FieldError{Field: d.Key, Key: key,
		Min: FormatNumber(d.Min), Max: FormatNumber(d.Max), Step: FormatNumber(d.Step)}
}

// onStep reports whether v is a whole number of steps.
func onStep(v, step float64) bool {
	n := v / step
	return math.Abs(n-math.Round(n)) < 1e-9
}

// FormatNumber writes a parameter value as a form field takes it, e.g.
// "0.75" or "30".
func FormatNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// Typed accessors, for the code that uses the parameters. Each reads the
// current value, so a change takes effect at once.

func (p Params) seconds(key string) time.Duration {
	return time.Duration(p.values[key] * float64(time.Second))
}

func (p Params) int(key string) int {
	return int(p.values[key])
}

// RecordingMaxFactor: a learner recording may last this many times the
// reference audio (D33).
func (p Params) RecordingMaxFactor() float64 { return p.values["recording_max_factor"] }

// RecordingMaxFloor: the max length of a learner recording is at least
// this (D133).
func (p Params) RecordingMaxFloor() time.Duration { return p.seconds("recording_max_floor_s") }

// RecordingMin: a shorter learner recording is "too short" (FR-PRA-09).
func (p Params) RecordingMin() time.Duration { return p.seconds("recording_min_s") }

// SlowSpeed is the playback rate of slow playback (FR-PRA-05).
func (p Params) SlowSpeed() float64 { return p.values["slow_speed"] }

// ScoreRedMax and ScoreYellowMax are the score colour thresholds, in
// percent: red up to the first, yellow up to the second, green above
// (FR-SCO-09).
func (p Params) ScoreRedMax() int    { return p.int("score_red_max_pct") }
func (p Params) ScoreYellowMax() int { return p.int("score_yellow_max_pct") }

// LearnerInactivityMonths: learners inactive this long are deleted
// (FR-LRN-11).
func (p Params) LearnerInactivityMonths() int { return p.int("learner_inactivity_months") }

// LearnerCookieMonths is the learner cookie's lifetime (FR-LRN-04).
func (p Params) LearnerCookieMonths() int { return p.int("learner_cookie_months") }

// NicknameMin and NicknameMax are the nickname length limits, in
// characters (FR-LRN-07).
func (p Params) NicknameMin() int { return p.int("nickname_min_chars") }
func (p Params) NicknameMax() int { return p.int("nickname_max_chars") }

// SessionLifetime is how long an account session lasts after its last use
// (FR-ACC-09, D141).
func (p Params) SessionLifetime() time.Duration {
	return time.Duration(p.int("session_lifetime_days")) * 24 * time.Hour
}

// LangCookieMonths is the language cookie's lifetime (FR-I18N-04).
func (p Params) LangCookieMonths() int { return p.int("lang_cookie_months") }

// TitleMax, DescriptionMax and SegmentTextMax are length limits, in
// characters (FR-AUT-03, 06).
func (p Params) TitleMax() int       { return p.int("title_max_chars") }
func (p Params) DescriptionMax() int { return p.int("description_max_chars") }
func (p Params) SegmentTextMax() int { return p.int("segment_text_max_chars") }

// SegmentsMax is the most segments an exercise may have (FR-AUT-06).
func (p Params) SegmentsMax() int { return p.int("segments_max") }

// AuthorRecordingMax is the longest author recording (FR-AUT-11).
func (p Params) AuthorRecordingMax() time.Duration { return p.seconds("author_recording_max_s") }

// SilenceThreshold: reference audio quieter than this, in dBFS, is
// silence, trimmed at both ends (D52).
func (p Params) SilenceThreshold() float64 { return p.values["silence_threshold_dbfs"] }

// SilenceKept is how much of the trimmed silence stays at each end of
// reference audio (D175).
func (p Params) SilenceKept() time.Duration { return p.seconds("silence_kept_s") }

// Loudness is the loudness of reference audio, in LUFS (D52).
func (p Params) Loudness() float64 { return p.values["loudness_lufs"] }

// MagicLinkValidity, RecoveryLinkValidity and InvitationValidity are how
// long sign-in links work (FR-ACC-04, 11, 20).
func (p Params) MagicLinkValidity() time.Duration {
	return time.Duration(p.int("magic_link_minutes")) * time.Minute
}
func (p Params) RecoveryLinkValidity() time.Duration {
	return time.Duration(p.int("recovery_link_minutes")) * time.Minute
}
func (p Params) InvitationValidity() time.Duration {
	return time.Duration(p.int("invitation_days")) * 24 * time.Hour
}

// SignInPerHour is the most sign-in requests per hour, per email and per
// IP address (FR-ACC-05).
func (p Params) SignInPerHour() int { return p.int("sign_in_per_hour") }

// TranscriptionsMax and TranscriptionQueueTimeout bound the transcription
// queue (D73).
func (p Params) TranscriptionsMax() int { return p.int("transcriptions_max") }
func (p Params) TranscriptionQueueTimeout() time.Duration {
	return p.seconds("transcription_queue_timeout_s")
}

// TTSJobsMax is the most TTS jobs at once (D117).
func (p Params) TTSJobsMax() int { return p.int("tts_jobs_max") }

// TTSRetries is how many times a failed TTS job is retried (D94).
func (p Params) TTSRetries() int { return p.int("tts_retries") }

// TTSPollInterval is how often the author's page asks for the TTS status
// (D85).
func (p Params) TTSPollInterval() time.Duration { return p.seconds("tts_poll_s") }

// ExternalTimeout bounds every call to STT, TTS, ffmpeg and SMTP (D118).
func (p Params) ExternalTimeout() time.Duration { return p.seconds("external_timeout_s") }

// UploadMax is the largest recording upload, in bytes (D94).
func (p Params) UploadMax() int64 { return int64(p.int("upload_max_mb")) << 20 }
