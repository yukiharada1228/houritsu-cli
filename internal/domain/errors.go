package domain

import (
	"errors"
	"fmt"
	"strings"
)

// ErrorCode is the machine-readable error code of the output envelope.
type ErrorCode string

const (
	CodeAmbiguousLaw     ErrorCode = "AMBIGUOUS_LAW"
	CodeLawNotFound      ErrorCode = "LAW_NOT_FOUND"
	CodeArticleNotFound  ErrorCode = "ARTICLE_NOT_FOUND"
	CodeAmbiguousArticle ErrorCode = "AMBIGUOUS_ARTICLE"
	CodeNotInForceAt     ErrorCode = "NOT_IN_FORCE_AT"
	CodeRepoNotFound     ErrorCode = "REPO_NOT_FOUND"
	CodeInvalidArgument  ErrorCode = "INVALID_ARGUMENT"
)

// Sentinel errors for errors.Is. The typed errors below match them.
var (
	ErrAmbiguousLaw     = errors.New("ambiguous law")
	ErrLawNotFound      = errors.New("law not found")
	ErrArticleNotFound  = errors.New("article not found")
	ErrAmbiguousArticle = errors.New("ambiguous article")
	ErrNotInForceAt     = errors.New("not in force at the requested time")
	ErrRepoNotFound     = errors.New("data repository not found")
)

// MaxCandidates is the maximum number of candidates carried by an error.
const MaxCandidates = 10

// CodedError is implemented by every typed domain error.
type CodedError interface {
	error
	Code() ErrorCode
}

// CodeOf returns the code of err, or "" when err is not a CodedError.
func CodeOf(err error) ErrorCode {
	var ce CodedError
	if errors.As(err, &ce) {
		return ce.Code()
	}
	return ""
}

// AmbiguousLawError means <LAW> matched several laws; no body is returned.
type AmbiguousLawError struct {
	Query      string
	Candidates []LawMeta // at most MaxCandidates
	Total      int       // total number of matches before truncation
}

// NewAmbiguousLawError truncates candidates to MaxCandidates.
func NewAmbiguousLawError(query string, cands []LawMeta) *AmbiguousLawError {
	e := &AmbiguousLawError{Query: query, Total: len(cands)}
	if len(cands) > MaxCandidates {
		cands = cands[:MaxCandidates]
	}
	e.Candidates = append([]LawMeta(nil), cands...)
	return e
}

func (e *AmbiguousLawError) Error() string {
	return fmt.Sprintf("%q matches %d laws; specify a law_id", e.Query, e.Total)
}
func (e *AmbiguousLawError) Code() ErrorCode      { return CodeAmbiguousLaw }
func (e *AmbiguousLawError) Is(target error) bool { return target == ErrAmbiguousLaw }

// LawNotFoundError means <LAW> matched nothing.
type LawNotFoundError struct{ Query string }

func (e *LawNotFoundError) Error() string        { return fmt.Sprintf("no law matches %q", e.Query) }
func (e *LawNotFoundError) Code() ErrorCode      { return CodeLawNotFound }
func (e *LawNotFoundError) Is(target error) bool { return target == ErrLawNotFound }

// ArticleNotFoundError means the article does not exist in the version read.
// Nearby lists neighbouring article labels; DeletedRange is set when the
// article falls into a range-deletion heading such as 第七条から第二十条まで.
type ArticleNotFoundError struct {
	Ref          ArticleRef
	Nearby       []string
	DeletedRange string
}

func (e *ArticleNotFoundError) Error() string {
	if e.DeletedRange != "" {
		return fmt.Sprintf("%s was deleted (%s)", e.Ref, e.DeletedRange)
	}
	msg := fmt.Sprintf("%s not found", e.Ref)
	if len(e.Nearby) > 0 {
		msg += "; nearby: " + strings.Join(e.Nearby, ", ")
	}
	return msg
}
func (e *ArticleNotFoundError) Code() ErrorCode      { return CodeArticleNotFound }
func (e *ArticleNotFoundError) Is(target error) bool { return target == ErrArticleNotFound }

// AmbiguousArticleError means a supplementary-provision article exists in
// several 附則 and there is no original 附則 to prefer.
type AmbiguousArticleError struct {
	Ref        ArticleRef
	Candidates []string // 附則 headings
}

func (e *AmbiguousArticleError) Error() string {
	return fmt.Sprintf("%s exists in %d supplementary provisions; use --suppl", e.Ref, len(e.Candidates))
}
func (e *AmbiguousArticleError) Code() ErrorCode      { return CodeAmbiguousArticle }
func (e *AmbiguousArticleError) Is(target error) bool { return target == ErrAmbiguousArticle }

// NotInForceAtError means the law file did not exist at the requested point.
type NotInForceAtError struct {
	ID    LawID
	Point PointInTime
	What  string // replaces Point in the message when set (e.g. "令和二年法律第四十四号 の直前")
	Note  string
}

// CoverageNote explains the e-Gov coverage limit.
const CoverageNote = "e-Gov の収録は主に 2015 年頃以降で、古い版がない法令もある"

func (e *NotInForceAtError) Error() string {
	at := e.Point.Ref()
	if e.What != "" {
		at = e.What
	}
	return fmt.Sprintf("%s is not available at %s", e.ID, at)
}
func (e *NotInForceAtError) Code() ErrorCode      { return CodeNotInForceAt }
func (e *NotInForceAtError) Is(target error) bool { return target == ErrNotInForceAt }

// RepoNotFoundError means the data repository is not present.
type RepoNotFoundError struct{ Path string }

func (e *RepoNotFoundError) Error() string {
	return fmt.Sprintf("data repository not found at %s; run `houritsu sync`", e.Path)
}
func (e *RepoNotFoundError) Code() ErrorCode      { return CodeRepoNotFound }
func (e *RepoNotFoundError) Is(target error) bool { return target == ErrRepoNotFound }

// InvalidArgumentError means a command-line argument was malformed.
type InvalidArgumentError struct{ Msg string }

func (e *InvalidArgumentError) Error() string   { return e.Msg }
func (e *InvalidArgumentError) Code() ErrorCode { return CodeInvalidArgument }
