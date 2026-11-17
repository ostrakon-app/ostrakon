package testutil

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// JSONBody creates an io.Reader from any struct for use in request bodies
func JSONBody(t *testing.T, v interface{}) io.Reader {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return bytes.NewReader(data)
}

// ParseJSONResponse unmarshals response body into the provided struct
func ParseJSONResponse(t *testing.T, resp *http.Response, v interface{}) {
	t.Helper()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	defer resp.Body.Close()

	if len(body) > 0 {
		err = json.Unmarshal(body, v)
		require.NoError(t, err, "failed to unmarshal response body: %s", string(body))
	}
}

// NewRequest creates a new HTTP request for testing
func NewRequest(method, url string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, url, body)
	req.Header.Set("Content-Type", "application/json")
	return req
}

// NewGetRequest creates a GET request
func NewGetRequest(url string) *http.Request {
	return NewRequest(http.MethodGet, url, nil)
}

// NewPostRequest creates a POST request with JSON body
func NewPostRequest(t *testing.T, url string, body interface{}) *http.Request {
	t.Helper()
	return NewRequest(http.MethodPost, url, JSONBody(t, body))
}

// NewPatchRequest creates a PATCH request with JSON body
func NewPatchRequest(t *testing.T, url string, body interface{}) *http.Request {
	t.Helper()
	return NewRequest(http.MethodPatch, url, JSONBody(t, body))
}

// NewPutRequest creates a PUT request with JSON body
func NewPutRequest(t *testing.T, url string, body interface{}) *http.Request {
	t.Helper()
	return NewRequest(http.MethodPut, url, JSONBody(t, body))
}

// NewDeleteRequest creates a DELETE request
func NewDeleteRequest(url string) *http.Request {
	return NewRequest(http.MethodDelete, url, nil)
}

// AssertStatus checks the response status code
func AssertStatus(t *testing.T, expected int, resp *http.Response) {
	t.Helper()
	require.Equal(t, expected, resp.StatusCode, "unexpected status code")
}

// AssertJSON checks that the response content type is JSON
func AssertJSON(t *testing.T, resp *http.Response) {
	t.Helper()
	contentType := resp.Header.Get("Content-Type")
	require.Contains(t, contentType, "application/json")
}

// ErrorResponse represents an error response structure for assertions
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

// AssertErrorResponse checks for an error response with specific error code
func AssertErrorResponse(t *testing.T, resp *http.Response, expectedError string) {
	t.Helper()
	var errResp ErrorResponse
	ParseJSONResponse(t, resp, &errResp)
	require.Equal(t, expectedError, errResp.Error, "unexpected error code")
}

// AssertSuccessResponse checks for a success response
func AssertSuccessResponse(t *testing.T, resp *http.Response) {
	t.Helper()
	var result struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	ParseJSONResponse(t, resp, &result)
	require.True(t, result.Success, "expected success response")
}
