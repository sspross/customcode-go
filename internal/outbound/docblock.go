package outbound

import (
	"errors"
	"strings"
)

const (
	docBlockStartMarker = "<!-- outbound-list:start -->\n"
	docBlockEndMarker   = "<!-- outbound-list:end -->\n"
	ownServerLabel      = "your own server, at the URL the Outpost was enrolled with"
)

var errDocBlockMarkers = errors.New("outbound: the page needs the outbound-list start marker followed by the end marker, each on its own line")

func ReplaceDocBlock(page string) (string, error) {
	before, rest, found := strings.Cut(page, docBlockStartMarker)
	if !found {
		return "", errDocBlockMarkers
	}
	endIndex := strings.Index(rest, docBlockEndMarker)
	if endIndex < 0 {
		return "", errDocBlockMarkers
	}
	return before + docBlockStartMarker + connectionsTable() + rest[endIndex:], nil
}

func connectionsTable() string {
	var table strings.Builder
	table.WriteString("| Feature | From | To | When |\n| --- | --- | --- | --- |\n")
	for _, connection := range Connections {
		table.WriteString("| " + connection.Feature + " | " + string(connection.Program) + " | " + destinationOf(connection) + " | " + connection.When + " |\n")
	}
	return table.String()
}

func destinationOf(connection Connection) string {
	if connection.OwnServer {
		return ownServerLabel
	}
	quoted := make([]string, len(connection.Hosts))
	for index, host := range connection.Hosts {
		quoted[index] = "`" + host + "`"
	}
	return strings.Join(quoted, ", ")
}
