package db

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.db")

	store, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer store.Close()

	if err := store.SeedSuperAdmins(ctx, []int64{1001, 1002}); err != nil {
		t.Fatalf("SeedSuperAdmins failed: %v", err)
	}
	ok, err := store.IsAdmin(ctx, 1001)
	if err != nil || !ok {
		t.Fatalf("expected 1001 to be admin, got ok=%v err=%v", ok, err)
	}

	err = store.UpsertChannel(ctx, Channel{
		ChannelID:       -100999,
		Title:           "Test Channel",
		InviteLink:      "https://t.me/+test",
		RequiresRequest: true,
		IsActive:        true,
		AddedBy:         1001,
	})
	if err != nil {
		t.Fatalf("UpsertChannel failed: %v", err)
	}

	hasReq, err := store.HasJoinRequest(ctx, -100999, 777)
	if err != nil || hasReq {
		t.Fatalf("expected no join request yet, got %v err=%v", hasReq, err)
	}
	if err := store.SaveJoinRequest(ctx, -100999, 777); err != nil {
		t.Fatalf("SaveJoinRequest failed: %v", err)
	}
	hasReq, err = store.HasJoinRequest(ctx, -100999, 777)
	if err != nil || !hasReq {
		t.Fatalf("expected join request to exist, got %v err=%v", hasReq, err)
	}

	exp := time.Now().UTC().Add(24 * time.Hour)
	link := Link{
		Code:              "AbCd1234",
		Title:             "Test Pack",
		ProtectContent:    true,
		AutoDeleteMinutes: 15,
		MaxOpens:          50,
		ExpiresAt:         &exp,
		CreatedBy:         1001,
		IsActive:          true,
	}
	items := []LinkItem{
		{Position: 0, MessageType: "text", Text: "hello"},
		{Position: 1, MessageType: "photo", FileID: "file123", Caption: "pic", MediaGroupID: "grp1"},
	}
	if err := store.CreateLink(ctx, link, items, []int64{-100999}); err != nil {
		t.Fatalf("CreateLink failed: %v", err)
	}

	if err := store.AppendLinkItems(ctx, "AbCd1234", []LinkItem{
		{MessageType: "photo", FileID: "file456", MediaGroupID: "grp1"},
	}); err != nil {
		t.Fatalf("AppendLinkItems failed: %v", err)
	}

	got, err := store.GetLink(ctx, "AbCd1234")
	if err != nil {
		t.Fatalf("GetLink failed: %v", err)
	}
	if got.Title != "Test Pack" || !got.ProtectContent || got.AutoDeleteMinutes != 15 || got.MaxOpens != 50 || got.ExpiresAt == nil || got.ItemCount != 3 {
		t.Fatalf("unexpected link fields: %+v", got)
	}

	if err := store.UpdateLinkMaxOpens(ctx, "AbCd1234", 100); err != nil {
		t.Fatalf("UpdateLinkMaxOpens failed: %v", err)
	}
	if err := store.UpdateLinkExpiry(ctx, "AbCd1234", nil); err != nil {
		t.Fatalf("UpdateLinkExpiry failed: %v", err)
	}

	chs, err := store.GetLinkChannels(ctx, "AbCd1234")
	if err != nil || len(chs) != 1 || chs[0].ChannelID != -100999 {
		t.Fatalf("unexpected link channels: %+v err=%v", chs, err)
	}

	past := time.Now().UTC().Add(-1 * time.Minute)
	if err := store.AddScheduledDeletions(ctx, 555, []int64{10, 11}, past); err != nil {
		t.Fatalf("AddScheduledDeletions failed: %v", err)
	}
	due, err := store.GetDueDeletions(ctx, time.Now().UTC(), 10)
	if err != nil || len(due) != 2 {
		t.Fatalf("expected 2 due deletions, got %d err=%v", len(due), err)
	}
	if err := store.DeleteScheduledDeletions(ctx, []int64{due[0].ID, due[1].ID}); err != nil {
		t.Fatalf("DeleteScheduledDeletions failed: %v", err)
	}
	dueAfter, err := store.GetDueDeletions(ctx, time.Now().UTC(), 10)
	if err != nil || len(dueAfter) != 0 {
		t.Fatalf("expected 0 due deletions after cleanup, got %d", len(dueAfter))
	}
}
