package outpostdist

import (
	_ "embed"
	"net/http"
	"strconv"
	"strings"

	"github.com/sspross/customcode-go/internal/httpserver"
)

const (
	InstallScriptPath = "/outpost/install.sh"
	BuildPathPrefix   = "/outpost/bin/"
	platformParameter = "platform"
)

//go:embed install.sh
var installScript []byte

func InstallScript() []byte {
	return installScript
}

func BuildPath(operatingSystem, architecture string) string {
	return BuildPathPrefix + operatingSystem + "-" + architecture
}

func init() {
	httpserver.Register(func(routes *httpserver.Routes, _ httpserver.Dependencies) {
		routes.HandleFunc("GET "+InstallScriptPath, serveInstallScript)
		routes.HandleFunc("GET "+BuildPathPrefix+"{"+platformParameter+"}", serveBuild)
	})
}

func serveInstallScript(writer http.ResponseWriter, _ *http.Request) {
	serveBytes(writer, "text/x-shellscript; charset=utf-8", installScript)
}

func serveBuild(writer http.ResponseWriter, request *http.Request) {
	requested := request.PathValue(platformParameter)
	var names []string
	for _, build := range Builds() {
		name := build.OS + "-" + build.Arch
		if name == requested {
			serveBytes(writer, "application/octet-stream", build.Content)
			return
		}
		names = append(names, name)
	}
	httpserver.WriteDetail(writer, http.StatusNotFound,
		"No Outpost build for "+requested+". Builds exist for "+strings.Join(names, ", ")+".")
}

func serveBytes(writer http.ResponseWriter, contentType string, content []byte) {
	writer.Header().Set("Content-Type", contentType)
	writer.Header().Set("Content-Length", strconv.Itoa(len(content)))
	writer.Header().Set("Cache-Control", "no-store")
	_, _ = writer.Write(content)
}
