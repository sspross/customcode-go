package workspace

import (
	"encoding/json"
	"net/http"
	"regexp"

	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/restrequest"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/terminal"
	"github.com/sspross/customcode-go/internal/terminaltoken"
)

const (
	maxBodyBytes          = 1 << 20
	colorPattern          = `^(#[0-9a-fA-F]{6})?$`
	maxNameCharacters     = 200
	maxRemoteDirCharacter = 1024
)

var colorExpression = regexp.MustCompile(colorPattern)

type handlers struct {
	store *store.Store
	url   string
	hub   *outposthub.Hub

	outpostEndpoints []string

	terminals *terminal.Registry
	tokens    *terminaltoken.Index
}

type bodyFields struct {
	*restrequest.Body
}

func readBody(writer http.ResponseWriter, request *http.Request) (body *bodyFields, isValid bool) {
	read, isValid := restrequest.ReadBody(writer, request, maxBodyBytes, restrequest.BodyLocation, restrequest.PayloadLocation)
	if !isValid {
		return nil, false
	}
	return &bodyFields{Body: read}, true
}

func (b *bodyFields) requiredText(name string, maxCharacters int) string {
	return b.BoundedText(name, true, 1, maxCharacters)
}

func (b *bodyFields) color() (color string, sent bool) {
	const name = "color"
	if _, sent := b.Field(name); !sent {
		return "", false
	}
	color, isText := b.Text(name, false)
	if isText && !colorExpression.MatchString(color) {
		b.Found("string_pattern_mismatch", "String should match pattern '"+colorPattern+"'", name)
	}
	return color, true
}

func (b *bodyFields) pinned() (pinned, sent bool) {
	const name = "pinned"
	raw, sent := b.Field(name)
	if !sent {
		return false, false
	}
	if err := json.Unmarshal(raw, &pinned); err != nil || restrequest.IsNull(raw) {
		b.Found("bool_type", "Input should be a valid boolean", name)
	}
	return pinned, true
}

func (b *bodyFields) machineID() (machineID *int, sent bool) {
	const name = "machine_id"
	raw, sent := b.Field(name)
	if !sent || restrequest.IsNull(raw) {
		return nil, sent
	}
	var id int
	if err := json.Unmarshal(raw, &id); err != nil {
		b.Found("int_type", restrequest.IntegerTypeMessage, name)
		return nil, true
	}
	return &id, true
}
