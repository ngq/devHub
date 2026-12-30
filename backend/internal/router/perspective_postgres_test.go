package router

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func perspectiveDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("DEVHUB_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set DEVHUB_TEST_POSTGRES_DSN to a migrated, isolated PostgreSQL database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	return db
}

func perspectiveAccount(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var id int64
	if err := db.Raw(`INSERT INTO sys_users(username, password) VALUES (?, '!') RETURNING id`, uuid.NewString()).Row().Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

type perspectiveGroup struct {
	roles   []any
	primary any
}

func (g perspectiveGroup) fixedPatch(t *testing.T, revision int) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"expected_revision": revision, "selected_perspectives": g.roles, "primary_perspective": g.primary,
		"startup_mode": "fixed", "default_perspectives": g.roles, "default_primary": g.primary,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// Compare the full wire record, including null vs absent fields and [] vs null.
func checkPreferences(t *testing.T, rec *httptest.ResponseRecorder, selected perspectiveGroup, mode string, defaults perspectiveGroup, completed bool, revision int) {
	t.Helper()
	var out struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"selected_perspectives": selected.roles, "primary_perspective": selected.primary,
		"startup_mode": mode, "default_perspectives": defaults.roles, "default_primary": defaults.primary,
		"onboarding_completed": completed, "revision": float64(revision),
	}
	if !reflect.DeepEqual(out.Data, want) {
		t.Fatalf("got %s, want %+v", rec.Body, want)
	}
}

func TestPerspectivePostgresPartialUpdates(t *testing.T) {
	tx := perspectiveDB(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	data := (&datainfra.Data{}).WithTx(tx)
	first, second := perspectiveAccount(t, tx), perspectiveAccount(t, tx)
	a := perspectiveLogin(t, data, first, "admin")
	b := perspectiveLogin(t, data, second, "viewer")
	read := func(s perspectiveSession) *httptest.ResponseRecorder {
		return s.expect(t, "GET", perspectivePath, "", http.StatusOK)
	}
	save := func(body string) *httptest.ResponseRecorder {
		return a.expect(t, "POST", perspectivePath, body, http.StatusOK)
	}
	all := perspectiveGroup{[]any{}, nil}
	active := perspectiveGroup{[]any{"qa", "product", "backend"}, "backend"}
	fixed := perspectiveGroup{[]any{"designer", "architect"}, "designer"}
	checkPreferences(t, read(a), all, "last", all, false, 0)
	a.expect(t, "POST", perspectivePath, active.fixedPatch(t, 1), http.StatusConflict)
	a.expect(t, "POST", perspectivePath, fmt.Sprintf(`{"expected_revision":0,"user_id":%d,"selected_perspectives":[],"primary_perspective":null}`, second), http.StatusBadRequest)
	var n int64
	if err := tx.Table("dh_user_perspective").Where("user_id IN (?, ?)", first, second).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("GET or rejected POST created preferences: rows=%d err=%v", n, err)
	}
	checkPreferences(t, save(`{"expected_revision":0,"selected_perspectives":["qa","product","backend"],"primary_perspective":"backend"}`), active, "last", all, false, 1)
	checkPreferences(t, save(`{"expected_revision":1,"startup_mode":"fixed","default_perspectives":["designer","architect"],"default_primary":"designer"}`), active, "fixed", fixed, false, 2)
	checkPreferences(t, save(`{"expected_revision":2,"onboarding_completed":true}`), active, "fixed", fixed, true, 3)
	checkPreferences(t, read(b), all, "last", all, false, 0)
	checkPreferences(t, b.expect(t, "POST", perspectivePath, `{"expected_revision":0,"startup_mode":"fixed","default_perspectives":[],"default_primary":null}`, http.StatusOK), all, "fixed", all, false, 1)
	for _, body := range []string{
		`{"expected_revision":3,"selected_perspectives":["qa"],"primary_perspective":"backend"}`,
		`{"expected_revision":3,"selected_perspectives":[],"primary_perspective":null,"startup_mode":"fixed"}`,
		`{"expected_revision":3,"startup_mode":"last","default_perspectives":["qa"],"default_primary":"qa"}`,
		`{"expected_revision":3,"startup_mode":"fixed","default_perspectives":["qa","qa"],"default_primary":"qa"}`,
	} {
		a.expect(t, "POST", perspectivePath, body, http.StatusBadRequest)
	}
	checkPreferences(t, read(a), active, "fixed", fixed, true, 3)
	checkPreferences(t, save(`{"expected_revision":3,"selected_perspectives":[],"primary_perspective":null,"onboarding_completed":false}`), all, "fixed", fixed, true, 4)
	checkPreferences(t, save(`{"expected_revision":4,"startup_mode":"last","default_perspectives":[],"default_primary":null}`), all, "last", all, true, 5)
	a.expect(t, "POST", perspectivePath, active.fixedPatch(t, 4), http.StatusConflict)
	checkPreferences(t, read(a), all, "last", all, true, 5)
	checkPreferences(t, read(b), all, "fixed", all, false, 1)
}

func TestPerspectivePostgresConcurrentCAS(t *testing.T) {
	// Independent requests need separate connections and a committed user.
	db := perspectiveDB(t)
	id := perspectiveAccount(t, db)
	defer func() {
		if err := db.Exec(`DELETE FROM sys_users WHERE id = ?`, id).Error; err != nil {
			t.Error(err)
		}
	}()
	s := perspectiveLogin(t, (&datainfra.Data{}).WithTx(db), id, "viewer")
	for rev, choices := range [][2]perspectiveGroup{
		{{[]any{"qa", "product"}, "qa"}, {[]any{"backend", "manager"}, "manager"}},
		{{[]any{"architect", "frontend"}, "frontend"}, {[]any{}, nil}},
	} {
		start := make(chan struct{})
		var results [2]*httptest.ResponseRecorder
		done := make(chan struct{}, 2)
		for i, choice := range choices {
			body := choice.fixedPatch(t, rev)
			go func() {
				<-start
				results[i] = s.request("POST", perspectivePath, body)
				done <- struct{}{}
			}()
		}
		close(start)
		<-done
		<-done
		winner := 0
		if results[0].Code == http.StatusConflict {
			winner = 1
		}
		if results[winner].Code != http.StatusOK || results[1-winner].Code != http.StatusConflict {
			t.Fatalf("revision %d: expected one 200 and one 409, got %d %s and %d %s", rev, results[0].Code, results[0].Body, results[1].Code, results[1].Body)
		}
		checkPreferences(t, results[winner], choices[winner], "fixed", choices[winner], false, rev+1)
		checkPreferences(t, s.expect(t, "GET", perspectivePath, "", http.StatusOK), choices[winner], "fixed", choices[winner], false, rev+1)
	}
}

func TestPerspectivePostgresDocumentPermissions(t *testing.T) {
	tx := perspectiveDB(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	data := (&datainfra.Data{}).WithTx(tx)
	owner, viewer := perspectiveAccount(t, tx), perspectiveAccount(t, tx)
	space, doc := uuid.NewString(), uuid.NewString()
	exec := func(query string, args ...any) {
		t.Helper()
		if err := tx.Exec(query, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO dh_workspace(id, name) VALUES (?, ?)`, space, space)
	exec(`INSERT INTO dh_document(id, workspace_id, owner_id, kind, title, markdown) VALUES (?, ?, ?, 'doc', 'Review', 'Example')`, doc, space, fmt.Sprintf("u:%d", owner))
	exec(`INSERT INTO dh_doc_member(doc_id, user_id, role) VALUES (?, ?, 'viewer')`, doc, fmt.Sprintf("u:%d", viewer))
	a := perspectiveLogin(t, data, owner, "admin")
	b := perspectiveLogin(t, data, viewer, "viewer")
	path := "/api/v1/devhub/docs/" + doc
	const manual = `{"action":"manual","rev":0,"selection":"Example","instruction":"Why?"}`
	const delivery = `{"expect_rev":0,"source_rev":0}`
	checkAccess := func() {
		t.Helper()
		a.expect(t, "POST", path+"/assist", manual, http.StatusOK)
		b.expect(t, "GET", path, "", http.StatusOK)
		b.expect(t, "GET", "/api/v1/users", "", http.StatusForbidden)
		b.expect(t, "POST", path+"/update", `{"action":"rename","previous":"Review","value":"Changed"}`, http.StatusForbidden)
		b.expect(t, "POST", path+"/reviews", `{"kind":"comment","body":"Question"}`, http.StatusForbidden)
		for _, action := range []string{"publish", "freeze", "advance", "acceptance"} {
			b.expect(t, "POST", path+"/"+action, delivery, http.StatusForbidden)
		}
		b.expect(t, "POST", path+"/assist", manual, http.StatusForbidden)
		b.expect(t, "POST", path+"/assist/transfer", `{"action":"manual","target":"clarification","title":"Question","markdown":"Why?","rev":0}`, http.StatusForbidden)
	}
	raw, err := os.ReadFile("../module/iam/testdata/perspectives.json")
	if err != nil {
		t.Fatal(err)
	}
	var ids []any
	if err := json.Unmarshal(raw, &ids); err != nil {
		t.Fatal(err)
	}
	choices := []perspectiveGroup{{[]any{}, nil}}
	for _, id := range ids {
		choices = append(choices, perspectiveGroup{[]any{id}, id})
	}
	choices = append(choices, perspectiveGroup{ids, "manager"})
	checkAccess()
	for rev, choice := range choices {
		body := choice.fixedPatch(t, rev)
		for _, s := range []perspectiveSession{a, b} {
			checkPreferences(t, s.expect(t, "POST", perspectivePath, body, http.StatusOK), choice, "fixed", choice, false, rev+1)
		}
		checkAccess()
	}
}
