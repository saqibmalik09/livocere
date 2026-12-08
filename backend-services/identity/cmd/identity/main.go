// identity — the Xani identity service.
//
//	identity serve    run the HTTP API (default)
//	identity migrate  apply pending SQL migrations
//	identity keygen   print a fresh PASETO seed + public key
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver

	"xani.dev/identity/internal/api"
	"xani.dev/identity/internal/auth"
	"xani.dev/identity/internal/authz"
	"xani.dev/identity/internal/blob"
	"xani.dev/identity/internal/broadcast"
	"xani.dev/identity/internal/call"
	"xani.dev/identity/internal/chat"
	"xani.dev/identity/internal/commission"
	"xani.dev/identity/internal/config"
	"xani.dev/identity/internal/contacts"
	"xani.dev/identity/internal/creator"
	"xani.dev/identity/internal/face"
	"xani.dev/identity/internal/gamerank"
	"xani.dev/identity/internal/games"
	"xani.dev/identity/internal/gifting"
	gstore "xani.dev/identity/internal/gifting/store"
	"xani.dev/identity/internal/legacyroles"
	"xani.dev/identity/internal/levels"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/media"
	"xani.dev/identity/internal/migrations"
	"xani.dev/identity/internal/notify"
	"xani.dev/identity/internal/paidcontact"
	"xani.dev/identity/internal/pkrank"
	"xani.dev/identity/internal/profile"
	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/refdata"
	"xani.dev/identity/internal/rewards"
	"xani.dev/identity/internal/roles"
	"xani.dev/identity/internal/salary"
	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/identity/internal/stories"
	"xani.dev/pkg/snowflake"
	"xani.dev/pkg/tokens"
)

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve()
	case "migrate":
		err = migrate()
	case "keygen":
		err = keygen()
	default:
		err = fmt.Errorf("unknown command %q (want serve|migrate|keygen)", cmd)
	}
	if err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func keygen() error {
	seed, err := tokens.NewSeed()
	if err != nil {
		return err
	}
	issuer, err := tokens.NewIssuer(seed)
	if err != nil {
		return err
	}
	fmt.Printf("PASETO_SEED=%s\n", seed)
	fmt.Printf("PASETO_PUBLIC=%s\n", issuer.PublicHex())
	return nil
}

func migrate() error {
	dbURL := os.Getenv("IDENTITY_DB_URL")
	if dbURL == "" {
		return errors.New("IDENTITY_DB_URL is required")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := migrations.Up(db); err != nil {
		return err
	}
	slog.Info("migrations applied")
	return nil
}

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	st, err := store.New(ctx, cfg.DBURL)
	if err != nil {
		return fmt.Errorf("db connect: %w", err)
	}
	defer st.Close()

	ids, err := snowflake.New(cfg.CellID, cfg.WorkerID)
	if err != nil {
		return err
	}
	if err := st.SeedSuperAdmin(ctx, ids.Next); err != nil {
		return fmt.Errorf("seed superadmin: %w", err)
	}
	issuer, err := tokens.NewIssuer(cfg.PasetoSeed)
	if err != nil {
		return err
	}

	var envGoogleIDs []string
	if cfg.GoogleClientIDs != "" {
		for _, id := range strings.Split(cfg.GoogleClientIDs, ",") {
			if id = strings.TrimSpace(id); id != "" {
				envGoogleIDs = append(envGoogleIDs, id)
			}
		}
	}
	cache, err := settings.New(ctx, st, envGoogleIDs)
	if err != nil {
		return fmt.Errorf("settings load: %w", err)
	}
	defer cache.Close()

	ref, err := refdata.New(ctx, st)
	if err != nil {
		return fmt.Errorf("refdata load: %w", err)
	}
	defer ref.Close()

	attempts := store.NewAttemptLogger(st, ids.Next)
	defer attempts.Close()

	// Until SMTP/SMS credentials are configured, codes go to the service log.
	// Every recovery flow still works end to end; only the delivery channel is
	// a stub, and swapping it is one Transport implementation.
	notifier := notify.NewDispatcher(notify.LogTransport{RevealCode: cfg.EchoCodes})
	defer notifier.Close()

	svc := auth.New(auth.Deps{
		Store:     st,
		Settings:  cache,
		RefData:   ref,
		Grants:    authz.NewEngine(st, ref),
		Notifier:  notifier,
		Attempts:  attempts,
		IDs:       ids,
		Issuer:    issuer,
		Google:    auth.NewGoogleVerifier(),
		Cell:      cfg.CellID,
		EchoCodes: cfg.EchoCodes,
	})

	// Realtime fan-out that the profile and media use cases publish onto: a save
	// on one device reaches the user's other devices without polling.
	hub := live.NewHub()

	// Media: bytes go to the object store, work goes to the outbox, and the
	// bounded worker pool turns originals into the playback ladder.
	objects, err := openBlob(cfg.Media)
	if err != nil {
		return fmt.Errorf("media store: %w", err)
	}
	tools := media.Tools{
		FFmpeg: cfg.Media.FFmpeg, FFprobe: cfg.Media.FFprobe,
		Threads: cfg.Media.FFmpegThreads, Preset: cfg.Media.FFmpegPreset,
	}
	if err := tools.Available(); err != nil {
		// Uploads still work (bytes land, posts are created in processing);
		// the worker will retry each job and the log says exactly what to install.
		slog.Error("media: processing disabled until ffmpeg is installed", "err", err)
	}
	limits := media.DefaultLimits
	limits.MaxVideoBytes = cfg.Media.MaxVideoMB << 20
	limits.MaxVideoSeconds = int32(cfg.Media.MaxVideoSeconds)
	limits.MaxImageBytes = cfg.Media.MaxImageMB << 20
	var worker *media.Worker
	fcmProject := os.Getenv("FCM_PROJECT_ID")
	fcmSender := push.New(push.ChainSource(
		func() ([]byte, string) { return cache.FCMCredentialsJSON(), fcmProject },
		push.FileSource(os.Getenv("FCM_CREDENTIALS_FILE"), fcmProject),
	))
	mediaPublic := strings.TrimRight(cfg.Media.PublicBase, "/")
	fcmSender.BrandImageURL = func() string {
		// The product logo when the dashboard set one; the favicon otherwise.
		key := strings.TrimSpace(cache.LogoKey())
		if key == "" {
			key = strings.TrimSpace(cache.FaviconKey())
		}
		if key == "" || mediaPublic == "" {
			return ""
		}
		return mediaPublic + "/" + strings.TrimLeft(key, "/")
	}
	pushes := push.NewDispatcher(st, fcmSender, ids.Next)
	go pushes.Run(ctx)
	mediaSvc := media.New(media.Deps{
		Store: st, Blob: objects, Hub: hub, IDs: ids.Next, Limits: limits, Push: pushes,
		Kick: func() {
			if worker != nil {
				worker.Kick()
			}
		},
	})
	worker, err = media.NewWorker(mediaSvc, st, objects, media.WorkerConfig{
		Tools: tools, WorkDir: cfg.Media.WorkDir, Concurrency: cfg.Media.Workers,
	})
	if err != nil {
		return err
	}
	worker.Start(ctx)
	defer worker.Stop()

	// Profile pictures have their own tiny pipeline: one square, stored under
	// its own prefix, written on the request path because the user is watching
	// their own face change. When ffmpeg is missing it stays nil and that one
	// endpoint answers 503 — the rest of the profile still works.
	avatars, err := media.NewAvatars(media.AvatarConfig{
		Blob: objects, Tools: tools, WorkDir: cfg.Media.WorkDir,
	})
	if err != nil {
		slog.Error("media: profile pictures disabled", "err", err)
		avatars = nil
	}
	// Gifting ladders: cached in memory, looked up on every name a client sees.
	levelSvc := levels.New(st, cfg.Media.PublicBase)
	profiles := profile.New(profile.Deps{
		Store: st, Hub: hub, IDs: ids.Next, Avatars: avatarsOrNil(avatars), Levels: levelSvc,
		// Dashboard-set wait between username changes, read live on each call.
		UsernameWindow: func() time.Duration { return time.Duration(cache.UsernameChangeDays()) * 24 * time.Hour },
	})
	// Live covers ride the same tiny inline pipeline under their own prefix.
	covers, err := media.NewLiveCovers(media.AvatarConfig{Blob: objects, Tools: tools, WorkDir: cfg.Media.WorkDir})
	if err != nil {
		slog.Error("media: live covers disabled", "err", err)
		covers = nil
	}
	// Audio-room photo backdrops ride the same pipeline under `lb/`.
	bgs, err := media.NewLiveBgs(media.AvatarConfig{Blob: objects, Tools: tools, WorkDir: cfg.Media.WorkDir})
	if err != nil {
		slog.Error("media: live backgrounds disabled", "err", err)
		bgs = nil
	}
	giftAssets, err := media.NewGiftAssets(objects, cfg.Media.WorkDir, 0)
	if err != nil {
		slog.Error("media: gift assets disabled", "err", err)
		giftAssets = nil
	}

	// Verified live time boots below; its calendar is shared by every
	// business-day window (paid contact, rewards, commission).
	timeSvc := livetime.New(livetime.Deps{
		Store: st, IDs: ids.Next, Settings: cache,
		Config: livetime.Config{HostBeat: 15 * time.Second, CohostBeat: 20 * time.Second, MaxLength: 12 * time.Hour},
	})

	// Paid chat & calls: senders pay receivers per message / call / minute
	// under console rules. Priced inside the chat send and call accept paths;
	// off by default (paid_contact.enabled) and then costs nothing per send.
	paidSvc := paidcontact.New(paidcontact.Deps{
		Store: st, IDs: ids.Next, Settings: cache, Time: timeSvc, Hub: hub, Wallets: profiles,
		Notifier: &rewards.HubNotifier{Store: st, Hub: hub, FCM: pushes, IDs: ids.Next},
	})

	// Chat: messages fan out on the same hub as everything else (one stream per
	// device); attachments land under their own prefix in the object store; the
	// disappearing-message sweeper runs here until a scheduler owns it.
	chatSvc := chat.New(chat.Deps{
		Store: st, Blob: objects, Hub: hub, IDs: ids.Next, Tools: tools, Work: cfg.Media.WorkDir, Push: pushes,
		Paid: paidSvc,
	})
	chatSvc.Start(ctx)

	// Calls: signalling rides the same per-user stream; media is peer-to-peer
	// or on the SFU we run. Live rooms share the SFU token minter.
	rtc := cfg.RTC
	callPush := &push.Bridge{Store: st, Sender: fcmSender}
	go push.RunCampaigns(ctx, st, fcmSender, ids.Next)
	callSvc := call.New(call.Deps{
		Store: st, Hub: hub, IDs: ids.Next, Presence: chatSvc, Push: callPush, Chat: chatSvc, Paid: paidSvc,
		Config: call.Config{
			StunURLs: rtc.StunURLs, TurnHost: rtc.TurnHost, TurnSecret: rtc.TurnSecret,
			TurnTLSPort: rtc.TurnTLSPort, TurnTTL: time.Duration(rtc.TurnTTLMin) * time.Minute,
			SFUURL: rtc.SFUURL, SFUKey: rtc.SFUKey, SFUSecret: rtc.SFUSecret,
			RingTimeout:    time.Duration(rtc.RingTimeoutSec) * time.Second,
			ReconnectGrace: time.Duration(rtc.ReconnectGraceSec) * time.Second,
			MaxDuration:    time.Duration(rtc.MaxCallHours) * time.Hour,
			MaxParticipant: rtc.MaxParticipants,
		},
	})
	callSvc.Run(ctx)
	// Verified live time: the ledger every room and seat write shares a
	// transaction with. Boots first (adopts open segments from before this
	// process), then the room layer rebuilds its stage from it; stops last,
	// after the room layer, with a final checkpoint of every open proof.
	timeSvc.Boot(ctx, time.Now())
	if _, err := timeSvc.Reload(ctx, time.Now()); err != nil {
		return fmt.Errorf("live time reload: %w", err)
	}
	workersCtx, stopWorkers := context.WithCancel(context.Background())
	go timeSvc.RunCheckpoints(workersCtx)
	go timeSvc.RunAggregator(workersCtx)
	go timeSvc.RunReconciler(workersCtx)
	go timeSvc.RunPartitionMaintainer(workersCtx)
	// Rooms that ended without a ledger row (before the ledger existed, or
	// while a close could not be written) get a historical row from the room
	// record, so a host's past lives are listed rather than silently missing.
	// Bounded per boot; keyset-paged; idempotent on the segment ref.
	go func() {
		n, err := timeSvc.Backfill(workersCtx, 50_000)
		if err != nil && workersCtx.Err() == nil {
			slog.Warn("live time backfill", "rooms", n, "err", err)
		} else if n > 0 {
			slog.Info("live time backfill", "rooms", n)
		}
	}()
	defer func() {
		stopWorkers()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		timeSvc.Shutdown(shutdownCtx, time.Now())
	}()

	// Live rewards: reads the time ledger, never writes it. Hints from the
	// room layer are an accelerator; its own sweeper is the guarantee.
	rewardSvc, err := rewards.New(ctx, rewards.Deps{
		Store: st, IDs: ids.Next, Settings: cache, Time: timeSvc, Wallets: profiles,
		Notifier: &rewards.HubNotifier{Store: st, Hub: hub, FCM: pushes, IDs: ids.Next},
		Instance: timeSvc.InstanceID(),
	})
	if err != nil {
		return fmt.Errorf("live rewards: %w", err)
	}
	go rewardSvc.Run(workersCtx)

	// Gifting engine: its own pool on the same database (a gift storm cannot
	// starve login or chat), its own schema, and only interfaces between it
	// and the rest of the service. Levels and live-reward gift conditions
	// ride the gift transaction as hooks supplied here.
	giftStore, err := gstore.New(ctx, cfg.DBURL, gstore.Options{MaxConns: int32(cfg.GiftingPoolMax)})
	if err != nil {
		return fmt.Errorf("gifting db connect: %w", err)
	}
	defer giftStore.Close()
	giftRel := &gifting.StoreRelations{St: st, GSt: giftStore, Settings: cache}
	giftSvc, err := gifting.New(gifting.Deps{
		Store: giftStore, Ledger: st, Relations: giftRel, Levels: giftLevels{levelSvc}, Settings: cache,
		Roles: giftRoles{ref}, Calendar: giftCalendar{timeSvc}, Publisher: giftPublisher{hub}, IDs: ids.Next,
		Hooks:     []gstore.TxHook{broadcast.LevelsHook(), broadcast.RewardsHook(rewardSvc)},
		MediaBase: cfg.Media.PublicBase,
	})
	if err != nil {
		return fmt.Errorf("gifting: %w", err)
	}
	giftSvc.SetBriefs(giftRel)
	if err := giftSvc.Warm(ctx); err != nil {
		// Rules load lazily on the first gift; a cold start is not fatal.
		slog.Warn("gifting: rules not warmed", "err", err)
	}
	if cfg.HasRole("gifting-worker") {
		go gifting.NewWorkers(giftSvc, giftNotifier{st: st, hub: hub, fcm: pushes}).Run(workersCtx)
	}

	liveSvc := broadcast.New(broadcast.Deps{
		Store: st, Hub: hub, IDs: ids.Next, Rooms: callSvc.Rooms(), Time: timeSvc, Rewards: rewardSvc, Gifting: giftSvc,
		Wallets: profiles, Policy: cache, MediaBase: cfg.Media.PublicBase, Levels: levelSvc, Push: pushes,
		Config: broadcast.Config{
			HLSBase: rtc.LiveHLSBase, SFUViewers: rtc.LiveSFUSeats, MaxGuests: rtc.LiveMaxGuests,
		},
	})
	// Reloads rooms still open from before this process started (a deploy
	// must not end anyone's broadcast) and runs presence sweeps + flushes.
	liveSvc.Run(ctx)
	defer liveSvc.Shutdown(context.Background())

	// Stories: 24-hour status on the same object store; sweeps hourly.
	storySvc := stories.New(stories.Deps{Store: st, Blob: objects, Hub: hub, IDs: ids.Next})
	storySvc.Run(ctx)

	// Role engine: definitions, memberships (upline/downline), approvals,
	// referral codes. Sweeps expired requests every five minutes.
	rolesSvc := roles.New(roles.Deps{
		Store: st, Ref: ref, Grants: svc.Grants(), Settings: cache, Hub: hub, Push: pushes, IDs: ids.Next,
	})
	go rolesSvc.Run(ctx)

	// Legacy role import: previous app's role holders matched by email,
	// placed through ordinary pending requests. Idle until
	// legacy_roles.enabled is switched on in the dashboard; removable later.
	legacySvc := legacyroles.New(legacyroles.Deps{Store: st, Ref: ref, Roles: rolesSvc, Profile: profiles, Settings: cache})
	go legacySvc.Run(workersCtx)

	// Self-service account deletion: closes accounts whose 24-hour grace window
	// has passed. Soft only — state goes to deleted and sessions are revoked;
	// signing in before the window ends cancels the request.
	go svc.RunDeletionPurge(workersCtx)

	// Face verification: bounded queue in front of the local xani-face sidecar
	// (detect + embed + anti-spoof), pgvector duplicate search, fail-closed.
	// Off until face.enabled is flipped in the dashboard.
	faceSvc := face.New(face.Deps{
		Store: st, Blob: objects, Settings: cache, IDs: ids.Next,
		SidecarURL: os.Getenv("FACE_SVC_URL"),
		Workers:    envInt("FACE_WORKERS", 3),
		OnVerified: rewardSvc.FaceVerified,
	})
	faceSvc.Run(workersCtx)

	gamesSvc := &games.Service{
		Profiles:  profiles,
		Catalog:   games.NewCatalogSource(),
		MediaBase: cfg.Media.PublicBase,
	}

	// Role commission: platform-funded tiered share of downline gift
	// diamonds for admin-selected roles. Periods settle when they close;
	// every write is idempotent, so the workers re-run safely.
	commissionSvc := commission.New(commission.Deps{
		Store: st, IDs: ids.Next, Time: timeSvc, Wallets: profiles,
		Notifier: &rewards.HubNotifier{Store: st, Hub: hub, FCM: pushes, IDs: ids.Next},
	})
	go commissionSvc.Run(workersCtx)
	// Target salary: fixed diamonds when a downline hits X members / Y
	// amount inside each team. Same calendar and claim path as commission;
	// never a percentage. Roles are picked from the existing list.
	salarySvc := salary.New(salary.Deps{
		Store: st, IDs: ids.Next, Time: timeSvc, Wallets: profiles,
		Notifier: &rewards.HubNotifier{Store: st, Hub: hub, FCM: pushes, IDs: ids.Next},
	})
	go salarySvc.Run(workersCtx)
	// Paid contact claim-expiry sweeper (idempotent; safe to re-run).
	go paidSvc.Run(workersCtx)

	// Creator rewards: milestone evaluation (throttled on-demand from the
	// API, plus this bounded sweeper so bonuses land even for creators who
	// never open the screen). Granting is idempotent in the database.
	creatorSvc := creator.New(creator.Deps{Store: st, Settings: cache, IDs: ids.Next})
	go creatorSvc.Run(workersCtx)

	// Game winning ranking: levels on cumulative game winnings, one reward
	// per level, paid the way commission pays a period. Grading is throttled
	// on-demand plus a bounded sweeper, and every grant is keyed in the
	// database, so the two paths can overlap without ever paying twice.
	gameRankSvc := gamerank.New(gamerank.Deps{
		Store: st, IDs: ids.Next, Time: timeSvc, Wallets: profiles,
		Notifier: &rewards.HubNotifier{Store: st, Hub: hub, FCM: pushes, IDs: ids.Next},
	})
	go gameRankSvc.Run(workersCtx)

	// PK winning ranking: eligible Random-PK wins → admin-configured ladder
	// + snap-style daily streak + monthly profile badge. The engine listens
	// for PkFinished from broadcast; wire the sink here so no PK that lands
	// before now is counted (worker ctx + broadcast are already up).
	pkRankSvc := pkrank.New(pkrank.Deps{
		Store: st, IDs: ids.Next, Time: timeSvc, Settings: cache,
		Wallets:  profiles,
		Notifier: &rewards.HubNotifier{Store: st, Hub: hub, FCM: pushes, IDs: ids.Next},
	})
	liveSvc.SetPkSink(pkRankSvc)
	go pkRankSvc.Run(workersCtx)

	// Find friends: privacy-preserving contact matching (hashes only). The
	// one-time backfill of existing accounts' own-number hashes runs in the
	// background so phones registered before this deploy become discoverable
	// without a request-path cost.
	contactsSvc := contacts.New(st)
	go contactsSvc.Backfill(ctx)

	server := &http.Server{
		Addr: cfg.Addr,
		Handler: api.New(api.Deps{
			Auth: svc, Settings: cache, Profiles: profiles, Media: mediaSvc, Chat: chatSvc,
			Games: gamesSvc, Calls: callSvc, Live: liveSvc, Stories: storySvc, LiveCovers: covers, LiveBgs: bgs, GiftAssets: giftAssets,
			Store: st, IDs: ids.Next, Hub: hub, MediaBase: cfg.Media.PublicBase, WebBase: cfg.WebBase, Levels: levelSvc,
			Push:           pushes,
			Roles:          rolesSvc,
			Faces:          faceSvc,
			Rewards:        rewardSvc,
			Gifting:        giftSvc,
			Creator:        creatorSvc,
			Commission:     commissionSvc,
			Salary:         salarySvc,
			GameRank:       gameRankSvc,
			PkRank:         pkRankSvc,
			PaidContact:    paidSvc,
			Contacts:       contactsSvc,
			Legacy:         legacySvc,
			ReconnectGrace: time.Duration(rtc.ReconnectGraceSec) * time.Second,
			MetricsToken:   os.Getenv("METRICS_TOKEN"),
		}),
		// Header read stays tight so slowloris cannot hold sockets open.
		// Body and response deadlines are per-handler: JSON endpoints use the
		// defaults below; media part uploads and the profile stream extend
		// through http.ResponseController so a multi-MB Spaces PUT is not cut
		// mid-flight (a global 15s WriteTimeout was returning empty/HTML to the
		// app, which showed "The server sent something unexpected").
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	if cfg.HasRole("api") {
		go func() {
			slog.Info("identity listening", "addr", cfg.Addr, "app", cache.AppName(), "cell", cfg.CellID, "roles", cfg.Roles)
			if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- err
			}
		}()
	} else {
		slog.Info("identity worker only", "roles", cfg.Roles, "cell", cfg.CellID)
	}

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}

// envInt reads an integer env var with a default.
func envInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n := 0
	if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n <= 0 {
		return def
	}
	return n
}

// avatarsOrNil keeps a nil *media.Avatars out of the interface. Assigning a
// typed nil directly makes `s.avatars == nil` false, so the service would call
// through it and panic instead of answering 503.
func avatarsOrNil(a *media.Avatars) profile.Avatars {
	if a == nil {
		return nil
	}
	return a
}

// openBlob selects the object store from config.
func openBlob(cfg config.MediaConfig) (blob.Store, error) {
	switch cfg.Store {
	case "s3":
		return blob.NewS3(blob.S3Config{
			Endpoint: cfg.S3Endpoint, Bucket: cfg.S3Bucket, Prefix: cfg.S3Prefix, Region: cfg.S3Region,
			AccessKey: cfg.S3Access, SecretKey: cfg.S3Secret, PathStyle: cfg.S3Path,
		})
	default:
		return blob.NewFS(cfg.FSRoot)
	}
}
