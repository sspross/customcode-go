package servercli_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func privateWriteStatus(t *testing.T, running runningServer, cookies []*http.Cookie, csrfToken string) int {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, "http://"+running.boundAddress+"/api/test/private", http.NoBody)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	if csrfToken != "" {
		request.Header.Set("X-CSRFToken", csrfToken)
	}
	response, err := noRedirectClient.Do(request)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	_ = response.Body.Close()
	return response.StatusCode
}

func TestALoginOverTheRunningServerOutlivesARestartAndEndsWithLogout(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	first := startServer(t, "--data-dir", dataDir, "--port", "0")
	if created := createAccountOver(t, first, servedLinkPath(t, first)); created.status != 303 {
		t.Fatalf("create account: status = %d; want 303", created.status)
	}
	login, err := noRedirectClient.PostForm("http://"+first.boundAddress+"/accounts/login/",
		url.Values{"username": {"owner"}, "password": {"correct horse battery staple"}, "next": {"/"}})
	if err != nil {
		t.Fatalf("log in: %v", err)
	}
	_ = login.Body.Close()
	cookies := login.Cookies()
	csrfToken := ""
	for _, cookie := range cookies {
		if cookie.Name == "csrftoken" {
			csrfToken = cookie.Value
		}
	}
	if login.StatusCode != 303 || len(cookies) != 2 || csrfToken == "" {
		t.Fatalf("log in: status = %d, cookies = %v; want 303 with sessionid and csrftoken", login.StatusCode, cookies)
	}
	first.stop()
	<-first.exitCode

	second := startServer(t, "--data-dir", dataDir, "--port", "0")
	if status := privateWriteStatus(t, second, cookies, ""); status != 403 {
		t.Fatalf("after the restart, without the header: status = %d; want 403", status)
	}
	if status := privateWriteStatus(t, second, cookies, csrfToken); status != 204 {
		t.Fatalf("after the restart, with the header: status = %d; want 204", status)
	}

	request, err := http.NewRequest(http.MethodPost, "http://"+second.boundAddress+"/accounts/logout/",
		strings.NewReader(url.Values{"csrfmiddlewaretoken": {csrfToken}}.Encode()))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	logout, err := noRedirectClient.Do(request)
	if err != nil {
		t.Fatalf("log out: %v", err)
	}
	_ = logout.Body.Close()
	if logout.StatusCode != 303 || logout.Header.Get("Location") != "/accounts/login/" {
		t.Fatalf("log out: status = %d, Location = %q; want 303 to the login page", logout.StatusCode, logout.Header.Get("Location"))
	}
	if status := privateWriteStatus(t, second, cookies, csrfToken); status != 401 {
		t.Fatalf("after logout: status = %d; want 401", status)
	}
}
