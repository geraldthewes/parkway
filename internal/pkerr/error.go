// Package pkerr is the error vocabulary the CLI prints in text and JSON.
package pkerr

// Codes from the command contract. IO is a filesystem failure: the spec's
// table does not name one, and the JSON envelope still requires a code.
const (
	Usage    = "usage"
	NotFound = "not_found"
	Invalid  = "invalid"
	Conflict = "conflict"
	Parse    = "parse"
	IO       = "io"
)

// Error is a failure with a contract code. Message is the text a person reads.
type Error struct {
	Code string
	Msg  string
}

func New(code, msg string) *Error {
	return &Error{Code: code, Msg: msg}
}

func (e *Error) Error() string {
	return e.Msg
}
