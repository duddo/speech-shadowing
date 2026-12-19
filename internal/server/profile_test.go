package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// learnerForm sends a form as a learner, with htmx or not.
func learnerForm(h http.Handler, path string, learner *http.Cookie, form url.Values, htmx bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if htmx {
		r.Header.Set("HX-Request", "true")
	}
	if learner != nil {
		r.AddCookie(learner)
	}
	return send(h, r)
}

// TestLearnerPagesNeedLearner: without a learner, the pages go to the home
// page and the actions are refused (D192).
func TestLearnerPagesNeedLearner(t *testing.T) {
	h := newHandler(t)
	for _, path := range []string{"/me", "/me/forget"} {
		rec := visit(h, http.MethodGet, path)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
			t.Errorf("GET %s: status %d, Location %q; want 303 to /", path, rec.Code, rec.Header().Get("Location"))
		}
	}
	for _, path := range []string{"/me/nickname", "/me/forget"} {
		if rec := learnerForm(h, path, nil, url.Values{"nickname": {"Somebody"}}, false); rec.Code != http.StatusForbidden {
			t.Errorf("POST %s: status %d, want 403", path, rec.Code)
		}
	}
}

// TestOldProgressAddress: /progress, My progress's old address, goes to
// /me (D195).
func TestOldProgressAddress(t *testing.T) {
	rec := visit(newHandler(t), http.MethodGet, "/progress")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/me" {
		t.Errorf("status %d, Location %q; want 301 to /me", rec.Code, rec.Header().Get("Location"))
	}
}

// TestProgressPage checks My progress (S5): the exercise score, the
// labels of unpublished and deleted exercises, and a link only to what
// can be practised (FR-PRG-04…06).
func TestProgressPage(t *testing.T) {
	a, h, stt, _ := newPracticeApp(t)
	learner := startLearner(t, h, practiceExercise(t, a.db, true, "Hello."))
	if body := visit(h, http.MethodGet, "/me", learner).Body.String(); !strings.Contains(body, "You haven&#39;t practised any exercise yet.") {
		t.Errorf("no attempts: the page lacks the empty state:\n%s", body)
	}

	ids := map[string]int64{}
	for _, title := range []string{"Published", "Unpublished", "Deleted"} {
		id := practiceExercise(t, a.db, true, "One two three four.", "Five six.")
		if _, err := a.db.Exec(`UPDATE exercises SET title = ? WHERE id = ?`, title, id); err != nil {
			t.Fatal(err)
		}
		stt.text = "one two three"
		send(h, takeRequest(fmt.Sprintf("/exercises/%d/segments/1/attempts", id), "take", learner))
		ids[title] = id
	}
	if _, err := a.db.Exec(`UPDATE exercises SET status = 'draft' WHERE id = ?`, ids["Unpublished"]); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`DELETE FROM exercises WHERE id = ?`, ids["Deleted"]); err != nil {
		t.Fatal(err)
	}

	rec := visit(h, http.MethodGet, "/me", learner)
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	for _, want := range []string{
		fmt.Sprintf(`<a href="/exercises/%d">Published</a>`, ids["Published"]),
		"currently unavailable",
		"no longer available",
		"37 %", "1 / 2 attempted", // (0.75 + 0) / 2
		"75 %", "1 attempt",
		"One two three four.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %q:\n%s", want, body)
		}
	}
	for _, unwanted := range []string{
		fmt.Sprintf(`href="/exercises/%d"`, ids["Unpublished"]),
		fmt.Sprintf(`href="/exercises/%d"`, ids["Deleted"]),
	} {
		if strings.Contains(body, unwanted) {
			t.Errorf("the page links what can't be opened: %q", unwanted)
		}
	}
	// The most recently practised first (FR-PRG-01).
	if strings.Index(body, ">Deleted<") > strings.Index(body, ">Published<") {
		t.Error("exercises not in the order of the latest attempt")
	}
}

// TestChangeNickname checks the nickname form (S5, FR-LRN-07…09): its
// errors, and the change, with htmx and without.
func TestChangeNickname(t *testing.T) {
	a, h, _, _ := newPracticeApp(t)
	id := practiceExercise(t, a.db, true, "Hello.")
	learner := startLearner(t, h, id)
	other := startLearner(t, h, id)
	if rec := learnerForm(h, "/me/nickname", other, url.Values{"nickname": {"Taken Name"}}, false); rec.Code != http.StatusSeeOther {
		t.Fatalf("the other learner's change: status %d", rec.Code)
	}

	if body := visit(h, http.MethodGet, "/me", learner).Body.String(); !strings.Contains(body, "Don&#39;t use your real name.") {
		t.Errorf("My progress lacks the real-name hint (D155):\n%s", body)
	}
	for _, tt := range []struct {
		nickname, message string
	}{
		{"ab", "Use 3 to 20 characters."},
		{"Perché", "Use only letters without accents"},
		{"Big Shit", "This nickname isn&#39;t allowed."},
		{"Brutto Stronzo", "This nickname isn&#39;t allowed."},
		{"taken name", "This nickname is already in use."},
	} {
		for _, htmx := range []bool{true, false} {
			rec := learnerForm(h, "/me/nickname", learner, url.Values{"nickname": {tt.nickname}}, htmx)
			body := rec.Body.String()
			if rec.Code != http.StatusBadRequest || !strings.Contains(body, tt.message) {
				t.Errorf("%q (htmx %v): status %d; want 400 with %q:\n%s", tt.nickname, htmx, rec.Code, tt.message, body)
			}
			if htmx == strings.Contains(body, "<html") {
				t.Errorf("%q (htmx %v): a whole page is %v", tt.nickname, htmx, !htmx)
			}
		}
	}

	rec := learnerForm(h, "/me/nickname", learner, url.Values{"nickname": {"  Sky   Walker "}}, true)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `value="Sky Walker"`) || !strings.Contains(body, "Nickname saved.") {
		t.Errorf("htmx change: status %d; want the form with the new nickname:\n%s", rec.Code, body)
	}
	rec = learnerForm(h, "/me/nickname", learner, url.Values{"nickname": {"Moon Walker"}}, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/me?saved=1" {
		t.Errorf("change: status %d, Location %q; want 303 to /me?saved=1", rec.Code, rec.Header().Get("Location"))
	}
	body = visit(h, http.MethodGet, "/me?saved=1", learner).Body.String()
	if !strings.Contains(body, `value="Moon Walker"`) || !strings.Contains(body, "Nickname saved.") {
		t.Errorf("after the change, My progress lacks the new nickname or \"saved\":\n%s", body)
	}
}

// TestForgetMe follows T18's acceptance criterion: forget me leaves no row
// of that learner, clears the cookie, and the next visit starts as a new
// learner (FR-LRN-10).
func TestForgetMe(t *testing.T) {
	a, h, stt, _ := newPracticeApp(t)
	id := practiceExercise(t, a.db, true, "Hello there.")
	learner := startLearner(t, h, id)
	stt.text = "hello there"
	send(h, takeRequest(fmt.Sprintf("/exercises/%d/segments/1/attempts", id), "take", learner))
	if n := attempts(t, a.db); n != 1 {
		t.Fatalf("%d attempts before, want 1", n)
	}

	if body := visit(h, http.MethodGet, "/me/forget", learner).Body.String(); !strings.Contains(body, "Delete everything") {
		t.Errorf("the confirmation page lacks its button:\n%s", body)
	}
	rec := learnerForm(h, "/me/forget", learner, nil, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Errorf("status %d, Location %q; want 303 to /", rec.Code, rec.Header().Get("Location"))
	}
	if c := learnerCookieOf(t, rec); c.MaxAge >= 0 {
		t.Errorf("learner cookie not cleared: %v", c)
	}
	var learners int
	if err := a.db.QueryRow(`SELECT count(*) FROM learners`).Scan(&learners); err != nil {
		t.Fatal(err)
	}
	if learners != 0 || attempts(t, a.db) != 0 {
		t.Errorf("left: %d learners, %d attempts; want none", learners, attempts(t, a.db))
	}
	// The old cookie is now a visitor's: My progress goes home.
	if rec := visit(h, http.MethodGet, "/me", learner); rec.Code != http.StatusSeeOther {
		t.Errorf("My progress with the old cookie: status %d, want 303", rec.Code)
	}
}
