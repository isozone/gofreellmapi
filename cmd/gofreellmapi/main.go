package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gofreellmapi/internal/api"
	"gofreellmapi/internal/auth"
	"gofreellmapi/internal/catalog"
	"gofreellmapi/internal/config"
	"gofreellmapi/internal/decision"
	"gofreellmapi/internal/logx"
	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/router"
	"gofreellmapi/internal/search"
	"gofreellmapi/internal/store"
	webfs "gofreellmapi/web"
)

const banner = "GOFREELLMAPI gateway (Go)"

// version is injected at build time via -ldflags "-X main.version=<tag>".
var version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-version" || os.Args[1] == "--version") {
		_, _ = os.Stdout.WriteString("gofreellmapi " + version + "\n")
		return
	}
	cfg := config.Load()
	log.SetPrefix("[gofreellmapi] ")
	log.Println(banner, "version="+version, "addr="+cfg.Addr)

	encKey := resolveEncKey(cfg)
	st, err := store.Open(cfg.DBPath, encKey)
	if err != nil {
		log.Fatal("store: ", err)
	}
	defer st.DB.Close()

	// P6: dashboard server-log ring. warn/error rows are persisted (via the store)
	// so they survive a restart; the standard logger is tapped into it so the
	// dashboard shows the same lines the terminal does.
	logStore := logx.New(st)
	log.SetOutput(io.MultiWriter(os.Stderr, logx.NewTap(logStore, "[gofreellmapi] ")))
	// Backfill the live ring with durable warnings that preceded this restart.
	if rows, _ := st.ListServerLogs(200); len(rows) > 0 {
		for i := len(rows) - 1; i >= 0; i-- {
			logStore.Append(rows[i])
		}
	}

	// Bootstrap admin once (from env), if none exists.
	bootstrapAdmin(st, cfg)
	// If still no account, mint a one-time setup code (logged) for the AuthGate.
	if st.UserCount() == 0 {
		if _, ok := st.GetSetting("setup_code"); !ok || true {
			b := make([]byte, 5)
			_, _ = rand.Read(b)
			code := strings.ToUpper(hex.EncodeToString(b))
			_ = st.SetSetting("setup_code", code)
			log.Printf("no account yet — first-run setup code: %s (enter it in the dashboard if prompted)", code)
		}
	}

	reg := provider.NewRegistry()
	if n, err := buildRegistry(st, reg, cfg); err != nil {
		log.Println("build providers:", err)
	} else {
		log.Printf("providers from DB: %d", n)
	}
	if reg.Count() == 0 {
		log.Println("no providers in DB; falling back to env Agnes")
		if cfg.AgnesAPIKey != "" {
			for _, m := range []string{"agnes-3.0-flash", "agnes-2.5-flash"} {
				reg.Add(provider.NewOpenAICompat("agnes", m, cfg.AgnesBaseURL, cfg.AgnesAPIKey, cfg.UpstreamTimeout, cfg.MaxIdleConns))
			}
		}
	}


	unified, err := st.EnsureUnifiedToken()
	if err != nil {
		log.Fatal("unified token: ", err)
	}
	log.Printf("unified API token: %s (use as Bearer for /v1/*)", unified)

	sess := auth.NewSessions(12 * time.Hour)
	rt := router.New(reg, cfg.FirstByteBudget, cfg.RetryBudget)
	rt.SetCapCheck(func(id int64) bool { return !st.KeyRoutable(id) }) // skip disabled/invalid/over-cap keys
	rt.SetAttemptBudget(cfg.AttemptBudget)
	// P3: strategy picker with intelligence-rank metadata + profile resolver.
	// The meta map is rebuilt on every registry reload so new/changed models take
	// effect without a restart; the closure is cheap (map lookup, no SQL).
	rebuildModelMeta := func() {
		rows, err := st.ListEnabledModels()
		if err != nil {
			return
		}
		mm := make(map[string]router.ModelMeta, len(rows))
		for _, m := range rows {
			mm[m.Platform+":"+m.ModelID] = router.ModelMeta{IntelligenceRank: m.IntelligenceRank}
		}
		fn := func(platform, modelID string) router.ModelMeta {
			return mm[platform+":"+modelID]
		}
		rt.MetaLookup = fn
		rt.SetModelMetaLookup(fn)
	}
	rebuildModelMeta()
	picker := router.NewStrategyPicker(router.StrategyPriority, rt.Stats(), rt.MetaLookup)
	rt.SetStrategyPicker(picker)
	// Reload rebuilds the provider set and refreshes model metadata live.
	reload := func() error {
		if n, err := buildRegistry(st, reg, cfg); err != nil {
			return err
		} else if n > 0 {
			rebuildModelMeta()
		}
		return nil
	}
	// P3: auto:<profile> routing — resolve profile name to its model set
	rt.SetProfileResolver(func(profile string) map[string]bool {
		set, err := st.GetProfileModelSet(profile)
		if err != nil {
			return nil
		}
		return set
	})
	// P3: runtime-toggled settings (route strategy, sticky, prompt compression)
	if v, ok := st.GetSetting("route_strategy"); ok {
		rt.SetStrategy(router.Strategy(v))
	}
	if v, ok := st.GetSetting("sticky_enabled"); ok {
		_ = v // sticky flag consumed by the server via SetStickyRouting
	}
	if v, ok := st.GetSetting("prompt_compress"); ok {
		_ = v // consumed by the server via SetPromptCompression
	}

	catSvc, err := catalog.NewService(st, filepath.Dir(cfg.DBPath))
	if err != nil {
		log.Fatal("catalog service: ", err)
	}
	log.Println("catalog local public key:", filepath.Join(filepath.Dir(cfg.DBPath), "catalog-signing-pub.pem"))

	apiSrv := api.New(reg, rt, st, sess, unified)
	apiSrv.SetCatalog(catSvc)
	apiSrv.SetReload(reload)
	if st, err := os.Stat(cfg.StaticDir); err == nil && st.IsDir() && cfg.StaticDir != "" {
		apiSrv.SetStatic(cfg.StaticDir) // dev/source tree: serve live build
	} else {
		apiSrv.SetEmbeddedStatic(webfs.Dist) // single-binary release: embedded dashboard
	}
	apiSrv.SetCache(cfg.CacheEnabled, cfg.CacheTTL, cfg.CacheMaxEntries)
	// Runtime-toggled settings (from the dashboard) persist in the DB and win at boot.
	if v, ok := st.GetSetting("cache_enabled"); ok {
		apiSrv.SetCacheEnabled(v == "1")
	}
	if v, ok := st.GetSetting("cache_ttl_sec"); ok {
		if n, e := strconv.ParseInt(v, 10, 64); e == nil && n > 0 {
			apiSrv.SetCacheTTLSec(n)
		}
	}
	// P3: sticky routing + prompt compression (from persisted settings)
	if v, ok := st.GetSetting("sticky_enabled"); ok && v == "1" {
		apiSrv.SetStickyRouting(true)
	}
	if v, ok := st.GetSetting("prompt_compress"); ok && v == "1" {
		apiSrv.SetPromptCompression(true)
	}
	apiSrv.SetLogStore(logStore)
	apiSrv.SetSearch(search.NewClient())
	apiSrv.SetDecision(decision.NewClient())
	// P3: StrategyDecision routing — the decision engine picks the best
	// candidate; falls back to smartest ordering on timeout/error.
	rt.SetDecider(apiSrv.DecisionDecider())
	if cfg.CacheEnabled {
		log.Printf("response cache enabled (ttl=%s, max=%d)", cfg.CacheTTL, cfg.CacheMaxEntries)
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           apiSrv.Handlers(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		log.Printf("listening on %s (providers=%d)", cfg.Addr, reg.Count())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	// Periodically drop expired sessions so the in-memory map does not grow
	// without bound over a long-lived process.
	gcStop := make(chan struct{})
	go func() {
		t := time.NewTicker(1 * time.Hour)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				sess.GC()
				apiSrv.LoginRateLimiter().GC()
			case <-gcStop:
				return
			}
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	close(gcStop)
	log.Println("shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	log.Println("bye")
}

// resolveEncKey uses ENCRYPTION_KEY (64 hex) if set, else a file-backed key so
// encrypted api_keys survive restarts.
func resolveEncKey(cfg config.Config) []byte {
	if cfg.EncryptionKey != "" {
		if b, err := hex.DecodeString(strings.TrimSpace(cfg.EncryptionKey)); err == nil && len(b) == 32 {
			return b
		}
		log.Println("ENCRYPTION_KEY invalid (want 64 hex); using file-backed key")
	}
	dir := filepath.Dir(cfg.DBPath)
	kf := filepath.Join(dir, ".encryption-key")
	if b, err := os.ReadFile(kf); err == nil {
		if k, err := hex.DecodeString(strings.TrimSpace(string(b))); err == nil && len(k) == 32 {
			return k
		}
	}
	k := make([]byte, 32)
	_, _ = rand.Read(k)
	_ = os.WriteFile(kf, []byte(hex.EncodeToString(k)+"\n"), 0o600)
	log.Println("generated encryption key at", kf)
	return k
}

func bootstrapAdmin(st *store.Store, cfg config.Config) {
	if cfg.AdminEmail == "" || cfg.AdminPassword == "" {
		return
	}
	if _, _, ok, _ := st.GetUserByEmail(cfg.AdminEmail); ok {
		return
	}
	hash, err := auth.HashPassword(cfg.AdminPassword)
	if err != nil {
		log.Println("admin hash:", err)
		return
	}
	if _, err := st.AddUser(cfg.AdminEmail, hash); err != nil {
		log.Println("admin create:", err)
		return
	}
	log.Println("bootstrapped admin:", cfg.AdminEmail)
}

// buildRegistry (re)populates reg from the DB: for every enabled model it
// registers an OpenAI-compatible provider per enabled key of that model's
// platform, so the router has real (platform,key,model) candidates. Returns the
// number of providers registered.
// resolveOpenAIEndpoint derives the effective base URL + credential for a
// platform whose key encodes routing info. Cloudflare Workers AI uses an
// account-scoped OpenAI-compatible endpoint and a "account_id:api_token" key,
// so the base URL and bearer token are both parsed out of the stored key.
func resolveOpenAIEndpoint(platform, base, key string) (string, string) {
	if platform == "cloudflare" {
		if i := strings.Index(key, ":"); i >= 0 {
			acc := strings.TrimSpace(key[:i])
			tok := strings.TrimSpace(key[i+1:])
			if acc != "" {
				return "https://api.cloudflare.com/client/v4/accounts/" + acc + "/ai/v1", tok
			}
		}
	}
	return base, key
}

func isAnonSentinel(k string) bool {
	switch strings.TrimSpace(k) {
	case "", "no-key", "anonymous", "0000000000":
		return true
	}
	return false
}

func buildRegistry(st *store.Store, reg *provider.Registry, cfg config.Config) (int, error) {
	reg.Clear()
	provs, err := st.ListProviders()
	if err != nil {
		return 0, err
	}
	// platform -> base URL + decrypted keys
	type pkey struct {
		plain string
		id    int64
		proxy string
	}
	type plat struct {
		base string
		keys []pkey
		tm   int
	}
	plats := map[string]*plat{}
	for _, pv := range provs {
		p := &plat{base: pv.BaseURL, tm: int(pv.TimeoutMS)}
		keys, _ := st.ListKeys(pv.Platform)
		for _, k := range keys {
			if plain, derr := st.DecryptKey(k.ID); derr == nil {
				proxy, _ := st.GetKeyProxy(k.ID)
				p.keys = append(p.keys, pkey{plain, k.ID, proxy})
				if k.BaseURL != "" {
					p.base = k.BaseURL // per-key base URL wins (region-aware)
				}
			}
		}
		plats[pv.Platform] = p
	}
	n := 0
	add := func(platform, modelID string) {
		p := plats[platform]
		known := provider.Known[platform]
		base := ""
		var keys []pkey
		if p != nil {
			base = p.base
			keys = p.keys
		}
		if base == "" {
			base = known.URL // curated OpenAI-compat endpoint for this platform
		}
		to := cfg.UpstreamTimeout
		if p != nil && p.tm > 0 {
			to = time.Duration(p.tm) * time.Millisecond
		}
		if len(keys) > 0 {
			// A key may itself carry routing info (e.g. cloudflare account_id),
			// so resolve the effective base per key even when base is empty.
			added := false
			for _, key := range keys {
				// A stored anonymous/sentinel credential is NOT a real key on a
				// platform that requires one -> not routable (matches Node).
				if !known.Keyless && isAnonSentinel(key.plain) {
					continue
				}
				// Bespoke media/voice platforms always use their dedicated adapter, never
				// the generic OpenAI-compat path (they don't serve chat completions).
				if p, bespoke := newBespoke(platform, modelID, base, key.plain, to, key.id); bespoke {
					if p != nil {
						reg.Add(p)
						n++
					}
					added = true
					continue
				}
				eb, cred := resolveOpenAIEndpoint(platform, base, key.plain)
				if eb == "" {
					// Bespoke platforms that need a dedicated adapter
					switch platform {
					case "google":
						reg.Add(provider.NewGoogle(platform, modelID, key.plain, to).WithKeyID(key.id))
						n++
						added = true
					case "sail":
						reg.Add(provider.NewSail(platform, modelID, key.plain, to).WithKeyID(key.id))
						n++
						added = true
					case "puter":
						reg.Add(provider.NewPuter(platform, modelID, key.plain, to).WithKeyID(key.id))
						n++
						added = true
					case "aclide":
						reg.Add(provider.NewAclide(platform, modelID, key.plain, to).WithKeyID(key.id))
						n++
						added = true
					case "hfspaces":
						reg.Add(provider.NewHFSpaces(platform, modelID, base, key.plain, to).WithKeyID(key.id))
						n++
						added = true
					default:
						continue
					}
				} else {
					reg.Add(provider.NewOpenAICompat(platform, modelID, eb, cred, to, cfg.MaxIdleConns).WithKeyID(key.id).WithProxy(key.proxy))
					n++
					added = true
				}
			}
			if added {
				return
			}
		}
		if base == "" || !known.Keyless {
			// Keyless bespoke media platform (e.g. sttai): route with an empty credential
			// through its dedicated adapter, not the generic OpenAI-compat path.
			if p, bespoke := newBespoke(platform, modelID, base, "", to, 0); bespoke && p != nil {
				reg.Add(p)
				n++
			}
			return // no endpoint and no key: cannot route otherwise
		}
		// Known keyless endpoint: route with an empty credential.
		reg.Add(provider.NewOpenAICompat(platform, modelID, base, "", to, cfg.MaxIdleConns).WithKeyID(0))
		n++
	}
	// Chat: group by model_id so Candidates(model_id) follows the fallback chain
	// (priority asc within a group); order groups by best intelligence_rank so
	// 'auto' prefers stronger models.
	if models, err := st.ListEnabledModels(); err == nil {
		groups := map[string][]store.ModelRow{}
		maxRank := map[string]int{}
		for _, m := range models {
			groups[m.ModelID] = append(groups[m.ModelID], m)
			if m.IntelligenceRank > maxRank[m.ModelID] {
				maxRank[m.ModelID] = m.IntelligenceRank
			}
		}
		ids := make([]string, 0, len(groups))
		for id := range groups {
			ids = append(ids, id)
		}
		sort.SliceStable(ids, func(i, j int) bool { return maxRank[ids[i]] > maxRank[ids[j]] })
		for _, id := range ids {
			g := groups[id]
			sort.SliceStable(g, func(i, j int) bool { return g[i].Priority < g[j].Priority })
			for _, m := range g {
				add(m.Platform, m.ModelID)
			}
		}
	}
	// Media + embedding models share the adapter (it implements the media
	// capability interfaces too); keyed by their model id.
	for _, mod := range []string{"image", "audio", "video", "transcription"} {
		mm, _ := st.ListEnabledMedia(mod)
		for _, m := range mm {
			add(m.Platform, m.ModelID)
		}
	}
	em, _ := st.ListEnabledEmbeddings()
	for _, m := range em {
		add(m.Platform, m.ModelID)
	}
	return n, nil
}
