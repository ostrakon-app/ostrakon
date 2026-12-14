package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strconv"
	"strings"
	"unicode"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
)

var validate = newValidator()

const (
	unknownFieldPrefix = "json: unknown field "
	maxFieldNameRunes  = 64
)

// unknownFieldError reports a request body field the DTO does not declare.
type unknownFieldError struct {
	Field string
}

func (e *unknownFieldError) Error() string {
	return "unknown field " + strconv.Quote(e.Field)
}

// bindJSON decodes the JSON request body into dst and rejects fields dst does not
// declare. Fields typed json.RawMessage or map stay free-form (event metadata).
// Like fiber's BodyParser, it requires a JSON content type; trailing data after the
// JSON value and an empty body are errors. encoding/json reports only the leaf name
// of a nested unknown field.
func bindJSON(c *fiber.Ctx, dst any) error {
	ctype := strings.ToLower(string(c.Request().Header.ContentType()))
	if i := strings.IndexByte(ctype, ';'); i != -1 {
		ctype = ctype[:i]
	}
	if !strings.HasSuffix(strings.TrimSpace(ctype), "json") {
		return fiber.ErrUnprocessableEntity
	}

	dec := json.NewDecoder(bytes.NewReader(c.Body()))
	dec.DisallowUnknownFields()
	decErr := dec.Decode(dst)

	var unknown *unknownFieldError
	if decErr != nil {
		field, ok := unknownFieldName(decErr)
		if !ok {
			return decErr
		}
		unknown = &unknownFieldError{Field: field}
	}

	// json.Unmarshal rejects trailing data; a Decoder would accept it silently.
	// Malformed input wins over an unknown field.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			err = errors.New("unexpected data after top-level value")
		}
		return err
	}
	if unknown != nil {
		return unknown
	}
	if err := validate.Struct(dst); err != nil {
		var verrs validator.ValidationErrors
		if errors.As(err, &verrs) {
			return &validationError{Message: validationMessage(verrs[0])}
		}
		return err
	}
	return nil
}

// bindError writes the 400 response for an error returned by bindJSON.
func bindError(c *fiber.Ctx, err error) error {
	var invalid *validationError
	if errors.As(err, &invalid) {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: invalid.Message,
		})
	}
	var unknown *unknownFieldError
	if errors.As(err, &unknown) {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "unknown_field",
			Message: unknown.Error(),
		})
	}
	return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
		Error:   "invalid_request",
		Message: "invalid request body",
	})
}

// unknownFieldName extracts the field name from encoding/json's
// `json: unknown field "x"` error, cleaned for echoing back to the client.
func unknownFieldName(err error) (string, bool) {
	rest, ok := strings.CutPrefix(err.Error(), unknownFieldPrefix)
	if !ok {
		return "", false
	}
	name, uerr := strconv.Unquote(rest)
	if uerr != nil {
		name = rest
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > maxFieldNameRunes {
		name = string(runes[:maxFieldNameRunes]) + "..."
	}
	return name, true
}

// validationError reports the first `validate` tag a decoded request body breaks.
type validationError struct {
	Message string
}

func (e *validationError) Error() string { return e.Message }

// newValidator builds the shared validator; fields are named after their JSON key.
func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			return f.Name
		}
		return name
	})
	return v
}

// validationMessage turns a failed tag into `field "x" <rule>`, without Go type names.
func validationMessage(fe validator.FieldError) string {
	// Namespace is "Type.field[0]": drop the Go type name.
	_, field, _ := strings.Cut(fe.Namespace(), ".")
	field = strconv.Quote(field)
	switch fe.Tag() {
	case "required":
		return "field " + field + " is required"
	case "min":
		if fe.Kind() == reflect.Slice || fe.Kind() == reflect.String {
			return "field " + field + " must have at least " + fe.Param() + " item(s)"
		}
		return "field " + field + " must be at least " + fe.Param()
	case "max":
		if fe.Kind() == reflect.Slice || fe.Kind() == reflect.String {
			return "field " + field + " must have at most " + fe.Param() + " item(s)"
		}
		return "field " + field + " must be at most " + fe.Param()
	case "oneof":
		return "field " + field + " must be one of: " + fe.Param()
	case "uuid":
		return "field " + field + " must be a valid UUID"
	}
	return "field " + field + " is invalid"
}
