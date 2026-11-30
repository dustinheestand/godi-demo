package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"go.uber.org/fx"

	"github.com/dustinheestand/godi/scope"
	"github.com/dustinheestand/godi-demo/collab/auth"
	"github.com/dustinheestand/godi-demo/collab/clock"
	"github.com/dustinheestand/godi-demo/collab/ledger"
	"github.com/dustinheestand/godi-demo/collab/registry"
	"github.com/dustinheestand/godi-demo/domain"
	"github.com/dustinheestand/godi-demo/gatekeeper"
)

func main() {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	reg, led, clk := seedCollaborators(now)

	var (
		dryRun        *gatekeeper.DryRunHandler
		promote       *gatekeeper.PromoteHandler
		commitPromote *gatekeeper.CommitPromoteHandler
	)
	app := fx.New(
		fx.NopLogger,
		fx.Supply(reg, led, clk, gatekeeper.FreshnessConfig{MaxProdAge: 24 * time.Hour}),
		auth.Module(),
		clock.Module(),
		gatekeeper.ServiceModule(),
		fx.Populate(&dryRun, &promote, &commitPromote),
	)
	ctx := context.Background()
	if err := app.Start(ctx); err != nil {
		log.Fatalf("start app: %v", err)
	}
	defer func() { _ = app.Stop(ctx) }()

	callerCtx := auth.WithCaller(ctx, domain.Caller{Subject: "releng-bot", Team: "release", IsBot: true})
	artifacts := []domain.ArtifactID{"api@v2.4.0", "worker@v2.4.0", "web@v2.4.0"}

	// RPC 1: DryRunEvaluate (sync AuthorScope: Change.Author)
	dryResp, err := dryRun.Handle(callerCtx, domain.DryRunRequest{
		Change:      domain.ChangeSpec{Author: "alice", Artifacts: artifacts},
		TargetTrack: domain.EnvProd,
	})
	if err != nil {
		log.Fatalf("dryRun: %v", err)
	}
	fmt.Printf("DryRunEvaluate  -> allowed=%v trust=%s artifacts=%d ledgerRecords=%d\n",
		dryResp.Decision.Allowed, dryResp.Decision.InitiatorTrust, len(dryResp.Decision.Assessments), len(led.ListPromotions()))

	// RPC 2: PromoteRelease (sync AuthorScope: Release.Metadata.Initiator)
	promResp, err := promote.Handle(callerCtx, domain.PromoteRequest{
		Release: domain.ReleaseEnvelope{
			Metadata: domain.ReleaseMeta{Initiator: "alice", TicketID: "REL-9001"},
			Bundle:   domain.ArtifactBundle{Refs: artifacts},
		},
		Destination: domain.TargetDestination{Env: domain.EnvStaging},
	})
	if err != nil {
		log.Fatalf("promote: %v", err)
	}
	fmt.Printf("PromoteRelease  -> allowed=%v env=%s receipt=%s version=%d\n",
		promResp.Decision.Allowed, promResp.Receipt.Env, promResp.Receipt.PromotionID, promResp.Receipt.LedgerVersion)

	// RPC 3: CommitPromote (async AuthorScope: CommitSHA -> CommitRecord -> AuthorEmail -> AuthorHandle)
	rec := scope.NewRecorder()
	ciResp, err := commitPromote.Handle(scope.WithTracer(callerCtx, rec), domain.CommitPromoteRequest{
		CommitSHA: "deadbeef",
		Artifacts: artifacts,
		Env:       domain.EnvProd,
		TicketID:  "CI-9002",
	})
	if err != nil {
		log.Fatalf("commitPromote: %v", err)
	}
	fmt.Printf("CommitPromote   -> allowed=%v env=%s resolvedAuthor=%s receipt=%s version=%d\n\n",
		ciResp.Decision.Allowed, ciResp.Receipt.Env, ciResp.Decision.Initiator, ciResp.Receipt.PromotionID, ciResp.Receipt.LedgerVersion)

	fmt.Println("CommitPromote DAG trace (3 artifacts x 5 policy plugins + lazy async author resolution):")
	fmt.Print(rec.FormatSummary())
}

// slowStore wraps MemoryStore with a tiny delay so concurrent singleflight
// coalescing is easy to observe in the CLI trace.
type slowStore struct {
	*registry.MemoryStore
	delay time.Duration
}

func (s *slowStore) GetArtifact(ctx context.Context, id domain.ArtifactID) (domain.ArtifactRecord, error) {
	time.Sleep(s.delay)
	return s.MemoryStore.GetArtifact(ctx, id)
}

type fixedTime time.Time

func (f fixedTime) Now() time.Time { return time.Time(f) }

func seedCollaborators(now time.Time) (*registry.Registry, *ledger.Ledger, *clock.Clock) {
	mem := registry.NewMemoryStore()
	mem.PutCommit(domain.CommitRecord{SHA: "deadbeef", AuthorEmail: "alice@example.com"})
	mem.PutEmail("alice@example.com", "alice")
	mem.PutAuthor(domain.AuthorProfile{
		Handle:          "alice",
		TenureDays:      520,
		SecurityTrained: true,
		RecentIncidents: 0,
	})
	for _, id := range []domain.ArtifactID{"api@v2.4.0", "worker@v2.4.0", "web@v2.4.0"} {
		digest := "sha256:" + string(id)
		mem.PutArtifact(domain.ArtifactRecord{
			ID:        id,
			Digest:    digest,
			CommitSHA: "deadbeef",
			BuiltBy:   "alice",
			Signed:    true,
			CreatedAt: now.Add(-2 * time.Hour),
		})
		mem.PutVulnReport(digest, domain.VulnReport{
			ArtifactID: id,
			Critical:   0,
			High:       1, // allowed in prod ONLY for TrustMaintainer
			Medium:     3,
		})
	}
	return &registry.Registry{Store: &slowStore{MemoryStore: mem, delay: 8 * time.Millisecond}},
		&ledger.Ledger{Store: ledger.NewMemoryStore()},
		&clock.Clock{Source: fixedTime(now)}
}
