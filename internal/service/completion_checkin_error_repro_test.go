package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"go03-volunteer-activity/internal/auth"
	"go03-volunteer-activity/internal/model"
	"go03-volunteer-activity/internal/store"
)

type failingCheckInLookupStore struct {
	store.Store
	err error
}

func (s *failingCheckInLookupStore) GetCheckInByActivityVolunteer(context.Context, string, string) (model.CheckIn, error) {
	return model.CheckIn{}, s.err
}

func TestActivityCompletionDoesNotPunishVolunteerWhenCheckInLookupFails(t *testing.T) {
	start := time.Date(2026, 8, 25, 8, 0, 0, 0, time.UTC)
	base := store.NewMemoryStore(nil, nil)
	hasher := auth.NewPasswordHasher()
	setup := NewServices(base, hasher, auth.NewSessionManager(time.Hour), fakeClock{t: start}, 3)
	ctx := context.Background()
	org := mustUser(t, base, hasher, "lookup-org", "org123x", model.RoleOrganizer)
	vol := mustUser(t, base, hasher, "lookup-vol", "pass123", model.RoleVolunteer)
	act, err := setup.Activity.Create(ctx, org, model.CreateActivityRequest{
		Title: "签到读取故障活动", Content: "验证活动完成时签到读取故障不会误判缺席", Category: model.CatCommunity,
		Location: "社区", ContactName: "org", Capacity: 2,
		SignupOpenAt: start.Add(-time.Hour), SignupCloseAt: start.Add(time.Hour),
		StartAt: start.Add(2 * time.Hour), EndAt: start.Add(4 * time.Hour), PlannedMinutes: 120, Publish: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	sg, err := setup.Signup.Signup(ctx, vol, act.ID, model.SignupRequest{})
	if err != nil {
		t.Fatal(err)
	}

	lookupErr := errors.New("forced completion check-in lookup failure")
	broken := &failingCheckInLookupStore{Store: base, err: lookupErr}
	svc := NewServices(broken, hasher, auth.NewSessionManager(time.Hour), fakeClock{t: start.Add(5 * time.Hour)}, 3)
	_, completeErr := svc.Activity.Complete(ctx, org, act.ID)
	afterSignup, getErr := base.GetSignup(ctx, sg.ID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	afterVolunteer, getErr := base.GetUserByID(ctx, vol.ID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	ledgers, getErr := base.ListPointLedgers(ctx, vol.ID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	t.Logf("completion_error=%v signup_status=%s points=%d no_show_count=%d point_ledgers=%d", completeErr, afterSignup.Status, afterVolunteer.Points, afterVolunteer.NoShowCount, len(ledgers))
	if !errors.Is(completeErr, lookupErr) {
		t.Fatalf("completion error = %v, want %v", completeErr, lookupErr)
	}
	if afterSignup.Status != model.SignupApproved || afterVolunteer.Points != vol.Points || afterVolunteer.NoShowCount != vol.NoShowCount || len(ledgers) != 0 {
		t.Fatalf("check-in lookup failure mutated volunteer state: status=%s points=%d no_show_count=%d ledgers=%d", afterSignup.Status, afterVolunteer.Points, afterVolunteer.NoShowCount, len(ledgers))
	}
}
