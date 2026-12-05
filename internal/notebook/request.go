package notebook

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/restrequest"
)

const (
	maxBodyBytes       = 1 << 20
	maxTitleCharacters = 200
	maxBodyCharacters  = 100_000
)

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

func (b *bodyFields) itemType() api.Type {
	const name = "type"
	raw, sent := b.Required(name)
	if !sent {
		return ""
	}
	var given string
	_ = json.Unmarshal(raw, &given)
	switch itemType := api.Type(given); itemType {
	case api.TypeTodo, api.TypePrompt:
		return itemType
	}
	b.Found("enum", fmt.Sprintf("Input should be '%s' or '%s'", api.TypeTodo, api.TypePrompt), name)
	return ""
}

func (b *bodyFields) scope() *string {
	const name = "scope"
	raw, sent := b.Field(name)
	if !sent || restrequest.IsNull(raw) {
		return nil
	}
	var scope string
	if err := json.Unmarshal(raw, &scope); err != nil {
		b.Found("string_type", restrequest.StringTypeMessage, name)
		return nil
	}
	return &scope
}

func (b *bodyFields) projectID() *int {
	const name = "project_id"
	raw, sent := b.Field(name)
	if !sent || restrequest.IsNull(raw) {
		return nil
	}
	var id int
	if err := json.Unmarshal(raw, &id); err != nil {
		b.Found("int_type", restrequest.IntegerTypeMessage, name)
		return nil
	}
	return &id
}

func (b *bodyFields) todoIDs() []int {
	const name = "todo_ids"
	raw, sent := b.Required(name)
	if !sent {
		return nil
	}
	var elements []json.RawMessage
	if err := json.Unmarshal(raw, &elements); err != nil || restrequest.IsNull(raw) {
		b.Found("list_type", "Input should be a valid list", name)
		return nil
	}
	ids := make([]int, 0, len(elements))
	for index, element := range elements {
		var id int
		if err := json.Unmarshal(element, &id); err != nil || restrequest.IsNull(element) {
			b.Found("int_type", restrequest.IntegerTypeMessage, name, index)
			continue
		}
		ids = append(ids, id)
	}
	return ids
}
