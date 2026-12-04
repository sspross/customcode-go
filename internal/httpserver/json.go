package httpserver

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

const InternalErrorDetail = "Internal Server Error"

type DetailBody struct {
	Detail string `json:"detail"`
}

func WriteJSON(writer http.ResponseWriter, status int, body any) {
	headers := writer.Header()
	headers.Set("Content-Type", "application/json")
	headers.Set("Cache-Control", "no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(body)
}

func WriteDetail(writer http.ResponseWriter, status int, detail string) {
	WriteJSON(writer, status, DetailBody{Detail: detail})
}

func WriteInternalError(writer http.ResponseWriter, request *http.Request, err error) {
	slog.ErrorContext(request.Context(), "request failed", "method", request.Method, "path", request.URL.Path, "error", err)
	WriteDetail(writer, http.StatusInternalServerError, InternalErrorDetail)
}
