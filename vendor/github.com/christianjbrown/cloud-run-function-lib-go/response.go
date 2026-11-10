package cloudrunfunction

import (
	"bytes"
	"encoding/json"
	"net/http"
	"reflect"
	"time"
)

// ResponseBody is the JSON envelope every function returns. Fields are in key order, so the
// encoded keys come out sorted as they did from PHP's ksort.
type ResponseBody struct {
	Data             any     `json:"data,omitempty"`
	Error            *string `json:"error,omitempty"`
	Success          bool    `json:"success"`
	TimestampISO8601 string  `json:"timestamp_iso8601"`
	TimestampUnix    int64   `json:"timestamp_unix"`
	Version          *string `json:"version,omitempty"`
}

// ResponseBodyBuilder builds the envelope and encodes it.
type ResponseBodyBuilder interface {
	Build(data any, config *FunctionConfig, success bool, errorMessage *string, now time.Time) ResponseBody
	Encode(body ResponseBody, statusCode int) (encoded []byte, success bool, finalStatusCode int)
}

// EnvelopeBodyBuilder builds the shared envelope. Empty data is left out, and the version is the
// Cloud Run revision when a config is known.
type EnvelopeBodyBuilder struct{}

// Build assembles the envelope.
func (EnvelopeBodyBuilder) Build(data any, config *FunctionConfig, success bool, errorMessage *string, now time.Time) ResponseBody {
	body := ResponseBody{
		Error:            errorMessage,
		Success:          success,
		TimestampISO8601: now.UTC().Format(timestampISO8601Layout),
		TimestampUnix:    now.Unix(),
	}

	if !isEmpty(data) {
		body.Data = data
	}

	if config != nil {
		revision := config.KRevision
		body.Version = &revision
	}

	return body
}

// Encode pretty-prints the envelope. If the data cannot be encoded (a NaN, say), it answers a 500
// error envelope instead, without the data.
func (EnvelopeBodyBuilder) Encode(body ResponseBody, statusCode int) ([]byte, bool, int) {
	encoded, err := encodeBody(body)
	if err == nil {
		return encoded, body.Success, statusCode
	}

	message := ErrorJSONEncoding
	body.Data = nil
	body.Error = &message
	body.Success = false
	encoded, _ = encodeBody(body) // Nothing left in the body can fail to encode.

	return encoded, false, http.StatusInternalServerError
}

func encodeBody(body ResponseBody) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent(jsonPrefix, jsonIndent)
	err := encoder.Encode(body)

	return buffer.Bytes(), err
}

func isEmpty(data any) bool {
	value := reflect.ValueOf(data)
	switch value.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Slice, reflect.Map, reflect.Array:
		return value.Len() == 0
	default:
		return false
	}
}

// Responder writes JSON envelopes to a response.
type Responder interface {
	Success(writer http.ResponseWriter, config *FunctionConfig, data any, requestOrigin string)
	Error(writer http.ResponseWriter, config *FunctionConfig, message string, statusCode int, requestOrigin string)
}

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// SystemClock is the real clock, in UTC.
type SystemClock struct{}

// Now returns the current time in UTC.
func (SystemClock) Now() time.Time {
	return time.Now().UTC()
}

// JSONResponder writes the envelope with the shared, CORS and caching headers.
type JSONResponder struct {
	bodyBuilder  ResponseBodyBuilder
	corsBuilder  CORSHeaderBuilder
	cacheBuilder CacheHeaderBuilder
	clock        Clock
}

// NewJSONResponder returns a responder built from its parts.
func NewJSONResponder(bodyBuilder ResponseBodyBuilder, corsBuilder CORSHeaderBuilder, cacheBuilder CacheHeaderBuilder, clock Clock) *JSONResponder {
	return &JSONResponder{bodyBuilder: bodyBuilder, corsBuilder: corsBuilder, cacheBuilder: cacheBuilder, clock: clock}
}

// Success writes a 200 success envelope.
func (r *JSONResponder) Success(writer http.ResponseWriter, config *FunctionConfig, data any, requestOrigin string) {
	r.write(writer, config, data, true, nil, http.StatusOK, requestOrigin)
}

// Error writes an error envelope with the given status.
func (r *JSONResponder) Error(writer http.ResponseWriter, config *FunctionConfig, message string, statusCode int, requestOrigin string) {
	r.write(writer, config, nil, false, &message, statusCode, requestOrigin)
}

func (r *JSONResponder) write(writer http.ResponseWriter, config *FunctionConfig, data any, success bool, errorMessage *string, statusCode int, requestOrigin string) {
	body := r.bodyBuilder.Build(data, config, success, errorMessage, r.clock.Now())
	encoded, success, statusCode := r.bodyBuilder.Encode(body, statusCode)

	header := writer.Header()
	header.Set(HeaderAllowMethods, AllowMethodsValue)
	header.Set(HeaderContentType, ContentTypeJSON)
	r.corsBuilder.Build(header, config, requestOrigin)
	r.cacheBuilder.Build(header, config, success)

	writer.WriteHeader(statusCode)
	_, _ = writer.Write(encoded) // A client that has gone away is not an error worth reporting.
}
