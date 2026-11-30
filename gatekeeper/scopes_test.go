package gatekeeper

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
	"go.uber.org/fx"

	"github.com/dustinheestand/godi/fxscope"
	"github.com/dustinheestand/godi/scope"
	"github.com/dustinheestand/godi/source"
	"github.com/dustinheestand/godi-demo/domain"
)

type unhandledAuthorScope struct{}

func (unhandledAuthorScope) ThisIsAScope()  {}
func (unhandledAuthorScope) IsAuthorScope() {}

type stubCommitAuthorModule struct {
	fx.In
}

func (stubCommitAuthorModule) produce(_ context.Context, _ CommitPromoteScope) (domain.AuthorHandle, error) {
	return "carol", nil
}

func TestBoundaryAuthorHandle_routesSyncScopes(t *testing.T) {
	cases := []struct {
		name       string
		scopeToken AuthorScope
		want       domain.AuthorHandle
	}{
		{
			name: "DryRunScope",
			scopeToken: DryRunScope{Req: domain.DryRunRequest{
				Change: domain.ChangeSpec{Author: "alice"},
			}},
			want: "alice",
		},
		{
			name: "PromoteScope",
			scopeToken: PromoteScope{Req: domain.PromoteRequest{
				Release: domain.ReleaseEnvelope{Metadata: domain.ReleaseMeta{Initiator: "bob"}},
			}},
			want: "bob",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sut := buildWithFx[source.Source[AuthorScope, domain.AuthorHandle]](t, boundaryInputsModule())

			got, err := sut(t.Context(), tc.scopeToken)
			if err != nil {
				t.Fatalf("sut: %v", err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("AuthorHandle mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestBoundaryAuthorHandle_routesRegisteredAsyncCase(t *testing.T) {
	sut := buildWithFx[source.Source[AuthorScope, domain.AuthorHandle]](t,
		boundaryInputsModule(),
		fxscope.ProvideCase[AuthorScope](stubCommitAuthorModule.produce),
	)

	scopeToken := CommitPromoteScope{}
	ctx := scope.Enter(t.Context(), scopeToken)
	got, err := sut(ctx, scopeToken)
	if err != nil {
		t.Fatalf("sut: %v", err)
	}
	if diff := cmp.Diff(domain.AuthorHandle("carol"), got); diff != "" {
		t.Fatalf("AuthorHandle mismatch (-want +got):\n%s", diff)
	}
}

func TestBoundaryAuthorHandle_unhandledScopeReturnsError(t *testing.T) {
	sut := buildWithFx[source.Source[AuthorScope, domain.AuthorHandle]](t, boundaryInputsModule())

	if _, err := sut(t.Context(), unhandledAuthorScope{}); !errors.Is(err, scope.ErrUnhandledScope) {
		t.Fatalf("got err %v, want ErrUnhandledScope", err)
	}
}

func TestBoundaryEnvironment_extractsFromGateScopes(t *testing.T) {
	cases := []struct {
		name       string
		scopeToken GateScope
		want       domain.Environment
	}{
		{
			name:       "DryRunScope",
			scopeToken: DryRunScope{Req: domain.DryRunRequest{TargetTrack: domain.EnvStaging}},
			want:       domain.EnvStaging,
		},
		{
			name:       "PromoteScope",
			scopeToken: PromoteScope{Req: domain.PromoteRequest{Destination: domain.TargetDestination{Env: domain.EnvProd}}},
			want:       domain.EnvProd,
		},
		{
			name:       "CommitPromoteScope",
			scopeToken: CommitPromoteScope{Req: domain.CommitPromoteRequest{Env: domain.EnvDev}},
			want:       domain.EnvDev,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sut := buildWithFx[source.Source[GateScope, domain.Environment]](t, boundaryInputsModule())

			got, err := sut(t.Context(), tc.scopeToken)
			if err != nil {
				t.Fatalf("sut: %v", err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("Environment mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestBoundaryArtifactIDs_extractsFromGateScopes(t *testing.T) {
	cases := []struct {
		name       string
		scopeToken GateScope
		want       []domain.ArtifactID
	}{
		{
			name: "DryRunScope",
			scopeToken: DryRunScope{Req: domain.DryRunRequest{
				Change: domain.ChangeSpec{Artifacts: []domain.ArtifactID{"a1"}},
			}},
			want: []domain.ArtifactID{"a1"},
		},
		{
			name: "PromoteScope",
			scopeToken: PromoteScope{Req: domain.PromoteRequest{
				Release: domain.ReleaseEnvelope{Bundle: domain.ArtifactBundle{Refs: []domain.ArtifactID{"a2"}}},
			}},
			want: []domain.ArtifactID{"a2"},
		},
		{
			name:       "CommitPromoteScope",
			scopeToken: CommitPromoteScope{Req: domain.CommitPromoteRequest{Artifacts: []domain.ArtifactID{"a3"}}},
			want:       []domain.ArtifactID{"a3"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sut := buildWithFx[source.Source[GateScope, []domain.ArtifactID]](t, boundaryInputsModule())

			got, err := sut(t.Context(), tc.scopeToken)
			if err != nil {
				t.Fatalf("sut: %v", err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("ArtifactIDs mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestBoundaryArtifactID_extractsFromArtifactScope(t *testing.T) {
	sut := buildWithFx[source.Source[ArtifactScope, domain.ArtifactID]](t, boundaryInputsModule())

	got, err := sut(t.Context(), ArtifactScope{ArtifactID: "api@v1"})
	if err != nil {
		t.Fatalf("sut: %v", err)
	}
	if diff := cmp.Diff(domain.ArtifactID("api@v1"), got); diff != "" {
		t.Fatalf("ArtifactID mismatch (-want +got):\n%s", diff)
	}
}

func TestBoundaryCommitSHA_extractsFromCommitPromoteScope(t *testing.T) {
	sut := buildWithFx[source.Source[CommitPromoteScope, domain.CommitSHA]](t, boundaryInputsModule())

	got, err := sut(t.Context(), CommitPromoteScope{
		Req: domain.CommitPromoteRequest{CommitSHA: "sha1"},
	})
	if err != nil {
		t.Fatalf("sut: %v", err)
	}
	if diff := cmp.Diff(domain.CommitSHA("sha1"), got); diff != "" {
		t.Fatalf("CommitSHA mismatch (-want +got):\n%s", diff)
	}
}
