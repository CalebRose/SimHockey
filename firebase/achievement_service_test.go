package firebase

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"cloud.google.com/go/firestore/apiv1/firestorepb"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestPrepareAchievement(t *testing.T) {
	types, err := loadAchievementTypes()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	award := AchievementAward{
		UserID: "uid", AchievementTypeID: 13, TeamID: 5, SeasonID: 2,
		Replacements: map[string]string{"Season": "2026", "Conference": "Hockey East"},
	}
	got, err := prepareAchievement(award, types, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "13-2" || got.Title != "2026 Hockey East Regular Season Champion" ||
		got.UserID != "uid" || got.TeamID != 5 || got.SeasonID != 2 || got.OneTime {
		t.Fatalf("unexpected achievement: %+v", got)
	}
	award.AchievementTypeID = 100
	got, err = prepareAchievement(award, types, now)
	if err != nil || got.ID != "100" || !got.OneTime || got.SeasonID != 2 {
		t.Fatalf("unexpected one-time achievement: %+v, %v", got, err)
	}
	for _, invalid := range []AchievementAward{
		{UserID: "uid", AchievementTypeID: 13, SeasonID: 0},
		{UserID: "uid", AchievementTypeID: 13, SeasonID: 2},
		{UserID: "AI", AchievementTypeID: 100},
		{UserID: "path/segment", AchievementTypeID: 100},
		{UserID: "uid", AchievementTypeID: -1},
	} {
		if _, err := prepareAchievement(invalid, types, now); err == nil {
			t.Errorf("expected error for %+v", invalid)
		}
	}
	types[999] = AchievementType{ID: 999, Title: "Repeatable", League: "Test"}
	repeat := AchievementAward{UserID: "uid", AchievementTypeID: 999, EventID: "event/one"}
	first, err := prepareAchievement(repeat, types, now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := prepareAchievement(repeat, types, now)
	if err != nil || first.ID != second.ID {
		t.Fatalf("same event should have the same ID: %v", err)
	}
	repeat.EventID = "event/two"
	third, err := prepareAchievement(repeat, types, now)
	if err != nil || first.ID == third.ID {
		t.Fatalf("different events should have different IDs: %v", err)
	}
	repeat.EventID = ""
	if _, err := prepareAchievement(repeat, types, now); err == nil {
		t.Fatal("expected an event ID for a repeatable non-seasonal award")
	}
}

type achievementFirestoreServer struct {
	firestorepb.UnimplementedFirestoreServer
	writes []*firestorepb.Write
	seen   map[string]bool
}

func (s *achievementFirestoreServer) Commit(_ context.Context, req *firestorepb.CommitRequest) (*firestorepb.CommitResponse, error) {
	write := req.Writes[0]
	name := write.GetUpdate().GetName()
	if strings.Contains(name, "/users/failure/") {
		return nil, status.Error(codes.PermissionDenied, "permission denied")
	}
	if s.seen[name] {
		return nil, status.Error(codes.AlreadyExists, "already exists")
	}
	s.seen[name] = true
	s.writes = append(s.writes, write)
	return &firestorepb.CommitResponse{WriteResults: []*firestorepb.WriteResult{{UpdateTime: timestamppb.Now()}}}, nil
}

func TestAwardAchievementsIdempotent(t *testing.T) {
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	fake := &achievementFirestoreServer{seen: make(map[string]bool)}
	firestorepb.RegisterFirestoreServer(server, fake)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := grpc.DialContext(ctx, "bufnet", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
		return listener.Dial()
	}), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client, err := firestore.NewClient(ctx, "test-project", option.WithGRPCConn(conn))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	awards := []AchievementAward{
		{UserID: "user-1", AchievementTypeID: 100, SeasonID: 1},
		{UserID: "user-1", AchievementTypeID: 100, SeasonID: 2},
		{UserID: "user-2", AchievementTypeID: 4, SeasonID: 2, Replacements: map[string]string{"Season": "2026"}},
	}
	for i := 0; i < 2; i++ {
		if err := awardAchievements(ctx, client, awards); err != nil {
			t.Fatal(err)
		}
	}
	if len(fake.writes) != 4 {
		t.Fatalf("got %d writes, want 4 (two achievements and two notifications)", len(fake.writes))
	}
	achievementPaths := map[string]bool{}
	notificationCount := 0
	for _, write := range fake.writes {
		name := write.GetUpdate().GetName()
		if strings.Contains(name, "/users/") {
			achievementPaths[name] = true
			continue
		}
		notificationCount++
		fields := write.GetUpdate().GetFields()
		if fields["type"].GetStringValue() != NotificationTypeSystem ||
			fields["domain"].GetStringValue() != DomainSystem ||
			fields["sourceEventKey"].GetStringValue() == "" {
			t.Errorf("unexpected achievement notification: %v", fields)
		}
	}
	hasUserOneAchievement, hasUserTwoAchievement := false, false
	for path := range achievementPaths {
		hasUserOneAchievement = hasUserOneAchievement || strings.HasSuffix(path, "/users/user-1/achievements/100")
		hasUserTwoAchievement = hasUserTwoAchievement || strings.HasSuffix(path, "/users/user-2/achievements/4-2")
	}
	if !hasUserOneAchievement || !hasUserTwoAchievement || notificationCount != 2 {
		t.Fatalf("unexpected achievement paths or notification count: paths=%v notifications=%d", achievementPaths, notificationCount)
	}
	for _, write := range fake.writes {
		if write.GetCurrentDocument() == nil || write.GetCurrentDocument().GetExists() {
			t.Fatal("expected create-only precondition")
		}
	}
	if err := awardAchievements(ctx, client, []AchievementAward{
		{UserID: "failure", AchievementTypeID: 100},
	}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("expected permission error, got %v", err)
	}
	before := len(fake.writes)
	if err := awardAchievements(ctx, client, []AchievementAward{
		{UserID: "user-3", AchievementTypeID: 100},
		{UserID: "user-4", AchievementTypeID: 13, SeasonID: 2},
	}); err == nil {
		t.Fatal("expected batch validation error")
	}
	if len(fake.writes) != before {
		t.Fatal("invalid batch wrote a document")
	}
}
