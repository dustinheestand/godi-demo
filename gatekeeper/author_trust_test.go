package gatekeeper

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
	"go.uber.org/fx"

	"github.com/dustinheestand/godi/fakesource"
	"github.com/dustinheestand/godi/scope"
	"github.com/dustinheestand/godi/source"
	"github.com/dustinheestand/godi-demo/domain"
)

type authorTrustController struct {
	profile    domain.AuthorProfile
	profileErr error
}

func setUpAuthorTrust(t *testing.T, scopeToken AuthorScope) (
	source.Source[AuthorScope, domain.TrustLevel],
	*authorTrustController,
) {
	t.Helper()
	ctrl := &authorTrustController{}
	sut := buildWithFx[source.Source[AuthorScope, domain.TrustLevel]](t,
		provideAuthorTrust(),
		fx.Supply(fakesource.Producing(t, scopeToken, &ctrl.profile, &ctrl.profileErr)),
	)
	return sut, ctrl
}

func TestAuthorTrustSource_derivesTrustLevel(t *testing.T) {
	scopeToken := opaqueAuthorScope{}
	cases := []struct {
		name    string
		profile domain.AuthorProfile
		want    domain.TrustLevel
	}{
		{
			name:    "untrusted with 2 recent incidents despite tenure and training",
			profile: domain.AuthorProfile{TenureDays: 1000, SecurityTrained: true, RecentIncidents: 2},
			want:    domain.TrustUntrusted,
		},
		{
			name:    "maintainer at exact 365d boundary",
			profile: domain.AuthorProfile{TenureDays: 365, SecurityTrained: true, RecentIncidents: 0},
			want:    domain.TrustMaintainer,
		},
		{
			name:    "trusted at 364d (one day below maintainer)",
			profile: domain.AuthorProfile{TenureDays: 364, SecurityTrained: true, RecentIncidents: 0},
			want:    domain.TrustTrusted,
		},
		{
			name:    "trusted at exact 90d boundary",
			profile: domain.AuthorProfile{TenureDays: 90, SecurityTrained: true, RecentIncidents: 0},
			want:    domain.TrustTrusted,
		},
		{
			name:    "standard at 89d (below trusted)",
			profile: domain.AuthorProfile{TenureDays: 89, SecurityTrained: true, RecentIncidents: 0},
			want:    domain.TrustStandard,
		},
		{
			name:    "standard when tenured but not security trained",
			profile: domain.AuthorProfile{TenureDays: 500, SecurityTrained: false, RecentIncidents: 0},
			want:    domain.TrustStandard,
		},
		{
			name:    "standard when tenured and trained with 1 recent incident",
			profile: domain.AuthorProfile{TenureDays: 500, SecurityTrained: true, RecentIncidents: 1},
			want:    domain.TrustStandard,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sut, ctrl := setUpAuthorTrust(t, scopeToken)
			ctrl.profile = tc.profile

			ctx := scope.Enter(t.Context(), scopeToken)
			got, err := sut(ctx, scopeToken)
			if err != nil {
				t.Fatalf("sut: %v", err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("TrustLevel mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestAuthorTrustSource_propagatesUpstreamProfileError(t *testing.T) {
	scopeToken := opaqueAuthorScope{}
	sut, ctrl := setUpAuthorTrust(t, scopeToken)
	boom := errors.New("profile failed")
	ctrl.profileErr = boom

	ctx := scope.Enter(t.Context(), scopeToken)
	if _, err := sut(ctx, scopeToken); !errors.Is(err, boom) {
		t.Fatalf("got err %v, want %v", err, boom)
	}
}
