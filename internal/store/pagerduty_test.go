package store_test

import (
	"testing"

	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/gritzapp/gritz/internal/domain"
	"github.com/gritzapp/gritz/internal/store/teststore"
	"gotest.tools/v3/assert"
)

func TestCreatePagerDutyWebhook(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	other := teststore.CreateOrg(t, s, nil)
	_, err := s.CreatePagerDutyWebhook(t.Context(), nil, other.OrgID, "other", "other-secret")
	assert.NilError(t, err)

	// Act
	payments, err := s.CreatePagerDutyWebhook(t.Context(), nil, org.OrgID, "payments", "payments-secret")
	assert.NilError(t, err)
	search, err := s.CreatePagerDutyWebhook(t.Context(), nil, org.OrgID, "search", "search-secret")
	assert.NilError(t, err)

	// Assert
	webhooks, err := s.ListPagerDutyWebhooks(t.Context(), nil, org.OrgID)
	assert.NilError(t, err)
	assert.DeepEqual(t,
		webhooks,
		[]*domain.PagerDutyWebhook{
			{ID: payments.ID, OrgID: org.OrgID, Label: "payments"},
			{ID: search.ID, OrgID: org.OrgID, Label: "search"},
		},
		cmpopts.IgnoreFields(domain.PagerDutyWebhook{}, "CreatedAt"),
	)
	assert.Assert(t, !payments.CreatedAt.IsZero())
	assert.Assert(t, payments.CreatedAt.Equal(webhooks[0].CreatedAt))
	secrets, err := s.ListPagerDutyWebhookSecrets(t.Context(), nil, org.OrgID)
	assert.NilError(t, err)
	assert.DeepEqual(t,
		secrets,
		[]string{"payments-secret", "search-secret"},
		cmpopts.SortSlices(func(a, b string) bool { return a < b }),
	)
	n, err := s.CountPagerDutyWebhooks(t.Context(), nil, org.OrgID)
	assert.NilError(t, err)
	assert.Equal(t, n, 2)
}

func TestListPagerDutyWebhookSecrets_ArchivedOrg(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	_, err := s.CreatePagerDutyWebhook(t.Context(), nil, org.OrgID, "payments", "payments-secret")
	assert.NilError(t, err)
	assert.NilError(t, s.ArchiveOrg(t.Context(), nil, org.OrgID))

	// Act
	secrets, err := s.ListPagerDutyWebhookSecrets(t.Context(), nil, org.OrgID)

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, secrets, []string{})
}

func TestDeletePagerDutyWebhook(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	other := teststore.CreateOrg(t, s, nil)
	payments, err := s.CreatePagerDutyWebhook(t.Context(), nil, org.OrgID, "payments", "payments-secret")
	assert.NilError(t, err)
	search, err := s.CreatePagerDutyWebhook(t.Context(), nil, org.OrgID, "search", "search-secret")
	assert.NilError(t, err)

	// Act: another org can't delete the webhook; its own org can.
	assert.NilError(t, s.DeletePagerDutyWebhook(t.Context(), nil, other.OrgID, payments.ID))
	assert.NilError(t, s.DeletePagerDutyWebhook(t.Context(), nil, org.OrgID, search.ID))

	// Assert
	secrets, err := s.ListPagerDutyWebhookSecrets(t.Context(), nil, org.OrgID)
	assert.NilError(t, err)
	assert.DeepEqual(t, secrets, []string{"payments-secret"})
	n, err := s.CountPagerDutyWebhooks(t.Context(), nil, org.OrgID)
	assert.NilError(t, err)
	assert.Equal(t, n, 1)
}
