package util

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

import (
	"errors"
	"math/rand/v2"

	"github.com/rs/zerolog/log"
)

const (
	ErrorCategoryFatal  = "fatal"
	ErrorCategorySystem = "system"
	ErrorCategoryError  = "error"
)

type OnCategoryErrorPolicy struct {
	Category string `yaml:"category,omitempty" mapstructure:"category,omitempty" json:"category,omitempty"`
	Policy   string `yaml:"policy,omitempty" mapstructure:"policy,omitempty" json:"policy,omitempty"`
}

type TpmError interface {
	GetStatusCode() int
	GetErrCode() string
	Error() string
	GetCategory() string
	GetTs() string
	ErrorPolicy(ps []OnCategoryErrorPolicy, defPolicy string) (string, error)
}

type TpmErrorImpl struct {
	err error // the wrapped, underlying error (not serialized; use Unwrap)

	Message    string `json:"message,omitempty"`    // text of the wrapped error, captured for JSON output
	StatusCode int    `json:"statusCode,omitempty"` // transport-level status (e.g. HTTP) associated with the error
	ErrCode    string `json:"errCode,omitempty"`    // application-defined error code
	Category   string `json:"category,omitempty"`   // one of ErrorCategoryFatal / ErrorCategorySystem / ErrorCategoryError
	Ts         string `json:"ts,omitempty"`         // RFC3339 timestamp of when the error was created
}

// compile-time assertion that the implementation satisfies the interface.
var _ TpmError = &TpmErrorImpl{}

func (e *TpmErrorImpl) Error() string {
	msg := e.Message
	if e.err != nil {
		msg = e.err.Error()
	}
	return fmt.Sprintf("[%s:%s] %s", e.Category, e.ErrCode, msg)
}

func (e *TpmErrorImpl) GetStatusCode() int  { return e.StatusCode }
func (e *TpmErrorImpl) GetErrCode() string  { return e.ErrCode }
func (e *TpmErrorImpl) GetCategory() string { return e.Category }
func (e *TpmErrorImpl) GetTs() string       { return e.Ts }

// Code is a backward-compatibility alias for GetErrCode, kept for former
// ErrorWithCode call sites. Reachable via errors.As(err, &*TpmErrorImpl) or a
// local interface { Code() string }.
func (e *TpmErrorImpl) Code() string { return e.ErrCode }

func (e *TpmErrorImpl) ErrorPolicy(ps []OnCategoryErrorPolicy, defPolicy string) (string, error) {
	return ErrorPolicyByCategory(e.Category, ps, defPolicy)
}

func ErrorPolicyByCategory(category string, ps []OnCategoryErrorPolicy, defPolicy string) (string, error) {
	const semLogContext = "tpm-error::policy"

	for _, c := range ps {
		if c.Category == category {
			return c.Policy, nil
		}
	}

	err := errors.New("category not found in error policy array")
	log.Error().Err(err).Str("category", category).Msg(semLogContext)
	if defPolicy != "" {
		return defPolicy, nil
	}

	return defPolicy, err
}

// Unwrap exposes the wrapped error so errors.Is / errors.As walk through a TpmError.
func (e *TpmErrorImpl) Unwrap() error { return e.err }

type TpmErrorOption func(*TpmErrorImpl)

func WithStatusCode(sc int) TpmErrorOption {
	return func(e *TpmErrorImpl) { e.StatusCode = sc }
}

func WithErrCode(code string) TpmErrorOption {
	return func(e *TpmErrorImpl) { e.ErrCode = code }
}

func WithCategory(category string) TpmErrorOption {
	return func(e *TpmErrorImpl) { e.Category = category }
}

// NewTpmError wraps err into a TpmError. Defaults: category "error",
// status code http.StatusInternalServerError, error code "500", timestamp set to the
// moment of creation. Override any of them with the With... options.
func NewTpmError(err error, opts ...TpmErrorOption) TpmError {
	msg := ""
	if err != nil {
		msg = err.Error()
	}

	e := &TpmErrorImpl{
		err:        err,
		Message:    msg,
		StatusCode: http.StatusInternalServerError,
		ErrCode:    strconv.Itoa(http.StatusInternalServerError),
		Category:   ErrorCategoryError,
		Ts:         time.Now().Format(time.RFC3339),
	}

	for _, o := range opts {
		o(e)
	}

	return e
}

// NewError wraps err into a TpmError carrying the application error code c
// (defaulting to "500"). It is a thin shortcut over
// NewTpmError(err, WithErrCode(c)), kept for the former ErrorWithCode call sites.
func NewError(c string, err error) TpmError {
	if c == "" {
		c = strconv.Itoa(http.StatusInternalServerError)
	}
	return NewTpmError(err, WithErrCode(c))
}

type ErrorRandomizer interface {
	GenerateRandomError() error
}

type ErrorRandomizerFunc func() error

func (f ErrorRandomizerFunc) GenerateRandomError() error {
	return f()
}

func NewErrorRandomizer(p string) (ErrorRandomizerFunc, error) {

	if len(p) == 0 || p == "0" {
		return nil, nil
	}

	if len(p) < 3 {
		return nil, errors.New("invalid randomizer format: form is d+/(c|d|k|m)")
	}

	unit := strings.ToLower(p[len(p)-2:])
	value, err := strconv.Atoi(p[0 : len(p)-2])
	if err != nil {
		return nil, err
	}

	if value <= 0 {
		return nil, nil
	}

	var scale int
	switch unit {
	case "/d":
		scale = 10
	case "/c":
		scale = 100
	case "/k":
		scale = 1000
	case "/m":
		scale = 10000
	default:
		return nil, errors.New("invalid randomizer unit: " + unit + ", supported units: c, d, k, m")
	}

	if value >= scale {
		return nil, errors.New("invalid randomizer value " + p)
	}

	return func() error {
		const semLogContext = "kafka-sink-stage-queue::get-random-error"

		if rand.IntN(scale) < value {
			log.Warn().Str("with-random-error", p).Msg(semLogContext)
			return errors.New("sink-stage queue random error")
		}

		return nil
	}, nil
}
