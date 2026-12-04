package httpserver

import "net/http"

const HealthPath = "/healthz"

func init() {
	Register(func(routes *Routes, _ Dependencies) {
		routes.HandleFunc("GET "+HealthPath, func(writer http.ResponseWriter, _ *http.Request) {
			_, _ = writer.Write([]byte("ok\n"))
		})
	})
}
