# CLAUDE.md — TN3270Proxy

Orientation for working in this repo. Read this first in a fresh session.

## What this is

A **TN3270 gateway**. It presents itself as a TN3270 *server* on the (eventually public)
internet, authenticates users against a local SQLite DB, shows a **group-filtered menu**
of internal TN3270 services, and **bridges** the user to the selected backend host. During
a bridged session, **PA3** returns the user to the menu (PA3 does nothing
on the proxy's own screens). **PF3** uniformly steps back one level: admin
sub-screen → admin menu → service menu → login screen → disconnect; PF3 at the
service menu is a logoff, and re-login re-evaluates groups.
Members of the reserved `ZZADMIN` group get an extra `A` menu entry opening a full-CRUD admin screen set (users / groups / services).
Every user gets a `0` menu entry opening **User Settings** (self change-password + self MFA enroll/re-enroll/disable); MFA is opt-in, and login enforcement is secret-first (any stored secret is verified regardless of the admin `mfa_required` flag).
An admin can set a per-user **User Settings Locked** flag (`user_settings_locked`) on a
user (e.g. a shared/guest account): it hides the `0` self-service entry and freezes the
account's MFA as admin-managed — a stored secret is still verified at login, but the
account is never force-enrolled (so a shared login can't be hijacked into holding the only
TOTP).
MOTD and login branding live in the DB (`documents` table, names `MOTD` / `BRANDING` /
`HELP-MENU`), managed via the admin **Documents** member list (admin menu option 8) — an
ISPF-style line editor with I/D/R prefix commands, a 76-column editable width, and
over-wide lines rendered read-only (yellow, re-import to change) — plus an
import-from-server-file form (pre-filled from the `MOTD_FILE` / `BRANDING_FILE` sysconfig
paths) and the `doc import`/`doc export` CLI verbs for provisioning and offline editing.
PF1 at the service menu opens a pageable help viewer rendering the `HELP-MENU` document
(stock text seeded at first run; admin-edited like the others; blank → inline NO HELP
AVAILABLE on the menu message line; `HELP-<panel>` is the naming convention for future
per-panel help).

The connect → login → menu → bridge core loop (the MVP) is **complete and on `main`**.
Remaining work is in `docs/superpowers/ROADMAP.md`.

## Key documents

- **Design/spec:** `docs/superpowers/specs/2026-06-03-tn3270-gateway-mvp-design.md`
- **MVP build plan (done):** `docs/superpowers/plans/2026-06-03-tn3270-gateway-mvp.md`
- **Remaining goals + how to start them:** `docs/superpowers/ROADMAP.md`

## Commands

```bash
go build ./...                 # build
go test ./...                  # all tests
go test ./... -race            # tests with race detector (bridge is concurrent — use this)
go fmt ./...                    # CI has a gofmt gate (ci.yml) — unformatted code fails the build
go build -o bin/tn3270proxy ./cmd/tn3270proxy
go build -o bin/dummy3270 ./cmd/dummy3270                     # demo/test TN3270 bridge target
./bin/dummy3270 -listen :3300                                 # run the dummy backend (no TLS, no auth, no logging)
# release build (stamps version):
go build -ldflags "-X main.version=v1.2.3" -o bin/tn3270proxy ./cmd/tn3270proxy

./bin/tn3270proxy version                                      # print resolved version and exit
./bin/tn3270proxy bootstrap -db proxy.db                      # create first admin (fresh system)
./bin/tn3270proxy seed -db proxy.db -file seed.example.json   # optional: bulk-load users/groups/services/trusted networks
./bin/tn3270proxy serve -db proxy.db -listen :2323            # run the proxy
./bin/tn3270proxy audit list -db proxy.db                      # query the audit trail
./bin/tn3270proxy audit prune -db proxy.db -older-than 90d     # retention cleanup
TN3270PROXY_MFA_KEY=$(openssl rand -base64 32) ./bin/tn3270proxy serve -db proxy.db   # serve with MFA enabled
./bin/tn3270proxy mfa reset-all -db proxy.db                   # break-glass: wipe all MFA enrollments (needs the key)
./bin/tn3270proxy doc import -db proxy.db -name MOTD -file motd.txt   # import a document (doc export round-trips)

./bin/tn3270proxy serve -db proxy.db -log-level debug -log-file proxy.json   # slog: stderr text + JSON file

.claude/skills/s3270-smoke-testing/smoke.sh    # automated 3270 protocol smoke test (s3270)

# container / release (GH #67):
docker build -t tn3270proxy .                       # multi-stage image (golang build → alpine runtime)
docker compose -f examples/docker-compose.yml up    # sample deployment
# tagged releases build via GoReleaser + GHCR multi-arch CI (.goreleaser.yaml, .github/).
```

Connect with a real 3270 emulator: `c3270 127.0.0.1:2323`.

## Architecture (package map)

```
cmd/tn3270proxy   main: subcommands `serve` (default), `seed`, `bootstrap`, `version`,
                  `audit list|prune`, `mfa reset-all` (break-glass), `doc import|export`,
                  and `quickstart`;
                  wires everything. `quickstart` provisions a fresh `-data` dir with
                  opinionated Docker defaults (admin + sample users + DEMO service →
                  dummy3270 + MFA key + self-signed cert + MOTD + SETUP-DEFAULTS.TXT);
                  idempotent, all-or-nothing; emits a config the existing `serve` consumes.
                  `var version = "dev"` is the ldflags injection point (`-X main.version=vX.Y.Z`);
                  resolved via internal/version. serve runs the fail-closed MFA key check
                  (mfaStartup: refuse to start if enrolled users exist but no key, or if the key
                  can't decrypt the MFA_KEY_CHECK sentinel) and injects the *mfa.Cipher.
cmd/dummy3270     main: tiny standalone TN3270 server (-listen, no TLS/DB/auth/logging)
                  used as a demo/test bridge target; wraps internal/dummy.
internal/config   Config{DBPath, Plain, TLS, Limits, Log, MFA}; Load(args) merges defaults<file<flags
                  (Log{Level,File}; flags -log-level/-log-file; level error|warn|info|debug).
                  Optional JSON file (tn3270proxy.json) defines plain+tls listeners, an
                  `mfa` section (key/key_file; env TN3270PROXY_MFA_KEY wins), and a
                  `limits` section (pre_auth_idle/idle/pre_auth_max as Go duration
                  strings, bridge_idle "disconnect"|"exempt", max_conns, max_per_ip;
                  defaults 2m/30m/5m, disconnect, 512, 16, max_per_ip 0 disables).
                  The old `limits.trusted_cidrs` key is REMOVED (DisallowUnknownFields
                  rejects it): trusted networks are DB-backed now, managed in the admin
                  UI (store/trusted_networks.go + server.StoreTrustChecker), applying to
                  new connections without a restart.
internal/logging  slog setup: New(level, file) → (*slog.Logger, io.Closer) writing
                  human-readable text to stderr always, plus optional JSON to a file
                  (multiHandler). ParseLevel(error|warn|info|debug). Wired in main; the
                  logger threads through the server seams (nil → slog.Default()).
internal/listen   Build(cfg) → []net.Listener (plaintext + tls.NewListener, immediate TLS).
internal/store    SQLite (modernc, pure-Go). Store + users/groups/services + group-gated
                  ListServicesForGroups. All Create* are idempotent (INSERT OR IGNORE).
                  Schema is versioned via PRAGMA user_version: migrate.go holds an
                  append-only `migrations` ledger run forward-only on Open (v1 = the
                  pre-versioning baseline), each step in its own transaction that stamps
                  the version; Open refuses a DB newer than the binary (ErrSchemaNewer)
                  and auto-backs-up (VACUUM INTO `<db>.pre-migrate-*.bak`) before
                  applying anything. Code-defined seed rows (ZZADMIN group,
                  sysconfig.Catalog defaults) live in `reconcileDefaults`, run every
                  Open OUTSIDE the ledger so new catalog entries reach existing DBs.
                  maintenance.go owns the reusable Backup primitive (future home of
                  Vacuum/IntegrityCheck/SchemaVersion). trusted_networks.go owns the
                  DB-backed trusted-network records (ParseTrustedCIDR normalizes a bare
                  IP to a host route; LoadTrustedPrefixes feeds the live trust check).
                  documents.go owns DB-resident text documents (MOTD / BRANDING /
                  HELP-MENU): Document{Name,Content,Lines(),LineCount()},
                  GetDocument/SetDocument/ListDocuments, NormalizeDocName (the single
                  choke point, canonical uppercase, rejects unknown names),
                  ReadDocumentFile (absolute-path required; rejects over
                  MaxDocumentBytes — 8 KiB — rather than truncating);
                  reconcileDefaults seeds MOTD and BRANDING as empty rows and
                  HELP-MENU with stock content via `documentDefaults` (INSERT OR IGNORE
                  at row creation — admin edits including blanking survive restarts and
                  upgrades, unlike MOTD/BRANDING which seed empty); migration v3
                  creates the documents table and does the one-time cutover import from
                  the legacy MOTD_FILE/BRANDING_FILE paths (truncating, non-fatal skip
                  for missing/unreadable/relative paths).
                  Names are canonical UPPERCASE: usernames, group names, and service
                  NAMEs fold to upper on create/lookup (the single choke point) and the
                  UNIQUE columns are COLLATE NOCASE. A service has a short uppercase
                  NAME identifier (A-Z/0-9, ≤8, dedup key — NormalizeServiceName) plus a
                  required mixed-case `description` label (≤40 — ValidateDescription);
                  hosts and passwords are NOT normalized.
                  Audit trail: `audit` table (UTC RFC3339, session-correlated) with
                  both an `actor` (who performed the action; auto-filled from the
                  logged-in principal by server's auditTrail) and `username` (the
                  subject affected, '' when none) column + RecordAudit/ListAudit/
                  PruneAudit; AuditFilter narrows by either lens (#73). Generic admin
                  CRUD leaves username empty (subject in detail); the admin-on-other
                  rows (mfa_enforced/cleared, settings_locked/unlocked) key username
                  to the subject and let actor auto-fill the admin.
                  MFA: users carry mfa_required/mfa_secret(encrypted base64, ''=not enrolled)/
                  mfa_enrolled_at/mfa_last_step(replay floor); Set/Clear/StoreMFAEnrollment/
                  UpdateMFAStep/CountEnrolledUsers/ResetAllMFA + Get/SetMFASentinel (the
                  MFA_KEY_CHECK row; not a sysconfig.Catalog entry, hidden from the admin form).
                  users also carry user_settings_locked (admin lock on self-service);
                  SetUserSettingsLocked toggles it.
internal/auth     Authenticate(ctx, UserStore, user, pass) → Identity{UserID,Username,Groups}.
                  bcrypt; uniform ErrInvalidCredentials (no username-enumeration leak).
internal/screens  Pure go3270 screen builders: LoginScreen(geom, status, branding []string, errMsg)
                  uses a branding-forward layout (not the three-band ISPF convention): rows 0–3
                  are a status header (centered title + Date/Time/System ID/Release block at
                  StatusBlockCol()); row 1 col 2 holds the red error field (truncated to avoid
                  the Time block); rows 4..BodyBottomRow()-1 render the passed-in branding
                  lines verbatim at col 0 (vertically centered when shorter, top-aligned/clipped
                  when taller; lines come from the DB BRANDING document via loginBranding);
                  BodyBottomRow() holds the User ID and Password credential fields (password
                  input reaches col 78); HelpRow() shows PF3=Disconnect. Cursor homes to
                  (BodyBottomRow(), 16). Deliberate exception — see docs/dev/ispf-style-guide.md §6.8.
                  MenuScreen(geom, svcs,
                  admin, settingsLocked, status, errMsg, page). The menu paginates (PF7/PF8) via
                  MenuPageBounds: global/stable numbering (the returned mapping covers ALL
                  services; only the current page's window renders, each row keeping its
                  global number), an `ITEMS x TO y OF z` indicator right-aligned on the
                  title row, and the `0`/`A` meta band flowing directly below the page's service rows
                  (one blank separator row after the last service row; no separator after the
                  empty-list placeholder; `0` omitted for settings-locked users; `A` takes the
                  anchor row when `0` is hidden — GH #133). It renders an
                  ISPF-style fixed grid (number col 0 / name col 6 / description col 17,
                  hard-cut 40) plus a
                  right-hand status block (MenuStatus: User ID / Date / Time / Terminal /
                  System ID / Release; paint-time clock passed in, not read) at
                  Geometry.StatusBlockCol(). Backend host/port stay hidden (admin-only).
                  All builders take a Geometry (first param; self-normalizing to 24×80)
                  with formula methods for the bottom-anchored rows (HelpRow, ErrorRow,
                  etc.), list page size, form capacity, and menu capacity.
                  Field-name constants: FieldUsername/Password/Error/Selection.
                  Admin screen builders: AdminMenuScreen(), and generic AdminListScreen/
                  AdminFormScreen (paging, line commands, delete confirm).
                  MFA screens: EnrollMFAScreen (issuer/account/chunked key + confirm code; the
                  otpauth URI is deliberately NOT shown — manual entry is the 3270 path) and
                  VerifyMFAScreen; FieldMFACode plus admin FieldMFARequired/Status/Clear.
                  Self-service: MenuScreen takes a settingsLocked param — when set, the
                  `0 User Settings` meta-row is omitted (the `A` admin row is unaffected);
                  unlocked users always see the `0` row. UserSettingsScreen renders the
                  self-scoped settings sub-menu (FieldUSOption); FieldCurrentPassword is
                  the step-up / change-password input.
                  Help viewer: HelpScreen (help.go) + HelpPageBounds build the PF1
                  help overlay — three-band ISPF, right-aligned `PAGE x OF y` indicator
                  on the title row, no input fields, cursor homes to {0,0};
                  Geometry.HelpPageSize drives pagination (PF7/PF8 with clamping; PF3
                  or ENTER returns to the menu on the same page).
internal/ui3270   Generic 3270 driver layer behind a Renderer seam (NewGo3270Renderer):
                  RunForm/RunList/RunSnapshotList drive form/list/detail screens + row
                  helpers, so the admin and self-service flows share one paging/line-command
                  engine. ui3270 row helpers are the non-screens-pkg way to place rows.
                  Editor widget (editor.go + editorscreen.go): EditorView/EditorAction/
                  EditorLine types + RunEditor driver + buildEditorScreen screen builder;
                  prefix commands applied via applyPrefix (I=insert-below/D=delete/
                  R=repeat, keyed by global line index, descending order, invalid command
                  vetoes the whole set); editorTextMax=76 editable columns (attribute +
                  2-char prefix input + text attribute + 76 text cols = 80); over-wide
                  lines render protected (yellow); pageBounds shared with list paging.
internal/sysconfig Catalog of runtime system parameters operators edit via the admin UI
                  (System ID, MOTD_FILE import path, BRANDING_FILE import path, MFA
                  issuer, #48 auth-throttle params, audit params). One Entry declaration
                  per param; the store seeds the default and the admin form builds from
                  the labels. MOTD_FILE and BRANDING_FILE are the DEFAULT IMPORT PATHS
                  for the admin Documents import form (pre-filled from these values) and
                  were the source for the v3 migration one-time cutover — they are NOT
                  the render source (rendered content lives in the documents table). The
                  MFA_KEY_CHECK sentinel is deliberately NOT a Catalog entry (hidden from
                  the form).
internal/mfa      Pure TOTP (RFC 6238, pquerna/otp, 80-bit/16-char base32) + AES-256-GCM
                  secret-at-rest. NewCipher/Seal/Open (ErrDecrypt on wrong key), GenerateSecret,
                  Chunk (ABCD EFGH…), Validate(secret, code, lastStep, now) → (ok, step) with
                  ±1-step skew + replay floor. No DB/network. Brute-force throttling
                  lives in internal/server (authThrottle, GH #48); mfa itself has none.
internal/bridge   The bespoke core. telnetProcessor parses one Telnet leg (forward 3270
                  data + IAC IAC / IAC EOR framing; answer negotiation locally; detect PA3
                  escape). Bridge(client, addr, termType, escapeAID, *tls.Config) dials
                  backend (nil = plaintext, non-nil = TLS) + relays both ways.
                  Cause = {Error,BackendClosed,ClientClosed,UserEscaped}.
                  Exported escape key: EscapeAIDPA3.
internal/dummy    Throwaway TN3270 server: pure go3270 screen builders (3 random
                  mockup welcome screens with a blinking red DUMMY3270 marker +
                  "Press PA3 to disconnect." footer) + a Telnet-negotiating
                  accept/repaint loop. No state, no logging.
internal/seed     SeedData/SeedUser/SeedService/SeedTrustedNetwork + Apply(): declarative
                  one-time seeding. NOT idempotent by design: Apply pre-flights and fails
                  loudly when any user/service/trusted network already exists ("seed is a
                  one-time tool"); passwords and trusted networks (ParseTrustedCIDR +
                  ValidateComment, in-file duplicates by canonical form) are pre-validated
                  so a mid-run rejection can't leave partial state. Parse is the strict
                  decoder runSeed uses: unknown keys rejected at every level
                  (DisallowUnknownFields) plus no trailing data after the object.
internal/quickstart First-run provisioning for the Docker quick-start. Provision(ctx,dir)
                  generates the data dir (proxy.db via store + seed, mfa.key, self-signed
                  cert, motd.txt, branding.txt, SETUP-DEFAULTS.TXT) and writes tn3270proxy.json LAST as
                  the "provisioned" marker. Detection: config present → no-op
                  (ErrAlreadyProvisioned); proxy.db without config → partial-dir error;
                  else fresh. Pure-Go cert (no openssl); shares GenPassword with bootstrap.
                  Seeds the documents table (DocMOTD / DocBranding) with the default
                  content at provision time; motd.txt and branding.txt remain on disk as
                  the import-path defaults (MOTD_FILE / BRANDING_FILE sysconfig values)
                  and as seeds for offline editing — the DB is the render source of truth.
                  Not the production path (see docs/install/08-security-hardening.md).
internal/version  Resolve(injected) string: returns injected when set by ldflags, otherwise
                  falls back to a 12-char VCS revision from runtime/debug.ReadBuildInfo
                  (+"-dirty" suffix when the working tree is modified). Resolved in
                  cmd/tn3270proxy and threaded as a string into Session.Release (the #53
                  menu status block); no lower package imports it.
internal/server   Session state machine (Negotiate→Login→Menu→Bridge loop) behind
                  Presenter/Bridger/Authenticator seams; go3270Presenter + realBridger are
                  the real impls; Server is the TCP accept loop (recovers per-conn panics);
                  ServeAll runs one Server per listener sharing a handler.
                  Term (negotiated terminal type + alt dimensions + codepage) is returned by
                  Negotiate and threaded through the Presenter and AdminPresenter seams;
                  rendering uses HandleScreenAlt (nil dev → 24×80 fallback).
                  MFA gate (session.go: mfaGate/mfaEnroll/mfaVerify behind EnrollMFA/VerifyMFA
                  Presenter methods) runs AFTER login-success, BEFORE the MOTD/menu — so MFA
                  status never leaks before a correct password. nil Session.MFA disables it;
                  the secret is generated in-memory and persisted (encrypted) only on a correct
                  confirm. PF3/idle returns to login. Session.Now seam makes TOTP deterministic
                  in tests. Login enforcement is secret-first: any stored secret is verified at
                  login regardless of mfa_required (so opt-in MFA is enforced; demoting
                  required=false on an enrolled user keeps verifying until the secret is cleared).
                  A user_settings_locked account skips the enrollment branch entirely (forced or
                  self-service); the verify branch is unchanged, and the menu/dispatch hide and
                  reject `0`.
                  loginBranding reads the BRANDING document from the DB fresh on each
                  login paint; maybeShowNews reads the MOTD document fresh on each
                  post-login MOTD gate. The old file-based BrandingRead/MOTDRead seams
                  are gone — content comes exclusively from the documents table.
                  PF1 is handled inside go3270Presenter.Menu via a lazy `help func()
                  ([]string, error)` param (Session.helpMenuLines, fresh DB read per
                  press) + runHelpViewer (presenter.go); empty or error result → inline
                  NO HELP AVAILABLE on the menu message line; the menu page the user was
                  on is preserved across the help round-trip.
                  adminFlow (admin.go, admin_users.go, admin_groups.go, admin_services.go,
                  admin_system.go sysparms form, admin_networks.go trusted networks,
                  admin_audit.go 72h RECENT-activity viewer + PTR detail, admin_sessions.go
                  Active Sessions + 'S' detail + PF11 disconnect, admin_documents.go
                  Documents member list E=editor / I=import + doc_update/doc_import audits) behind
                  AdminStore/AdminPresenter seams handles the `A`-entry CRUD flow.
                  Supporting files: registry.go (sessionRegistry, live-session
                  views/disconnect), trust.go (TrustChecker/StoreTrustChecker, DB-backed
                  per-accept), resolver.go (bounded PTR lookups), term.go (negotiated
                  Term + 24×80 normalize), handle_screen.go (silent PA/Clear AID loop).
                  userSettings flow (session.go, behind the UserSettings Presenter method)
                  handles the `0`-entry self-service: an adaptive menu (userSettingsActions)
                  offering self change-password (re-verify current via s.Authenticate,
                  new≠current) and MFA enroll/re-enroll/disable. confirmEnroll is the enroll
                  confirm-loop shared with the login mfaGate; a current-password step-up
                  (stepUpPassword) gates every MFA action; disable is allowed only when
                  !mfa_required. Failures fold into authThrottle; audits password_self /
                  mfa_enrolled / mfa_cleared(Detail=self-service). PF3 returns to the menu.
                  Auditor seam (best-effort store-backed auditing; nil disables) +
                  storeAuditor + per-connection auditTrail record session lifecycle events.
                  Hardening (GH #1, #18): idleConn enforces an idle *regime* the session
                  switches at each transition (idleRegime seam: armPreAuth/armPostAuth/
                  armBridge) — pre-auth (idle window + an absolute now+pre_auth_max ceiling
                  that does NOT slide, so a 1-byte/2min trickle can't hold a slot),
                  post-auth (plain idle window), bridge (idle window, or none when
                  bridge_idle=exempt). Post-auth idle at the menu/admin LOGS OUT to the
                  login screen (re-arming pre-auth) rather than disconnecting — audited as
                  logout{idle logout}; PF3-logoff audits as logout{user logoff}. Trusted
                  clients (DB-backed trusted networks, admin UI option 5) skip the
                  pre-auth timers and the per-IP cap
                  but still count toward the global cap. connLimiter (shared across listeners
                  by ServeAll(…, Limits)) claims a global slot BEFORE Accept (over-cap conns
                  wait in the kernel backlog) and enforces the per-IP cap after Accept by
                  closing. (Residual: accept-loop rework + user-idle-during-bridge are
                  deferred follow-ups; see #18/#19.)
                  Failed-auth throttling (GH #48): authThrottle (auththrottle.go)
                  applies per-username linear backoff (delay = AUTH_DELAY_BASE_SECS
                  * min(failcount, AUTH_MAX_TRIES), capped at 1h) shared across the
                  password (doLogin) and MFA (mfaVerify/mfaEnroll) failure paths;
                  one instance per handler, keyed on the normalized username
                  (IP-agnostic, so the web client's shared IP is fine), counts
                  reset on success and decay after AUTH_FAIL_WINDOW_MINS. The applied
                  delay is recorded in the auth_fail/mfa_failed audit Detail
                  (delay=Xs count=N). AUTH_DELAY_BASE_SECS=0 disables it.
```

Data flow: `main → Server.Serve` (accept) → `Session.Run` → `Presenter` (go3270 screens) /
`Authenticator` (auth+store) / `Bridger` (bridge). The `Presenter`/`Bridger` interfaces exist
so the session is unit-tested with fakes (no live 3270 client needed).

## Conventions

- **TDD.** Every package was built test-first; keep it that way. Run `go test ./... -race`.
- **Small, single-responsibility files**, one package per concern. `store` owns all SQL —
  no SQL leaks elsewhere. `screens` is pure rendering (no DB/network). `auth` never touches
  the network.
- **Interfaces for testability:** `auth.UserStore`, `server.Presenter/Bridger/Authenticator`.
  `*store.Store` satisfies `auth.UserStore`.
- **Reserved groups:** `ZZ*` (case-insensitive, `store.ReservedGroupPrefix`) group names are
  app-dictated; `store.AdminGroup` (`ZZADMIN`) is auto-created by `migrate()`. The admin UI
  can't create/delete `ZZ*` groups, only manage membership. Guardrails: no self-delete, never
  empty ZZADMIN, no self-demotion from ZZADMIN. Admin changes apply at the next menu render/login — live sessions are not
  re-evaluated.
- **Canonical uppercase names.** Usernames, group names, and service NAMEs are folded to
  uppercase in the store layer (the single choke point) so case-insensitive compares done
  Go-side (`slices.Contains(identity.Groups, store.AdminGroup)`) are correct as written.
  Service NAMEs are validated (A-Z/0-9, ≤8); `description` is the user-facing label.
  Passwords and service hosts are never normalized.
- **Schema changes go through the migration ledger.** A structural change or a
  data transform = append a new `{N, name, fn}` to `migrations` in
  `internal/store/migrate.go` (version exactly one above the last; never edit or
  reorder shipped steps); table rebuilds work because the runner disables foreign
  keys for the run and re-checks them. A new code-defined default (e.g. a
  `sysconfig.Catalog` entry) goes in `reconcileDefaults`, NOT a migration, so it
  reaches already-migrated DBs. Forward-only: rollback = restore the
  auto-written `*.bak` and run the old binary.
- **No credential logging, ever.** Lifecycle logging uses stdlib `log`; usernames are OK to
  log, passwords/Login() contents are not; `auth.HashPassword` is the single bcrypt path
  (seed + admin UI). Never log the MFA master key, a TOTP secret, or an entered code.
- **MFA master key is infra-level (GH #47):** sourced from `TN3270PROXY_MFA_KEY` (base64 of
  32 bytes) or config `mfa.key`/`mfa.key_file` (env wins), NEVER the runtime DB params. `serve`
  refuses to start if enrolled users exist but no key is set, or if the key can't decrypt the
  `MFA_KEY_CHECK` sentinel (wrong/rotated key). Recover a lost key with `tn3270proxy mfa
  reset-all` (wipes all enrollments; everyone re-enrolls). TOTP secrets are stored AES-256-GCM
  encrypted. ±1-step/replay is NOT a brute-force defense; per-attempt throttling is in
  internal/server (authThrottle, GH #48) — see the package map.
- **Commits:** conventional-ish prefixes (`feat:`/`test:`/`chore:`/`docs:`), small and focused.
- **Backend TLS:** implemented. A service dials over TLS when `services.tls` is set; the
  per-service `services.tls_verify` column (default on) controls certificate verification
  (system roots + hostname, browser-like). `verify:false` in seed JSON encrypts without
  authenticating (for self-signed internal hosts). ServerName is always the configured
  host — connect-by-IP with verify on needs an IP SAN. The escape AID
  (`Session.EscapeAID` / `bridge.EscapeAIDPA3`) remains the reserved hook meant to become
  configurable.

## Gotchas (learned the hard way)

- **Editor text fields are written unpadded:** `buildEditorScreen` writes text field
  content WITHOUT trailing-space padding so that the field's trailing positions stay NUL —
  3270 native insert mode requires NUL-filled trailing positions to shift characters right.
  Padding with spaces locks the keyboard on Insert. Do NOT "fix" this. The smoke script
  asserts mid-line insert works in the editor.
- **go3270 cursor:** `HandleScreen`'s initial cursor `(crow, ccol)` must be
  `(field.Row, field.Col + 1)` — a field's `Col` is the **attribute byte**, so input starts
  one column right. `(0,0)` or the field's own `Col` leaves the cursor in the wrong place.
  Unit tests do NOT catch this; only a real emulator does (s3270's status line reports
  cursor row/col — the smoke script asserts it; see the s3270-smoke-testing skill).
  Builders now own this (GH #33): each screen builder returns a `screens.Cursor` computed
  via the single `cursorAt(field)` helper (`internal/screens/cursor.go`), and presenters
  consume it instead of hardcoding coordinates — so moving a field moves its cursor
  automatically (an empty admin list homes to `{0,0}`). The smoke script asserts cursor
  row/col per screen as the regression guard.
- **Screen layout convention** (all screens are 0-based, 24 rows = 0..23): the **three-band
  ISPF layout** (GH #65) — a top band with the **centered title on row 0**, an optional
  **command line (`Option`/`Command ===>`) on row 1**, and the **red message line on row 2**;
  the **body from row 3**; and the **PF-key help on the last row** (`geom.HelpRow()`; 23 on a
  MOD 2). Cursor lands on the primary input field. New screens take a `screens.Geometry` (or
  the `internal/ui3270` row helpers) instead of hard-coding row numbers — MOD 3/4/5 clients get
  taller layouts, and body content stays within columns 0–79. Width adaptation is minimal and
  in progress: only the **title row** follows a wider screen (`screens.Geometry.CenterCol`
  centers on the full negotiated width, and `screens.titleRowIndicatorCol` steps the menu/help
  page indicator right of the title so its attribute byte cannot blank a title character).
  `internal/ui3270` still centers titles on a hard 80, so admin panel titles do not move on a
  MOD 5 — a known, documented mismatch. Unit tests assert field *names/content/
  color*, not row numbers — verify positioning in a real emulator. **The full CUA palette,
  three-band layout, PF-key map, and conscious deviations are specified in
  `docs/dev/ispf-style-guide.md` — all ISPF-layer screens follow it.** Two documented exceptions:
  MOTD/NEWS (chrome-less pre-ISPF TSO/READY layer) and the **login screen** (branding-forward
  layout, rows 0–3 status header, branding body, credential row at BodyBottomRow — see §6.8).
- **`go3270.NegotiateTelnet`** ends with a ~10ms read-drain loop that can discard early or
  fragmented client bytes (it runs before app data is expected). `HandleScreen` itself is
  safe (byte-by-byte, stops at IAC EOR). Watch for lost first keystrokes in emulator testing.
- **Bridge is Telnet-aware, not a raw copy:** each leg negotiates Telnet independently, so
  negotiation is answered locally and never forwarded. Do NOT "simplify" it to `io.Copy`.
- **Toolchain:** dependencies set the minimum `go` directive (`golang.org/x/crypto` v0.56.0
  requires Go ≥1.26); the toolchain auto-downloads. No cgo. `go.mod` keeps `go 1.26.0` as
  the language floor and a separate
  `toolchain go1.26.<patch>` directive selects the build toolchain — bump the latter to
  clear Go stdlib advisories from `govulncheck` (CI runs it), and to stay on a
  Go major that still gets patches. The `Dockerfile` build stage carries its own
  `FROM golang:1.N` pin and moves with it. Bumping the `go` line is a separate
  decision — it changes GODEBUG defaults, so it can change TLS behavior — and a Dependabot
  PR can raise it as a side effect (check its `go.mod` hunk). Policy and
  the full checklist: `docs/dev/dependencies.md`.
- **`tn3270proxy.json` in the repo root is auto-loaded by `serve`** and enables a TLS
  listener on :2324 — a second instance collides with a running one. `-listen` overrides
  only the plain addr (when the plain listener is enabled); if a config file sets
  `listeners.plain.enabled=false`, passing `-listen` is a fatal conflict error — it never
  silently enables plaintext on a gateway that deliberately disabled it. Pass `-config`
  with `"tls":{"enabled":false}` for throwaway instances (smoke.sh does this).
- Runtime `*.db` files and `/bin/` are gitignored — don't commit them.
- **MOTD/NEWS screen is deliberately chrome-less** (`internal/screens/news.go`):
  no title row, no PF-key help row — just red protected text and a `***` page
  gate, matching classic TSO/READY logon messages. This is an intentional
  exception to the "title on row 0, PF help on the last row" rule. Lines truncate
  at column 79; the gate floats one blank row below the last text line (row
  `len(page)+1`), so a full page lands it on the bottom row and a short page
  floats it up just below the content (like real TSO).

## Verifying a change actually works

Unit tests cover the packages, but the 3270 *protocol surface* (screens, cursor, negotiation,
PA3, bridging) is only truly verified against a real emulator + backend. The
**s3270-smoke-testing skill** (`.claude/skills/s3270-smoke-testing/`) automates the Task 15
checklist with s3270 (screen content, cursor position, non-display attributes, PA3/PF3,
bridging) — run it before declaring protocol-facing work done. A human pass in a live
emulator (c3270) remains the final word on visual polish.
