package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestParseLawID(t *testing.T) {
	for _, ok := range []string{"415AC0000000057", "140AC0000000045", "321CONSTITUTION", "331M50400000004"} {
		if _, err := ParseLawID(ok); err != nil {
			t.Errorf("ParseLawID(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"", "415AC000000005", "415ac0000000057", "個人情報保護法", "415AC00000000570"} {
		if _, err := ParseLawID(bad); err == nil {
			t.Errorf("ParseLawID(%q) should fail", bad)
		}
	}
}

func TestLawTypes(t *testing.T) {
	got := ParseLawTypes("Act,CabinetOrder")
	if len(got) != 2 || got[0] != LawTypeAct || got[1] != LawTypeCabinetOrder {
		t.Fatalf("ParseLawTypes = %v", got)
	}
	order := []LawType{LawTypeConstitution, LawTypeAct, LawTypeCabinetOrder, LawTypeMinisterialOrdinance, LawTypeRule, "Other"}
	for i := 1; i < len(order); i++ {
		if order[i-1].Rank() >= order[i].Rank() {
			t.Errorf("rank(%s) should be < rank(%s)", order[i-1], order[i])
		}
	}
	if LawTypeMinisterialOrdinance.Dir() != "ministerial-ordinance" || LawTypeAct.Label() != "法律" {
		t.Fatal("dir/label mismatch")
	}
	if (LawMeta{}).Type() != "" || (LawMeta{Types: got}).Type() != LawTypeAct {
		t.Fatal("Type() mismatch")
	}
}

func TestVersionRefIsHidden(t *testing.T) {
	sha := strings.Repeat("a", 40)
	v := Version{Ref: NewVersionRef(sha)}
	outs := []string{fmt.Sprint(v), fmt.Sprintf("%+v", v), fmt.Sprintf("%#v", v), fmt.Sprintf("%s", v.Ref)}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	outs = append(outs, string(b))
	for _, o := range outs {
		if strings.Contains(o, sha) {
			t.Fatalf("sha leaked: %s", o)
		}
	}
	if v.Ref.Internal() != sha || v.Ref.IsZero() {
		t.Fatal("Internal() must return the raw ref")
	}
}

func TestPointInTime(t *testing.T) {
	p, err := At("2020-04-01")
	if err != nil || p.Ref() != "at:2020-04-01" || p.NeedsTrailerScan() {
		t.Fatalf("At = %+v, %v", p, err)
	}
	old, _ := At("1947-05-03")
	if !old.NeedsTrailerScan() {
		t.Fatal("pre-1970 date must need trailer scan")
	}
	if _, err := At("2020/04/01"); err == nil {
		t.Fatal("bad date accepted")
	}
	if Main().Ref() != "main" || Upcoming().Ref() != "upcoming" {
		t.Fatal("ref mismatch")
	}
}

func TestParseEnforced(t *testing.T) {
	tests := []struct {
		in   string
		st   EnforcedStatus
		want string
	}{
		{"2026-11-02", EnforcedDate, "2026-11-02"},
		{"undetermined", EnforcedUndetermined, "undetermined"},
		{"unknown", EnforcedUnknown, "unknown"},
		{"", EnforcedUnknown, "unknown"},
		{"2026-13-01", EnforcedUnknown, "unknown"},
	}
	for _, tt := range tests {
		e := ParseEnforced(tt.in)
		if e.Status != tt.st || e.String() != tt.want {
			t.Errorf("ParseEnforced(%q) = %+v", tt.in, e)
		}
	}
}

func TestTypedErrors(t *testing.T) {
	cands := make([]LawMeta, 15)
	amb := NewAmbiguousLawError("個人情報", cands)
	if len(amb.Candidates) != MaxCandidates || amb.Total != 15 {
		t.Fatalf("candidates not truncated: %d/%d", len(amb.Candidates), amb.Total)
	}
	tests := []struct {
		err      error
		sentinel error
		code     ErrorCode
	}{
		{amb, ErrAmbiguousLaw, CodeAmbiguousLaw},
		{&LawNotFoundError{Query: "x"}, ErrLawNotFound, CodeLawNotFound},
		{&ArticleNotFoundError{Ref: ArticleRef{Number: 8}, DeletedRange: "第七条から第二十条まで"}, ErrArticleNotFound, CodeArticleNotFound},
		{&AmbiguousArticleError{Candidates: []string{"a", "b"}}, ErrAmbiguousArticle, CodeAmbiguousArticle},
		{&NotInForceAtError{ID: "415AC0000000057", Note: CoverageNote}, ErrNotInForceAt, CodeNotInForceAt},
		{&RepoNotFoundError{Path: "/x"}, ErrRepoNotFound, CodeRepoNotFound},
		{&InvalidArgumentError{Msg: "bad"}, nil, CodeInvalidArgument},
	}
	for _, tt := range tests {
		wrapped := fmt.Errorf("ctx: %w", tt.err)
		if tt.sentinel != nil && !errors.Is(wrapped, tt.sentinel) {
			t.Errorf("%T does not match its sentinel", tt.err)
		}
		if CodeOf(wrapped) != tt.code {
			t.Errorf("CodeOf(%T) = %q", tt.err, CodeOf(wrapped))
		}
		if tt.err.Error() == "" {
			t.Errorf("%T has empty message", tt.err)
		}
	}
	if CodeOf(errors.New("plain")) != "" {
		t.Fatal("plain error must have no code")
	}
	if !strings.Contains((&ArticleNotFoundError{Ref: ArticleRef{Number: 8}, Nearby: []string{"第七条"}}).Error(), "第七条") {
		t.Fatal("nearby not in message")
	}
}
