package wire_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func assertGolden(t *testing.T, want wire.Message) {
	t.Helper()
	golden, err := os.ReadFile(filepath.Join("testdata", want.Type()+".json"))
	if err != nil {
		t.Fatalf("read golden file: %v", err)
	}
	decoded, err := wire.Decode(golden)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !reflect.DeepEqual(decoded, want) {
		t.Errorf("decoded = %#v, want %#v", decoded, want)
	}
	encoded, err := wire.Encode(want)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if string(encoded)+"\n" != string(golden) {
		t.Errorf("encoded = %s, want %s", encoded, golden)
	}
}

func TestEveryKnownTypeHasAGoldenFileAndEveryGoldenFileAKnownType(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "*.json"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	var goldenTypes []string
	for _, path := range paths {
		goldenTypes = append(goldenTypes, strings.TrimSuffix(filepath.Base(path), ".json"))
	}
	slices.Sort(goldenTypes)
	if known := wire.KnownTypes(); !slices.Equal(known, goldenTypes) {
		t.Errorf("known types = %v, golden files = %v", known, goldenTypes)
	}
}

func TestEveryGoldenFileRoundTripsByteForByte(t *testing.T) {
	for _, messageType := range wire.KnownTypes() {
		golden, err := os.ReadFile(filepath.Join("testdata", messageType+".json"))
		if err != nil {
			t.Fatalf("read golden file: %v", err)
		}
		decoded, err := wire.Decode(golden)
		if err != nil {
			t.Fatalf("Decode %s: %v", messageType, err)
		}
		if decoded.Type() != messageType {
			t.Errorf("%s.json decoded to type %q", messageType, decoded.Type())
		}
		encoded, err := wire.Encode(decoded)
		if err != nil {
			t.Fatalf("Encode %s: %v", messageType, err)
		}
		if string(encoded)+"\n" != string(golden) {
			t.Errorf("%s re-encoded = %s, want %s", messageType, encoded, golden)
		}
	}
}

func TestDecodeYieldsUnknownForATypeItDoesNotKnow(t *testing.T) {
	decoded, err := wire.Decode([]byte(`{"type":"teleport","terminal_id":7}`))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if want := (wire.Unknown{TypeName: "teleport"}); decoded != want {
		t.Errorf("decoded = %#v, want %#v", decoded, want)
	}
}

func TestDecodeYieldsUnknownForAnObjectWithoutAStringType(t *testing.T) {
	for _, text := range []string{`{}`, `{"terminal_id":7}`, `{"type":7}`, `{"type":null}`} {
		decoded, err := wire.Decode([]byte(text))
		if err != nil {
			t.Fatalf("Decode(%s): %v", text, err)
		}
		if want := (wire.Unknown{}); decoded != want {
			t.Errorf("Decode(%s) = %#v, want %#v", text, decoded, want)
		}
	}
}

func TestDecodeRejectsMalformedJSONAndNonObjects(t *testing.T) {
	for _, text := range []string{
		``, `{`, `{"type":"ping"`, `not json`, `{"type":"ping"} trailing`,
		`null`, `[]`, `[{"type":"ping"}]`, `"ping"`, `7`, `true`,
	} {
		decoded, err := wire.Decode([]byte(text))
		if !errors.Is(err, wire.ErrMalformed) {
			t.Errorf("Decode(%q) = %#v, %v, want ErrMalformed", text, decoded, err)
		}
	}
}

func TestDecodeReportsAKnownMessageWhoseFieldsDoNotFitAsInvalidNotMalformed(t *testing.T) {
	_, err := wire.Decode([]byte(`{"type":"kill","terminal_id":"seven"}`))
	if !errors.Is(err, wire.ErrInvalidMessage) {
		t.Fatalf("error = %v, want ErrInvalidMessage", err)
	}
	if errors.Is(err, wire.ErrMalformed) {
		t.Errorf("error = %v, must not be ErrMalformed", err)
	}
}

func TestDecodeIgnoresUnknownFieldsInAKnownMessage(t *testing.T) {
	decoded, err := wire.Decode([]byte(`{"type":"kill","terminal_id":7,"signal":"TERM","nested":{"a":[1]}}`))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if want := (wire.Kill{TerminalID: 7}); decoded != want {
		t.Errorf("decoded = %#v, want %#v", decoded, want)
	}
}

func TestDecodeReadsTheTypeWhereverItStandsInTheObject(t *testing.T) {
	decoded, err := wire.Decode([]byte(` { "terminal_id" : 7 , "type" : "kill" } `))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if want := (wire.Kill{TerminalID: 7}); decoded != want {
		t.Errorf("decoded = %#v, want %#v", decoded, want)
	}
}

func TestEncodeWritesAMessageWithoutFieldsAsItsTypeAlone(t *testing.T) {
	encoded, err := wire.Encode(wire.Unknown{TypeName: "teleport"})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if string(encoded) != `{"type":"teleport"}` {
		t.Errorf("encoded = %s", encoded)
	}
}
