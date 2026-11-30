package ui

import (
	"context"
	"reflect"
	"time"

	"vela/internal/domain"
)

// ensureLogFilterData starts one on-demand repository query per repository
// activation. Callbacks install data only for the same active frozen snapshot.
func (a *Workspace) ensureLogFilterData() {
	r, repo := a.repo(), a.Model.Active().Repository
	if repo.Root == "" || r.logFilterDataLoaded || r.logFilterDataRead != nil || a.ReadRepositoryLogFilters == nil {
		return
	}
	snapshot := repo.LogSnapshot
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	request := &readRequest{cancel: cancel}
	r.logFilterDataRead = request
	r.logFilterDataMessage = ""
	a.ReadRepositoryLogFilters(ctx, repo.Root, snapshot, func(data domain.CommitLogFilterData, err error) {
		if a.Model.Index < 0 || a.Model.Index >= len(a.repos) || a.repo() != r || r.logFilterDataRead != request ||
			a.Model.Active().Repository.Root != repo.Root || !reflect.DeepEqual(a.Model.Active().Repository.LogSnapshot, snapshot) {
			return
		}
		if err == nil {
			err = ctx.Err()
		}
		stopRead(&r.logFilterDataRead)
		if err != nil {
			r.logFilterDataMessage = "Could not load Log filter choices · " + err.Error()
			return
		}
		if len(data.Users) > 1000 || len(data.Paths) > 10000 {
			r.logFilterDataMessage = "Could not load Log filter choices · Git returned too many choices"
			return
		}
		r.logFilterData = data
		r.logFilterDataLoaded = true
		r.logFilterDataMessage = ""
		if chooser := r.logPathChooser; chooser != nil {
			chooser.loadPaths(a.repositoryLogPaths())
		}
	})
}

func (a *Workspace) cancelLogFilterDataRead() {
	if a.Model.Index >= 0 && a.Model.Index < len(a.repos) {
		stopRead(&a.repo().logFilterDataRead)
	}
}
