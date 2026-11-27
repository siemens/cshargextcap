// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package fakeied

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/thediveo/success"
)

func TestFakeIED(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "cshargextcap/internal/fakeied package")
}

const (
	testUser     = "alice"
	testPassword = "secret"
)

// loginResponse is a device's answer to a successful login.
type loginResponse struct {
	AccessToken  string `json:"accessToken"`
	ExpiresAt    int64  `json:"expiresAt"`
	RefreshToken string `json:"refreshToken"`
}

// loginErrors is a device's answer to a failed login.
type loginErrors struct {
	Errors []struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
}

// newTestDevice returns a new fake device in front of an upstream capture
// service echoing the request paths and queries, and the device's URL.
func newTestDevice(opts ...Option) (*Device, string) {
	GinkgoHelper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "upstream "+r.URL.RequestURI())
	}))
	DeferCleanup(upstream.Close)
	dev := New(Successful(url.Parse(upstream.URL)), testUser, testPassword, opts...)
	srv := httptest.NewServer(dev)
	DeferCleanup(srv.Close)
	return dev, srv.URL
}

// postLogin posts a login request with the specified JSON body to the device
// at deviceURL.
func postLogin(deviceURL, body string) *http.Response {
	GinkgoHelper()
	resp := Successful(http.Post(deviceURL+loginPath, "application/json", strings.NewReader(body)))
	DeferCleanup(resp.Body.Close)
	return resp
}

// login logs in to the device at deviceURL, returning the access token.
func login(deviceURL string) string {
	GinkgoHelper()
	resp := postLogin(deviceURL, `{"username":"`+testUser+`","password":"`+testPassword+`"}`)
	Expect(resp.StatusCode).To(Equal(http.StatusOK))
	var answer loginResponse
	Expect(json.NewDecoder(resp.Body).Decode(&answer)).To(Succeed())
	return answer.AccessToken
}

// get sends a GET request to url with the specified access token in the
// authToken cookie, if not empty.
func get(url, token string) *http.Response {
	GinkgoHelper()
	req := Successful(http.NewRequest(http.MethodGet, url, nil))
	if token != "" {
		req.AddCookie(&http.Cookie{Name: authCookie, Value: token})
	}
	resp := Successful(http.DefaultClient.Do(req))
	DeferCleanup(resp.Body.Close)
	return resp
}
