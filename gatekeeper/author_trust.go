package gatekeeper

import (
	"context"
	"fmt"

	"go.uber.org/fx"

	"github.com/dustinheestand/godi/scope"
	"github.com/dustinheestand/godi/source"
	"github.com/dustinheestand/godi-demo/domain"
)

func provideAuthorTrust() fx.Option {
	return fx.Provide(scope.Scoped(authorTrustModule.produce, scope.WithName("authorTrust")))
}

type authorTrustModule struct {
	fx.In

	Profile source.Source[AuthorScope, domain.AuthorProfile]
}

func (m authorTrustModule) produce(ctx context.Context, s AuthorScope) (domain.TrustLevel, error) {
	p, err := m.Profile(ctx, s)
	if err != nil {
		return domain.TrustUntrusted, fmt.Errorf("producing authorTrust: %w", err)
	}
	return deriveTrustLevel(p), nil
}

func deriveTrustLevel(p domain.AuthorProfile) domain.TrustLevel {
	if p.RecentIncidents >= 2 {
		return domain.TrustUntrusted
	}
	if p.TenureDays >= 365 && p.SecurityTrained && p.RecentIncidents == 0 {
		return domain.TrustMaintainer
	}
	if p.TenureDays >= 90 && p.SecurityTrained && p.RecentIncidents == 0 {
		return domain.TrustTrusted
	}
	return domain.TrustStandard
}
