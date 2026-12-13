//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

func countRows(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}

// newIntegrationAccount inserts an account with unique username and email.
func newIntegrationAccount(t *testing.T, repo *postgres.AccountRepository, suffix string) *domain.Account {
	t.Helper()
	tag := uuid.NewString()[:8]
	username := "it-" + suffix + "-" + tag
	email := username + "@example.test"
	hash := "integration-hash-" + suffix
	account := &domain.Account{
		ID:           uuid.New(),
		Username:     &username,
		Email:        &email,
		PasswordHash: &hash,
		Plan:         domain.PlanFree,
		CreatedAt:    time.Now().UTC().Truncate(time.Microsecond),
	}
	require.NoError(t, repo.Create(context.Background(), account))
	return account
}

// newPre047Account inserts an account row using the pre-047 schema
// (passphrase_hash / passphrase_blind_index) for tests pinned to migrations < 47.
func newPre047Account(t *testing.T, pool *pgxpool.Pool, suffix string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	idx := "pre047-" + suffix + "-" + uuid.NewString()[:8]
	_, err := pool.Exec(context.Background(), `
		INSERT INTO accounts (id, passphrase_hash, passphrase_blind_index, plan, created_at)
		VALUES ($1, $2, $3, 'free', $4)`,
		id, "pre047-hash-"+suffix, idx, time.Now().UTC().Truncate(time.Microsecond))
	require.NoError(t, err)
	return id
}

func newIntegrationTrigger(t *testing.T, repo *postgres.TriggerRepository, ownerType domain.OwnerType, ownerID, accountID, createdBy uuid.UUID, name string, visibility domain.TriggerVisibility) *domain.Trigger {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	trigger := &domain.Trigger{
		ID:         uuid.New(),
		AccountID:  accountID,
		OwnerType:  ownerType,
		OwnerID:    ownerID,
		CreatedBy:  createdBy,
		Name:       name + "-" + uuid.NewString()[:8],
		Tags:       []string{},
		Visibility: visibility,
		EventMode:  domain.EventModeBoth,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	require.NoError(t, repo.Create(context.Background(), trigger))
	return trigger
}

func TestAccountRepository_RequestDeletionAndPurge(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	groupRepo := postgres.NewGroupRepository(db.DB)
	paneRepo := postgres.NewPaneRepository(db.DB)
	apiKeyRepo := postgres.NewAPIKeyRepository(db.DB)
	refreshTokenRepo := postgres.NewRefreshTokenRepository(db.DB)
	sessionRepo := postgres.NewSessionRepository(db.DB)
	loginEventRepo := postgres.NewLoginEventRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	memberRepo := postgres.NewTenantMemberRepository(db.DB)
	accessRepo := postgres.NewTriggerAccessRepository(db.DB)
	invitationRepo := postgres.NewTriggerInvitationRepository(db.DB)
	tenantInvitationRepo := postgres.NewTenantInvitationRepository(db.DB)

	t.Run("erases the account and everything it owns, leaving other accounts intact", func(t *testing.T) {
		accountA := newIntegrationAccount(t, accountRepo, "owner")
		accountB := newIntegrationAccount(t, accountRepo, "other")
		suffix := uuid.NewString()[:8]

		// Account-owned trigger with one event.
		accountTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, accountA.ID, accountA.ID, accountA.ID, "account-trigger", domain.VisibilityPrivate)
		require.NoError(t, eventRepo.BulkInsert(ctx, []*domain.Event{
			domain.NewEvent(accountTrigger.ID, json.RawMessage(`{}`), domain.PlanFree, &accountA.ID, domain.AuthTypeJWT),
		}))

		// Solo tenant owned by A, with a tenant-owned trigger and event.
		soloTenant := domain.NewTenant(accountA.ID, "Solo", "solo-"+suffix, nil)
		require.NoError(t, tenantRepo.Create(ctx, soloTenant))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(soloTenant.ID, accountA.ID, domain.TenantRoleOwner, nil)))
		tenantTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, soloTenant.ID, uuid.Nil, accountA.ID, "tenant-trigger", domain.VisibilityPrivate)
		require.NoError(t, eventRepo.BulkInsert(ctx, []*domain.Event{
			domain.NewEvent(tenantTrigger.ID, json.RawMessage(`{}`), domain.PlanFree, &accountA.ID, domain.AuthTypeJWT),
		}))

		// Group owned by A and a pane attached to the account trigger.
		group := domain.NewGroup(accountA.ID, "A group", "#3B82F6", "folder")
		require.NoError(t, groupRepo.Create(ctx, group))
		pane := domain.NewPane(accountA.ID, domain.PaneScopeTrigger, accountTrigger.ID, "Pane", domain.PaneConfig{
			Viz:       domain.PaneVizBars,
			Dimension: "metadata.hour",
			Range:     domain.PaneRange24h,
			Interval:  domain.PaneInterval1h,
		})
		require.NoError(t, paneRepo.Create(ctx, pane))

		// API key, refresh token, session and login event.
		apiKey := domain.NewAPIKey(accountA.ID, "key", []string{"trigger:read:*"}, "sk_integration_"+suffix, "integration-key-hash-"+suffix)
		require.NoError(t, apiKeyRepo.Create(ctx, apiKey))
		refreshToken := domain.NewRefreshToken(accountA.ID, "integration-refresh-"+suffix, time.Now().Add(time.Hour))
		require.NoError(t, refreshTokenRepo.Create(ctx, refreshToken))
		session := domain.NewSession(accountA.ID, uuid.New(), "integration-session-"+suffix, domain.ClientInfo{}, time.Now().Add(time.Hour))
		require.NoError(t, sessionRepo.Create(ctx, session))
		require.NoError(t, loginEventRepo.Create(ctx, domain.NewLoginEvent(accountA.ID, domain.LoginEventLogin, true, domain.ClientInfo{})))

		// Foreign tenant owned by B where A is only a member: the tenant and B's
		// membership must survive, A's membership must go.
		foreignTenant := domain.NewTenant(accountB.ID, "B tenant", "b-tenant-"+suffix, nil)
		require.NoError(t, tenantRepo.Create(ctx, foreignTenant))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(foreignTenant.ID, accountB.ID, domain.TenantRoleOwner, nil)))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(foreignTenant.ID, accountA.ID, domain.TenantRoleMember, nil)))

		// Trigger owned by B, with grants and an invitation created by A. These
		// are the RESTRICT references that would block the account DELETE.
		foreignTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, accountB.ID, accountB.ID, accountB.ID, "b-trigger", domain.VisibilityPrivate)
		require.NoError(t, accessRepo.Grant(ctx, domain.NewTriggerAccess(
			foreignTrigger.ID, domain.SubjectTypeAccount, accountB.ID, []string{domain.PermissionRead}, accountA.ID)))
		// subject_type=api_key stores the account UUID too (see getSubjectType):
		// the polymorphic subject must be removed regardless of its type.
		require.NoError(t, accessRepo.Grant(ctx, domain.NewTriggerAccess(
			foreignTrigger.ID, domain.SubjectTypeAPIKey, accountA.ID, []string{domain.PermissionRead}, accountB.ID)))
		invitation, err := domain.NewTriggerInvitation(foreignTrigger.ID, []string{domain.PermissionRead}, accountA.ID, time.Hour)
		require.NoError(t, err)
		require.NoError(t, invitationRepo.Create(ctx, invitation))

		// Tenant invitations: A-created rows go with the account via the
		// created_by cascade; an invitation A accepted in B's tenant survives
		// with used_by nulled by the accounts FK.
		soloTenantInvitation, err := domain.NewTenantInvitation(soloTenant.ID, domain.TenantRoleMember, accountA.ID, time.Hour)
		require.NoError(t, err)
		require.NoError(t, tenantInvitationRepo.Create(ctx, soloTenantInvitation))
		foreignInvitationByA, err := domain.NewTenantInvitation(foreignTenant.ID, domain.TenantRoleMember, accountA.ID, time.Hour)
		require.NoError(t, err)
		require.NoError(t, tenantInvitationRepo.Create(ctx, foreignInvitationByA))
		usedByA, err := domain.NewTenantInvitation(foreignTenant.ID, domain.TenantRoleMember, accountB.ID, time.Hour)
		require.NoError(t, err)
		require.NoError(t, tenantInvitationRepo.Create(ctx, usedByA))
		require.NoError(t, tenantInvitationRepo.MarkUsed(ctx, usedByA.ID, accountA.ID))

		require.NoError(t, accountRepo.RequestDeletion(ctx, accountA.ID))
		purged, err := accountRepo.PurgeAccount(ctx, accountA.ID)
		require.NoError(t, err)
		require.True(t, purged)

		// Everything A owned is gone.
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM accounts WHERE id = $1`, accountA.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE id = ANY($1)`,
			[]uuid.UUID{accountTrigger.ID, tenantTrigger.ID}))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM events WHERE trigger_id = ANY($1)`,
			[]uuid.UUID{accountTrigger.ID, tenantTrigger.ID}))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM groups WHERE id = $1`, group.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM panes WHERE id = $1`, pane.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM api_keys WHERE id = $1`, apiKey.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM refresh_tokens WHERE account_id = $1`, accountA.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM sessions WHERE account_id = $1`, accountA.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM login_events WHERE account_id = $1`, accountA.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenants WHERE id = $1`, soloTenant.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenant_members WHERE account_id = $1`, accountA.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM trigger_access WHERE trigger_id = $1`, foreignTrigger.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM trigger_invitations WHERE trigger_id = $1`, foreignTrigger.ID))

		// A-created tenant invitations are gone, even the one inside B's tenant.
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenant_invitations WHERE id = ANY($1)`,
			[]uuid.UUID{soloTenantInvitation.ID, foreignInvitationByA.ID}))
		// The invitation A accepted in B's tenant survives with used_by nulled.
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenant_invitations WHERE id = $1`, usedByA.ID))
		var usedBy *uuid.UUID
		require.NoError(t, db.Pool.QueryRow(ctx, `SELECT used_by FROM tenant_invitations WHERE id = $1`, usedByA.ID).Scan(&usedBy))
		assert.Nil(t, usedBy)

		// The other account and its data survive.
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM accounts WHERE id = $1`, accountB.ID))
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE id = $1`, foreignTrigger.ID))
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenants WHERE id = $1`, foreignTenant.ID))
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenant_members WHERE tenant_id = $1 AND account_id = $2`,
			foreignTenant.ID, accountB.ID))
	})

	t.Run("refuses to delete an account that owns a shared tenant", func(t *testing.T) {
		accountA := newIntegrationAccount(t, accountRepo, "shared-owner")
		accountB := newIntegrationAccount(t, accountRepo, "shared-member")
		suffix := uuid.NewString()[:8]

		sharedTenant := domain.NewTenant(accountA.ID, "Shared", "shared-"+suffix, nil)
		require.NoError(t, tenantRepo.Create(ctx, sharedTenant))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(sharedTenant.ID, accountA.ID, domain.TenantRoleOwner, nil)))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(sharedTenant.ID, accountB.ID, domain.TenantRoleMember, nil)))
		trigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, accountA.ID, accountA.ID, accountA.ID, "shared-trigger", domain.VisibilityPrivate)

		err := accountRepo.RequestDeletion(ctx, accountA.ID)
		require.ErrorIs(t, err, port.ErrSharedTenantOwned)

		// Nothing was deleted.
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM accounts WHERE id = $1`, accountA.ID))
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenants WHERE id = $1`, sharedTenant.ID))
		assert.Equal(t, 2, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenant_members WHERE tenant_id = $1`, sharedTenant.ID))
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE id = $1`, trigger.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM accounts WHERE id = $1 AND deletion_requested_at IS NOT NULL`, accountA.ID),
			"a refused request must not mark the account")
	})
}

func TestAccountRepository_CredentialsAndLookups(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	repo := postgres.NewAccountRepository(db.DB)

	t.Run("system account stays null-credentialed after migration 047", func(t *testing.T) {
		sys, err := repo.GetByID(ctx, uuid.Nil)
		require.NoError(t, err)
		require.NotNil(t, sys)
		assert.Nil(t, sys.Username)
		assert.Nil(t, sys.Email)
		assert.Nil(t, sys.PasswordHash)
	})

	t.Run("case-insensitive username and email lookups and uniqueness", func(t *testing.T) {
		hash := "$argon2id$v=19$m=65536,t=3,p=2$salt$hash"
		acc := domain.NewAccount("alice", "alice@example.com", &hash)
		acc.CreatedAt = acc.CreatedAt.UTC().Truncate(time.Microsecond)
		require.NoError(t, repo.Create(ctx, acc))

		byUser, err := repo.GetByUsername(ctx, "ALICE")
		require.NoError(t, err)
		require.NotNil(t, byUser)
		assert.Equal(t, acc.ID, byUser.ID)
		require.NotNil(t, byUser.Username)
		assert.Equal(t, "alice", *byUser.Username)
		require.NotNil(t, byUser.Email)
		assert.Equal(t, "alice@example.com", *byUser.Email)
		require.NotNil(t, byUser.PasswordHash)
		assert.Equal(t, hash, *byUser.PasswordHash)

		byEmail, err := repo.GetByEmail(ctx, "ALICE@EXAMPLE.COM")
		require.NoError(t, err)
		require.NotNil(t, byEmail)
		assert.Equal(t, acc.ID, byEmail.ID)

		missingUser, err := repo.GetByUsername(ctx, "nobody")
		require.NoError(t, err)
		assert.Nil(t, missingUser)

		missingEmail, err := repo.GetByEmail(ctx, "nobody@example.com")
		require.NoError(t, err)
		assert.Nil(t, missingEmail)

		dupUser := domain.NewAccount("Alice", "other@example.com", &hash)
		assert.ErrorIs(t, repo.Create(ctx, dupUser), port.ErrUsernameTaken)

		dupEmail := domain.NewAccount("bob", "ALICE@Example.com", &hash)
		assert.ErrorIs(t, repo.Create(ctx, dupEmail), port.ErrEmailTaken)
	})

	t.Run("SSO-only account with nil password_hash", func(t *testing.T) {
		sso := domain.NewAccount("sso-user", "sso@example.com", nil)
		require.NoError(t, repo.Create(ctx, sso))

		got, err := repo.GetByUsername(ctx, "sso-user")
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Nil(t, got.PasswordHash)
	})

	t.Run("UpdatePasswordHash and SetCredentials", func(t *testing.T) {
		accA := newIntegrationAccount(t, repo, "cred-a")
		accB := newIntegrationAccount(t, repo, "cred-b")

		require.NoError(t, repo.UpdatePasswordHash(ctx, accA.ID, "updated-hash"))
		got, err := repo.GetByID(ctx, accA.ID)
		require.NoError(t, err)
		require.NotNil(t, got.PasswordHash)
		assert.Equal(t, "updated-hash", *got.PasswordHash)

		// Colliding with another account maps to port sentinels.
		assert.ErrorIs(t, repo.SetCredentials(ctx, accA.ID, *accB.Username, "fresh@example.test", "h2"), port.ErrUsernameTaken)
		assert.ErrorIs(t, repo.SetCredentials(ctx, accA.ID, "fresh-user", *accB.Email, "h2"), port.ErrEmailTaken)

		// Updating own credentials succeeds.
		require.NoError(t, repo.SetCredentials(ctx, accA.ID, "renamed-a", "renamed-a@example.test", "h3"))
		got, err = repo.GetByUsername(ctx, "RENAMED-A")
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, accA.ID, got.ID)
		require.NotNil(t, got.Email)
		assert.Equal(t, "renamed-a@example.test", *got.Email)
		require.NotNil(t, got.PasswordHash)
		assert.Equal(t, "h3", *got.PasswordHash)
	})
}

func TestAccountRepository_UsernameAndExists(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	repo := postgres.NewAccountRepository(db.DB)

	a := newIntegrationAccount(t, repo, "unexists-a")
	b := newIntegrationAccount(t, repo, "unexists-b")

	require.NoError(t, repo.UpdateUsername(ctx, a.ID, "Renamed-"+uuid.NewString()[:8]))
	got, err := repo.GetByID(ctx, a.ID)
	require.NoError(t, err)
	assert.Contains(t, *got.Username, "Renamed-")

	// Taken in another case.
	err = repo.UpdateUsername(ctx, b.ID, strings.ToUpper(*got.Username))
	assert.ErrorIs(t, err, port.ErrUsernameTaken)

	exists, err := repo.EmailExists(ctx, strings.ToUpper(*a.Email))
	require.NoError(t, err)
	assert.True(t, exists)
	exists, err = repo.EmailExists(ctx, "nobody@example.test")
	require.NoError(t, err)
	assert.False(t, exists)

	exists, err = repo.UsernameExists(ctx, strings.ToUpper(*got.Username))
	require.NoError(t, err)
	assert.True(t, exists)
	exists, err = repo.UsernameExists(ctx, "nobody-here")
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestAccountRepository_SetFirstPasswordHash(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	repo := postgres.NewAccountRepository(db.DB)

	acc := newIntegrationAccount(t, repo, "firstpw")
	_, err := db.Pool.Exec(ctx, `UPDATE accounts SET password_hash = NULL WHERE id = $1`, acc.ID)
	require.NoError(t, err)

	set, err := repo.SetFirstPasswordHash(ctx, acc.ID, "hash-1")
	require.NoError(t, err)
	assert.True(t, set)

	set, err = repo.SetFirstPasswordHash(ctx, acc.ID, "hash-2")
	require.NoError(t, err)
	assert.False(t, set, "an existing password is never overwritten")

	got, err := repo.GetByID(ctx, acc.ID)
	require.NoError(t, err)
	require.NotNil(t, got.PasswordHash)
	assert.Equal(t, "hash-1", *got.PasswordHash)
}

func TestAccountRepository_SetFirstPasswordHash_EmptyHash(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	repo := postgres.NewAccountRepository(db.DB)

	acc := newIntegrationAccount(t, repo, "firstpw-empty")
	_, err := db.Pool.Exec(ctx, `UPDATE accounts SET password_hash = '' WHERE id = $1`, acc.ID)
	require.NoError(t, err)

	set, err := repo.SetFirstPasswordHash(ctx, acc.ID, "hash-1")
	require.NoError(t, err)
	assert.True(t, set, "an empty hash counts as no password")

	got, err := repo.GetByID(ctx, acc.ID)
	require.NoError(t, err)
	require.NotNil(t, got.PasswordHash)
	assert.Equal(t, "hash-1", *got.PasswordHash)
}
