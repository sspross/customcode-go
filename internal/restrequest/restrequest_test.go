package restrequest_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/restrequest"
)

const maxBodyBytes = 64

func answerOf(handle http.HandlerFunc, method, target, body string) (status int, answered string) {
	recorder := httptest.NewRecorder()
	handle(recorder, httptest.NewRequest(method, target, strings.NewReader(body)))
	return recorder.Code, recorder.Body.String()
}

func assertAnswer(t *testing.T, status int, answered string, wantStatus int, want string) {
	t.Helper()
	if status != wantStatus || answered != want+"\n" {
		t.Fatalf("answer = %d %s; want %d %s", status, answered, wantStatus, want)
	}
}

func TestARefusalIsAnsweredWithItsStatusAndDetailEvenWhenWrapped(t *testing.T) {
	refused := fmt.Errorf("rename: %w", restrequest.Refusal{Status: http.StatusConflict, Detail: "That name is taken."})

	status, answered := answerOf(func(writer http.ResponseWriter, request *http.Request) {
		restrequest.WriteFailure(writer, request, refused)
	}, "POST", "/", "")

	assertAnswer(t, status, answered, 409, `{"detail":"That name is taken."}`)
}

func TestAnyOtherFailureIsA500ThatNamesNothing(t *testing.T) {
	status, answered := answerOf(func(writer http.ResponseWriter, request *http.Request) {
		restrequest.WriteFailure(writer, request, errors.New("disk full at /var/lib"))
	}, "POST", "/", "")

	if status != 500 || strings.Contains(answered, "disk full") {
		t.Fatalf("answer = %d %s; want a 500 without the error's text", status, answered)
	}
}

func TestAPathIDThatIsNoIntegerIsA422NamingThePathSegment(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /things/{thing_id}", func(writer http.ResponseWriter, request *http.Request) {
		if id, isValid := restrequest.PathID(writer, request, "thing_id"); isValid {
			_, _ = fmt.Fprintf(writer, "%d\n", id)
		}
	})

	status, answered := answerOf(mux.ServeHTTP, "GET", "/things/seven", "")
	assertAnswer(t, status, answered, 422,
		`{"detail":[{"type":"int_parsing","loc":["path","thing_id"],"msg":"Input should be a valid integer, unable to parse string as an integer"}]}`)

	status, answered = answerOf(mux.ServeHTTP, "GET", "/things/7", "")
	assertAnswer(t, status, answered, 200, "7")
}

func TestAnAbsentQueryIDIsValidAndNil(t *testing.T) {
	handle := func(writer http.ResponseWriter, request *http.Request) {
		if id, isValid := restrequest.QueryID(writer, request, "project_id"); isValid {
			_, _ = fmt.Fprintf(writer, "%t\n", id == nil)
		}
	}

	status, answered := answerOf(handle, "GET", "/", "")
	assertAnswer(t, status, answered, 200, "true")

	status, answered = answerOf(handle, "GET", "/?project_id=x", "")
	assertAnswer(t, status, answered, 422,
		`{"detail":[{"type":"int_parsing","loc":["query","project_id"],"msg":"Input should be a valid integer, unable to parse string as an integer"}]}`)
}

func readingNameAndNote(writer http.ResponseWriter, request *http.Request) {
	body, isValid := restrequest.ReadBody(writer, request, maxBodyBytes, restrequest.BodyLocation, restrequest.PayloadLocation)
	if !isValid {
		return
	}
	name := body.BoundedText("name", true, 1, 5)
	note, _ := body.Text("note", false)
	if body.Refused(writer) {
		return
	}
	_, _ = fmt.Fprintf(writer, "%s|%s\n", name, note)
}

func TestABodyIsReadFieldByFieldAndEveryFindingIsAnsweredAtOnce(t *testing.T) {
	answers := map[string]struct {
		status int
		want   string
	}{
		`{"name":"vm","note":"spare"}`: {200, "vm|spare"},
		`{"name":"vm"}`:                {200, "vm|"},
		`{"name":`:                     {400, `{"detail":"Cannot parse request body"}`},
		`[1]`: {422, `{"detail":[{"type":"model_attributes_type","loc":["body","payload"],` +
			`"msg":"Input should be a valid dictionary or object to extract fields from"}]}`},
		`{"note":null}`: {422, `{"detail":[{"type":"missing","loc":["body","payload","name"],"msg":"Field required"},` +
			`{"type":"string_type","loc":["body","payload","note"],"msg":"Input should be a valid string"}]}`},
		`{"name":""}`: {422, `{"detail":[{"type":"string_too_short","loc":["body","payload","name"],` +
			`"msg":"String should have at least 1 character"}]}`},
		`{"name":"laptop"}`: {422, `{"detail":[{"type":"string_too_long","loc":["body","payload","name"],` +
			`"msg":"String should have at most 5 characters"}]}`},
		`{"name":"vm","note":"` + strings.Repeat("x", maxBodyBytes) + `"}`: {400, `{"detail":"Cannot parse request body"}`},
	}
	for sent, want := range answers {
		status, answered := answerOf(readingNameAndNote, "POST", "/", sent)
		assertAnswer(t, status, answered, want.status, want.want)
	}
}

func TestAFindingOfAnInputCarriesTheInputsLocationFirst(t *testing.T) {
	status, answered := answerOf(func(writer http.ResponseWriter, _ *http.Request) {
		given := restrequest.NewInput(restrequest.QueryLocation)
		given.Missing("path")
		given.Found("literal_error", "'x' is not a section", "section", 0)
		given.Refused(writer)
	}, "GET", "/", "")

	assertAnswer(t, status, answered, 422, `{"detail":[{"type":"missing","loc":["query","path"],"msg":"Field required"},`+
		`{"type":"literal_error","loc":["query","section",0],"msg":"'x' is not a section"}]}`)
}
