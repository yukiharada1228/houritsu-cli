// Command houritsu wires adapters to usecases. It contains no logic.
package main

import (
	"context"
	"os"
	"os/signal"
	"time"

	"github.com/yukiharada1228/houritsu-cli/internal/adapter/cli"
	"github.com/yukiharada1228/houritsu-cli/internal/adapter/gitstore"
	"github.com/yukiharada1228/houritsu-cli/internal/adapter/mdparser"
	"github.com/yukiharada1228/houritsu-cli/internal/adapter/presenter"
	"github.com/yukiharada1228/houritsu-cli/internal/adapter/sqliteindex"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

// version is set by GoReleaser (-ldflags "-X main.version=...").
var version = "dev"

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

func store(o cli.Options) *gitstore.Store {
	home, _ := os.UserHomeDir()
	path, _ := gitstore.Locate(o.Repo, os.Getenv, home)
	return gitstore.New(path)
}

// One process runs one command, so the git-backed repository is shared by
// the resolver and the usecase and memoizes repository-wide reads.
var lawsByOpts = map[cli.Options]*gitstore.Laws{}

func laws(o cli.Options) *gitstore.Laws {
	if l, ok := lawsByOpts[o]; ok {
		return l
	}
	l := &gitstore.Laws{Store: store(o), ParseDoc: mdparser.Parse, ParseMeta: mdparser.ParseFrontmatterOnly, Memoize: true}
	lawsByOpts[o] = l
	return l
}

func index(o cli.Options) *sqliteindex.Index {
	return sqliteindex.New(sqliteindex.Locate(store(o).Path, os.Getenv))
}

func resolver(o cli.Options) *usecase.LawResolver {
	l := laws(o)
	return &usecase.LawResolver{Index: index(o), Catalog: l, Amendments: l}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	deps := cli.Deps{
		Version: version,
		Doctor:  func(o cli.Options) *usecase.Doctor { return &usecase.Doctor{Repo: store(o), Index: index(o)} },
		Sync:    func(o cli.Options) *usecase.SyncRepo { return &usecase.SyncRepo{Repo: store(o), Clock: systemClock{}} },
		Search:  func(o cli.Options) *usecase.SearchLaws { return &usecase.SearchLaws{Resolver: resolver(o)} },
		Info:    func(o cli.Options) *usecase.GetInfo { return &usecase.GetInfo{Resolver: resolver(o), Laws: laws(o)} },
		TOC:     func(o cli.Options) *usecase.GetTOC { return &usecase.GetTOC{Resolver: resolver(o), Laws: laws(o)} },
		FullText: func(o cli.Options) *usecase.GetFullText {
			return &usecase.GetFullText{Resolver: resolver(o), Laws: laws(o)}
		},
		Article: func(o cli.Options) *usecase.GetArticle {
			return &usecase.GetArticle{Resolver: resolver(o), Laws: laws(o)}
		},
		History: func(o cli.Options) *usecase.GetHistory {
			l := laws(o)
			return &usecase.GetHistory{Resolver: resolver(o), Laws: l, History: l}
		},
		Diff: func(o cli.Options) *usecase.DiffVersions {
			l := laws(o)
			return &usecase.DiffVersions{Resolver: resolver(o), Laws: l, History: l}
		},
		Amendment: func(o cli.Options) *usecase.FindAmendment {
			return &usecase.FindAmendment{Resolver: resolver(o), History: laws(o)}
		},
		Grep: func(o cli.Options) *usecase.GrepText {
			l := laws(o)
			return &usecase.GrepText{Resolver: resolver(o), Searcher: l, Laws: l}
		},
		Presenter: func(o cli.Options) cli.Presenter {
			return presenter.Presenter{JSON: o.JSON}
		},
	}
	code := cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr, deps)
	stop()
	os.Exit(code)
}
