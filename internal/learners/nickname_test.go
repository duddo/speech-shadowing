package learners

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestOffensive follows T18's acceptance criterion: offensive nicknames in
// both languages are refused (FR-LRN-08), as whole words, ignoring case
// and letter swaps (D191).
func TestOffensive(t *testing.T) {
	for _, tt := range []struct {
		nickname  string
		offensive bool
	}{
		// English and Italian, alone or as one word of several.
		{"shit", true},
		{"Shit", true},
		{"SHIT", true},
		{"BigShit", true},
		{"big shit", true},
		{"big_shit", true},
		{"big-shit", true},
		{"stronzo", true},
		{"Il Stronzo", true},
		{"MerdaBlu", true},
		{"XXXCazzo", true},
		// Letter swaps (FR-LRN-08): "1" for "i" or "l", "0" for "o", ...
		{"sh1t", true},
		{"str0nz0", true},
		{"cu1o", true},
		{"4ss", true},
		{"m3rda", true},
		// Digits after or between words.
		{"Shit42", true},
		{"Sh1t42", true},
		{"Otter42Merda", true},
		{"cazzo99", true},
		// Entries of several words, and an accented one.
		{"TestaDiCazzo", true},
		{"testa di cazzo", true},
		{"figlio_di_puttana", true},
		{"Pipi", true},
		{"GSpot", true},

		// Harmless words that contain a listed one (D191).
		{"BlueButterfly", false},
		{"SwiftRaccoon", false},
		{"WiseGazelle", false},
		{"CuriousOrca", false},
		{"Ballerina", false},
		{"Porcospino", false},
		{"Classic Rock", false},
		{"Cocktail", false},
		{"Scunthorpe", false},
		{"Analyst", false},
		{"Magnifica", false},
		{"Pescatore", false},
		{"Simona99", false},
		{"Topazio", false},
		{"BlueOtter42", false},
		// A listed word glued to another in one case passes: accepted
		// (D191).
		{"shitface", false},
	} {
		if got := Offensive(tt.nickname); got != tt.offensive {
			t.Errorf("Offensive(%q) = %v, want %v", tt.nickname, got, tt.offensive)
		}
	}
}

// TestAssignedNicknamesAllowed checks that every assigned nickname, with
// and without a suffix, could also be chosen: valid and not offensive.
func TestAssignedNicknamesAllowed(t *testing.T) {
	for _, adj := range adjectives {
		for _, animal := range animals {
			for _, name := range []string{adj + animal, adj + animal + "9999"} {
				if err := CheckNickname(name, 3, 20); err != nil {
					t.Errorf("%s: %v", name, err)
				}
			}
		}
	}
}

func TestCleanNickname(t *testing.T) {
	for in, want := range map[string]string{
		"BlueOtter":        "BlueOtter",
		"  Blue   Otter  ": "Blue Otter",
		"Blue Otter":       "Blue Otter",
		"Blue\tOtter":      "Blue\tOtter", // a tab isn't a space: refused later
		"   ":              "",
	} {
		if got := CleanNickname(in); got != want {
			t.Errorf("CleanNickname(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckNickname(t *testing.T) {
	for _, tt := range []struct {
		nickname string
		want     error
	}{
		{"Bob", nil},
		{"Blue Otter_2-b", nil},
		{"12345678901234567890", nil},
		{"Bo", ErrNicknameLength},
		{"123456789012345678901", ErrNicknameLength},
		{"Perché", ErrNicknameCharacters}, // ASCII letters only (D135)
		{"Blue.Otter", ErrNicknameCharacters},
		{"Blue\tOtter", ErrNicknameCharacters},
		{"<b>x</b>", ErrNicknameCharacters},
		{"Big Shit", ErrNicknameOffensive},
	} {
		if err := CheckNickname(tt.nickname, 3, 20); !errors.Is(err, tt.want) {
			t.Errorf("CheckNickname(%q) = %v, want %v", tt.nickname, err, tt.want)
		}
	}
}

// TestSetNickname checks that a nickname is cleaned and checked, and
// unique ignoring case (FR-LRN-07, 09).
func TestSetNickname(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0)
	alice, _, err := Create(ctx, db, now)
	if err != nil {
		t.Fatal(err)
	}
	bob, _, err := Create(ctx, db, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SetNickname(ctx, db, alice.ID, "  Sky   Walker ", 3, 20); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		id    int64
		typed string
		want  string
		err   error
	}{
		{bob.ID, "sky walker", "sky walker", ErrNicknameTaken}, // ignoring case
		{bob.ID, "x", "x", ErrNicknameLength},
		{bob.ID, "big shit", "big shit", ErrNicknameOffensive},
		{alice.ID, "SKY WALKER", "SKY WALKER", nil}, // her own, in another case
		{alice.ID, "SKY WALKER", "SKY WALKER", nil}, // unchanged
		{999, "Nobody", "Nobody", ErrNotFound},
	} {
		got, err := SetNickname(ctx, db, tt.id, tt.typed, 3, 20)
		if got != tt.want || !errors.Is(err, tt.err) {
			t.Errorf("SetNickname(%d, %q) = %q, %v; want %q, %v", tt.id, tt.typed, got, err, tt.want, tt.err)
		}
	}
	var nickname string
	if err := db.QueryRow(`SELECT nickname FROM learners WHERE id = ?`, alice.ID).Scan(&nickname); err != nil {
		t.Fatal(err)
	}
	if nickname != "SKY WALKER" {
		t.Errorf("nickname %q, want SKY WALKER", nickname)
	}
}

// TestForget follows T18's acceptance criterion: forget me leaves no row
// of the learner (FR-LRN-10), and nothing of anyone else goes.
func TestForget(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0)
	gone, _, err := Create(ctx, db, now)
	if err != nil {
		t.Fatal(err)
	}
	kept, _, err := Create(ctx, db, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO accounts (id, email, role, status, created_at) VALUES (1, 'a@example.org', 'admin', 'active', 0)`,
		`INSERT INTO exercises (id, author_id, title, voice, status, created_at, updated_at) VALUES (1, 1, 'T', 'en-GB-f', 'published', 0, 0)`,
		`INSERT INTO segments (id, exercise_id, position, text, audio_source, audio_status) VALUES (1, 1, 1, 'Hi.', 'tts', 'ready')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int64{gone.ID, gone.ID, kept.ID} {
		if _, err := db.Exec(`INSERT INTO attempts (learner_id, exercise_id, segment_id, exercise_title, segment_text, score, created_at)
			VALUES (?, 1, 1, 'T', 'Hi.', 0.5, 0)`, id); err != nil {
			t.Fatal(err)
		}
	}

	if err := Forget(ctx, db, gone.ID); err != nil {
		t.Fatal(err)
	}
	count := func(query string, args ...any) int {
		var n int
		if err := db.QueryRow(query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM learners WHERE id = ?`, gone.ID); n != 0 {
		t.Errorf("%d learner rows left, want 0", n)
	}
	if n := count(`SELECT count(*) FROM attempts WHERE learner_id = ?`, gone.ID); n != 0 {
		t.Errorf("%d attempt rows left, want 0", n)
	}
	if n := count(`SELECT count(*) FROM attempts WHERE learner_id = ?`, kept.ID); n != 1 {
		t.Errorf("the other learner has %d attempts, want 1", n)
	}
}
