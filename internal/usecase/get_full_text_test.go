package usecase_test

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

func TestGetFullText(t *testing.T) {
	e := newEnv()
	g := &usecase.GetFullText{Resolver: e.res, Laws: e.repo}
	ctx := context.Background()
	total := utf8.RuneCountInString(privacyBody)

	all, err := g.Run(ctx, usecase.FullTextInput{Law: "個人情報保護法", At: domain.Main()})
	if err != nil || all.Truncated || all.Text != privacyBody || all.TotalChars != total {
		t.Fatalf("default: %+v %v", all, err)
	}
	// Paging with --max-chars/--offset reassembles the body exactly.
	var b strings.Builder
	off, pages := 0, 0
	for {
		r, err := g.Run(ctx, usecase.FullTextInput{Law: "個人情報保護法", At: domain.Main(), MaxChars: 40, Offset: off})
		if err != nil {
			t.Fatal(err)
		}
		if utf8.RuneCountInString(r.Text) > 40 || r.Offset != off {
			t.Fatalf("page %d: %d runes at %d", pages, utf8.RuneCountInString(r.Text), r.Offset)
		}
		b.WriteString(r.Text)
		pages++
		if !r.Truncated {
			break
		}
		if r.NextOffset <= off || !strings.Contains(strings.Join(r.Notes, ""), "--offset") {
			t.Fatalf("page %d: next=%d notes=%v", pages, r.NextOffset, r.Notes)
		}
		off = r.NextOffset
	}
	if b.String() != privacyBody || pages < 2 {
		t.Fatalf("reassembled %d pages, equal=%v", pages, b.String() == privacyBody)
	}
	r, err := g.Run(ctx, usecase.FullTextInput{Law: "個人情報保護法", At: domain.Main(), Offset: total + 10})
	if err != nil || r.Text != "" || r.Offset != total {
		t.Fatalf("past end: %+v %v", r, err)
	}
	if _, err := g.Run(ctx, usecase.FullTextInput{Law: "個人情報保護法", MaxChars: -1}); domain.CodeOf(err) != domain.CodeInvalidArgument {
		t.Fatalf("negative: %v", err)
	}
	if _, err := g.Run(ctx, usecase.FullTextInput{Law: "個人情報"}); domain.CodeOf(err) != domain.CodeAmbiguousLaw {
		t.Fatalf("ambiguous: %v", err)
	}
}
