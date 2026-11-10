package cloudrunfunction

import (
	"errors"
	"fmt"
	"io"
	"net/http"
)

// DataProvider is a function's own logic: it turns a request into the envelope's data.
type DataProvider interface {
	GetData(request *http.Request) (any, error)
}

// BadRequestError is answered with a 400 and its message.
type BadRequestError struct {
	message string
}

// NewBadRequestError returns a bad request error with a message safe to show the caller.
func NewBadRequestError(message string) *BadRequestError {
	return &BadRequestError{message: message}
}

func (e *BadRequestError) Error() string {
	return e.message
}

// UserFriendlyError is answered with a 500 and its message, which is safe to show the caller.
// The cause, if any, stays in the logs.
type UserFriendlyError struct {
	message string
	cause   error
}

// NewUserFriendlyError returns an error whose message is safe to show the caller.
func NewUserFriendlyError(message string, cause error) *UserFriendlyError {
	return &UserFriendlyError{message: message, cause: cause}
}

func (e *UserFriendlyError) Error() string {
	return e.message
}

// Unwrap returns the underlying cause.
func (e *UserFriendlyError) Unwrap() error {
	return e.cause
}

// ErrorLogger records errors the caller is not shown.
type ErrorLogger interface {
	Log(err error)
}

// WriterErrorLogger writes each error as one line, which Cloud Run collects from stderr.
type WriterErrorLogger struct {
	writer io.Writer
}

// NewWriterErrorLogger returns a logger that writes to writer.
func NewWriterErrorLogger(writer io.Writer) *WriterErrorLogger {
	return &WriterErrorLogger{writer: writer}
}

// Log writes the error.
func (l *WriterErrorLogger) Log(err error) {
	_, _ = fmt.Fprintln(l.writer, err) // Nowhere left to report a failed log write.
}

// CloudRunFunction serves a DataProvider behind header authorization, CORS and caching headers,
// and always answers with the JSON envelope, a panic included.
type CloudRunFunction struct {
	provider   DataProvider
	config     FunctionConfig
	authorizer RequestAuthorizer
	responder  Responder
	logger     ErrorLogger
}

// NewCloudRunFunction returns a function built from its parts.
func NewCloudRunFunction(provider DataProvider, config FunctionConfig, authorizer RequestAuthorizer, responder Responder, logger ErrorLogger) *CloudRunFunction {
	return &CloudRunFunction{provider: provider, config: config, authorizer: authorizer, responder: responder, logger: logger}
}

// ServeHTTP answers the request.
func (f *CloudRunFunction) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	requestOrigin := HeaderLine(request.Header, HeaderOrigin)

	defer func() {
		if recovered := recover(); recovered != nil {
			f.logger.Log(fmt.Errorf(panicFormat, recovered))
			f.responder.Error(writer, &f.config, ErrorUnhandled, http.StatusInternalServerError, requestOrigin)
		}
	}()

	if !f.authorizer.IsAuthorized(request, f.config) {
		f.responder.Error(writer, &f.config, ErrorNotAuthorized, http.StatusUnauthorized, requestOrigin)

		return
	}

	data, err := f.provider.GetData(request)
	if err != nil {
		f.respondWithError(writer, err, requestOrigin)

		return
	}

	f.responder.Success(writer, &f.config, data, requestOrigin)
}

func (f *CloudRunFunction) respondWithError(writer http.ResponseWriter, err error, requestOrigin string) {
	var badRequest *BadRequestError
	if errors.As(err, &badRequest) {
		f.responder.Error(writer, &f.config, badRequest.Error(), http.StatusBadRequest, requestOrigin)

		return
	}

	var userFriendly *UserFriendlyError
	if errors.As(err, &userFriendly) {
		f.responder.Error(writer, &f.config, userFriendly.Error(), http.StatusInternalServerError, requestOrigin)

		return
	}

	f.logger.Log(err)

	message := ErrorUnhandled
	if f.config.Debug {
		message = err.Error()
	}

	f.responder.Error(writer, &f.config, message, http.StatusInternalServerError, requestOrigin)
}

// StartupFailureHandler answers every request with the unhandled error envelope. A function
// serves it when it cannot be built, so a missing variable is still a JSON error, not a crash.
type StartupFailureHandler struct {
	responder Responder
	config    *FunctionConfig
}

// NewStartupFailureHandler returns the handler. config is nil when it was the config that failed.
func NewStartupFailureHandler(responder Responder, config *FunctionConfig) *StartupFailureHandler {
	return &StartupFailureHandler{responder: responder, config: config}
}

// ServeHTTP writes the error envelope.
func (h *StartupFailureHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	h.responder.Error(writer, h.config, ErrorUnhandled, http.StatusInternalServerError, HeaderLine(request.Header, HeaderOrigin))
}
