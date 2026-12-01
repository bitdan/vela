package application

import (
	"context"
	"errors"

	"vela/internal/domain"
)

var ErrFileNotInRevision = errors.New("file does not exist in the target revision")

// RepositoryLogReader pages one immutable set of reachable commits.
type RepositoryLogReader interface {
	ReadCommitLog(context.Context, string, domain.CommitLogSnapshot, int, int) (domain.CommitLogPage, error)
	ReadCommitLogFilters(context.Context, string, domain.CommitLogSnapshot) (domain.CommitLogFilterData, error)
}

type RepositoryReader interface {
	ReadRepository(context.Context, string) (domain.Repository, error)
	ReadFile(context.Context, string, string, domain.File) (domain.File, error)
}

type RepositoryRevisionTreeReader interface {
	ReadRevisionTree(context.Context, string, string, string) (domain.RevisionTree, error)
	ReadRevisionChanges(context.Context, string, string, int) ([]domain.File, error)
}

type RepositoryComparisonReader interface {
	ReadComparisonChanges(context.Context, string, domain.RevisionComparison, []string) ([]domain.ComparisonChangeGroup, error)
	ReadMissingBranchComparison(context.Context, domain.Repository, string) (domain.RevisionComparison, error)
	ReadBranchComparison(context.Context, domain.Repository, string, bool) (domain.RevisionComparison, error)
	ReadBranchPairComparison(ctx context.Context, repo domain.Repository, firstRef, secondRef string, includeFiles bool) (domain.RevisionComparison, error)
	ReadComparisonCommits(context.Context, string, domain.RevisionComparison, int, int) (domain.CommitLogPage, error)
}

type comparisonReadOwnerKey struct{}

type ComparisonReadOwner struct {
	TabID  string
	Bottom bool
}

// WithComparisonReadOwner keeps equal ranges in independent views cancellable.
func WithComparisonReadOwner(ctx context.Context, tabID string, bottom bool) context.Context {
	return context.WithValue(ctx, comparisonReadOwnerKey{}, ComparisonReadOwner{TabID: tabID, Bottom: bottom})
}

func ComparisonOwner(ctx context.Context) ComparisonReadOwner {
	owner, _ := ctx.Value(comparisonReadOwnerKey{}).(ComparisonReadOwner)
	return owner
}

type IndexWriter interface {
	UpdateIndex(context.Context, domain.Repository, bool, []domain.File) error
}

type CommitWriter interface {
	Commit(context.Context, domain.Repository, string, bool, ...CommitPolicy) error
}

// CommitPolicy is copied before dispatch so background work never reads UI state.
type CommitPolicy struct {
	Signing                           domain.CommitSigningPolicy
	Inspections                       CommitSettings
	WarnLarge, WarnNames              bool
	LargeFileMB                       float64
	ProtectedBranches, WarningConsent string
}

type RepositoryOperator interface {
	ExecuteRepositoryOperation(context.Context, domain.Repository, domain.RepositoryOperation) error
}

type RepositoryUpdater interface {
	UpdateRepository(context.Context, domain.Repository, domain.RepositoryOperation) (domain.UpdateResult, error)
}

type MergeDocumentReader interface {
	ReadMergeDocument(context.Context, domain.Repository, string) (domain.MergeDocument, error)
}

// RepositoryInitializer is the application port for creating a local repository.
type RepositoryInitializer interface {
	Initialize(ctx context.Context, directory, branch string) (string, error)
}

type RepositoryCloner interface {
	Clone(context.Context, string, string) (string, error)
}

type RepositoryNetworkCloner interface {
	CloneWithPolicy(context.Context, string, string, domain.NetworkPolicy) (string, error)
}

type RepositoryBlameReader interface {
	ReadBlame(context.Context, string, string, string) (domain.BlameDocument, error)
}

type RepositoryFileWriter interface {
	SaveFile(context.Context, domain.Repository, domain.File, string) (domain.File, error)
}

type RepositoryPatchReader interface {
	ReadPatch(context.Context, domain.Repository, string, string) (domain.PatchDocument, error)
}

type RepositoryFileHistoryReader interface {
	ReadFileHistory(ctx context.Context, root, revision, path string, offset, limit int) (domain.FileHistoryPage, error)
}

type RepositoryPatchExporter interface {
	ReadChangesPatch(context.Context, domain.Repository, string, []domain.File) (domain.PatchExport, error)
}

type PatchFileWriter interface {
	SaveNewPatch(context.Context, domain.Repository, string, string) error
}
