package gitstore

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/testutil"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

func TestAmendments(t *testing.T) {
	r := testutil.NewFakeRepo(t)
	l := newLaws(r.Dir)
	ctx := context.Background()

	main, err := l.Amendments(ctx, testutil.IDPrivacy, usecase.HistoryQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(main) != 2 {
		t.Fatalf("main history = %d entries, want 2", len(main))
	}
	a := main[0]
	if a.Enforced.Date != "2020-12-12" || a.Law.LawNum != "令和二年法律第四十四号" || a.Law.LawID != "502AC0000000044" ||
		a.Law.Promulgated != "2020-12-12" || a.Upcoming || a.LinesChanged == 0 || a.Removed {
		t.Fatalf("newest = %+v", a)
	}
	if a.Law.Title != "個人情報の保護に関する法律等の一部を改正する法律" || len(a.ChangedLaws) != 1 {
		t.Fatalf("title/changed = %q %v", a.Law.Title, a.ChangedLaws)
	}
	if main[1].Enforced.Date != "2017-05-30" {
		t.Fatalf("oldest = %+v", main[1])
	}

	all, err := l.Amendments(ctx, testutil.IDPrivacy, usecase.HistoryQuery{IncludeUpcoming: true})
	if err != nil || len(all) != 3 {
		t.Fatalf("with upcoming = %d, %v", len(all), err)
	}
	u := all[0]
	if !u.Upcoming || u.Bill == "" || u.BillSubmitter != "内閣" || u.BillURL == "" || !u.HasSkippedRevision() {
		t.Fatalf("upcoming entry = %+v", u)
	}

	if got, _ := l.Amendments(ctx, testutil.IDPrivacy, usecase.HistoryQuery{Since: "2018-01-01"}); len(got) != 1 {
		t.Fatalf("since: %d", len(got))
	}
	if got, _ := l.Amendments(ctx, testutil.IDPrivacy, usecase.HistoryQuery{Until: "2018-01-01"}); len(got) != 1 || got[0].Enforced.Date != "2017-05-30" {
		t.Fatalf("until: %+v", got)
	}
	if got, _ := l.Amendments(ctx, testutil.IDPrivacy, usecase.HistoryQuery{Limit: 1}); len(got) != 1 {
		t.Fatalf("limit: %d", len(got))
	}

	// Every ref loads in one batch and yields the version of that commit.
	refs := make([]domain.VersionRef, len(all))
	for i, a := range all {
		refs[i] = a.Ref
	}
	docs, err := l.LoadMany(ctx, testutil.IDPrivacy, refs)
	if err != nil || len(docs) != 3 {
		t.Fatalf("LoadMany: %v", err)
	}
	if !strings.Contains(docs[0].Body, "政令で定める符号") || !strings.Contains(docs[1].Body, "第十六条の二") || strings.Contains(docs[2].Body, "第十六条の二") {
		t.Fatal("LoadMany returned versions in the wrong order")
	}

	// A repealed law: the deletion is the newest entry.
	rep, err := l.Amendments(ctx, testutil.IDRepealed, usecase.HistoryQuery{})
	if err != nil || len(rep) != 2 || !rep[0].Removed || rep[1].Removed {
		t.Fatalf("repealed history = %+v, %v", rep, err)
	}

	// Pre-1970 commit: real date comes from the Enforced trailer.
	con, err := l.Amendments(ctx, testutil.IDConstitution, usecase.HistoryQuery{})
	if err != nil || len(con) != 1 || con[0].Enforced.Date != "1947-05-03" {
		t.Fatalf("constitution = %+v, %v", con, err)
	}
}

func TestByAmendmentLaw(t *testing.T) {
	r := testutil.NewFakeRepo(t)
	l := newLaws(r.Dir)
	ctx := context.Background()

	got, err := l.ByAmendmentLaw(ctx, "427AC0000000065", false)
	if err != nil || len(got) != 1 {
		t.Fatalf("= %+v, %v", got, err)
	}
	if len(got[0].ChangedLawIDs) != 3 || got[0].Enforced.Date != "2017-05-30" {
		t.Fatalf("changed = %v", got[0].ChangedLawIDs)
	}
	if got, _ := l.ByAmendmentLaw(ctx, "506AC0000000005", false); len(got) != 0 {
		t.Fatalf("upcoming amendment must be hidden without includeUpcoming: %+v", got)
	}
	up, err := l.ByAmendmentLaw(ctx, "506AC0000000005", true)
	if err != nil || len(up) != 1 || !up[0].Upcoming {
		t.Fatalf("upcoming = %+v, %v", up, err)
	}
	if _, err := l.ByAmendmentLaw(ctx, "x';rm", false); domain.CodeOf(err) != domain.CodeInvalidArgument {
		t.Fatalf("bad id: %v", err)
	}

	id, err := l.AmendmentLawID(ctx, "令和二年法律第四十四号", false)
	if err != nil || id != "502AC0000000044" {
		t.Fatalf("AmendmentLawID = %q, %v", id, err)
	}
	if id, _ := l.AmendmentLawID(ctx, "令和六年法律第五号", false); id != "" {
		t.Fatalf("upcoming law num found on main: %q", id)
	}
	if id, _ := l.AmendmentLawID(ctx, "令和六年法律第五号", true); id != "506AC0000000005" {
		t.Fatalf("upcoming law num = %q", id)
	}
}

func TestLoadAtBefore1970(t *testing.T) {
	r := testutil.NewFakeRepo(t)
	l := newLaws(r.Dir)
	ctx := context.Background()
	at, _ := domain.At("1950-01-01")
	doc, v, err := l.Load(ctx, testutil.IDConstitution, at)
	if err != nil || doc.Meta.ID != testutil.IDConstitution || v.Point.Ref() != "at:1950-01-01" {
		t.Fatalf("1950: %v", err)
	}
	early, _ := domain.At("1940-01-01")
	if _, _, err := l.Load(ctx, testutil.IDConstitution, early); !errors.Is(err, domain.ErrNotInForceAt) {
		t.Fatalf("1940: %v", err)
	}
}

func TestAmendmentsShallowCutoff(t *testing.T) {
	r := testutil.NewFakeRepo(t)
	dir := t.TempDir() + "/shallow"
	r.Git(t, "clone", "-q", "--depth", "1", "--branch", "main", r.URL(), dir)
	l := newLaws(dir)
	ctx := context.Background()
	got, err := l.Amendments(ctx, testutil.IDPrivacy, usecase.HistoryQuery{})
	if err != nil || len(got) != 1 || !got[0].Cutoff {
		t.Fatalf("shallow history = %+v, %v", got, err)
	}
	full, err := newLaws(r.Dir).Amendments(ctx, testutil.IDPrivacy, usecase.HistoryQuery{})
	if err != nil || full[0].Cutoff {
		t.Fatalf("full clone marked as cutoff: %+v", full)
	}
}
