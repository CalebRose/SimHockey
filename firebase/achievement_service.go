package firebase

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/CalebRose/SimHockey/data"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var achievementPlaceholder = regexp.MustCompile(`\[\[[^\[\]]+\]\]`)

// AchievementAward identifies a recipient and the context in which an award was earned.
type AchievementAward struct {
	UserID            string
	AchievementTypeID int64
	TeamID            int64
	SeasonID          int64
	EventID           string
	Replacements      map[string]string
}

func loadAchievementTypes() (map[int64]AchievementType, error) {
	var types []AchievementType
	if err := json.Unmarshal(data.AchievementTypesJSON, &types); err != nil {
		return nil, fmt.Errorf("decode achievement types: %w", err)
	}
	result := make(map[int64]AchievementType, len(types))
	for _, typ := range types {
		if typ.ID <= 0 || typ.Title == "" || typ.League == "" {
			return nil, fmt.Errorf("invalid achievement type %d", typ.ID)
		}
		if _, exists := result[typ.ID]; exists {
			return nil, fmt.Errorf("duplicate achievement type %d", typ.ID)
		}
		result[typ.ID] = typ
	}
	return result, nil
}

func prepareAchievement(award AchievementAward, types map[int64]AchievementType, now time.Time) (Achievement, error) {
	typ, ok := types[award.AchievementTypeID]
	if !ok {
		return Achievement{}, fmt.Errorf("unknown achievement type %d", award.AchievementTypeID)
	}
	if strings.TrimSpace(award.UserID) != award.UserID || award.UserID == "" ||
		strings.Contains(award.UserID, "/") || strings.EqualFold(award.UserID, "ai") {
		return Achievement{}, fmt.Errorf("invalid achievement recipient %q", award.UserID)
	}
	if award.TeamID < 0 || award.SeasonID < 0 || (typ.Seasonal && award.SeasonID == 0) {
		return Achievement{}, fmt.Errorf("invalid team or season for achievement type %d", typ.ID)
	}
	render := func(value string) (string, error) {
		for _, placeholder := range achievementPlaceholder.FindAllString(value, -1) {
			replacement, exists := award.Replacements[placeholder[2:len(placeholder)-2]]
			if !exists || strings.TrimSpace(replacement) == "" {
				return "", fmt.Errorf("missing replacement %s for achievement type %d", placeholder, typ.ID)
			}
			value = strings.ReplaceAll(value, placeholder, replacement)
		}
		return value, nil
	}
	title, err := render(typ.Title)
	if err != nil {
		return Achievement{}, err
	}
	description, err := render(typ.Description)
	if err != nil {
		return Achievement{}, err
	}
	id := strconv.FormatInt(typ.ID, 10)
	if !typ.OneTime {
		if award.SeasonID > 0 {
			id += "-" + strconv.FormatInt(award.SeasonID, 10)
		} else if strings.TrimSpace(award.EventID) != "" {
			digest := sha256.Sum256([]byte(award.EventID))
			id += fmt.Sprintf("-%x", digest)
		} else {
			return Achievement{}, fmt.Errorf("repeatable achievement type %d requires an event ID", typ.ID)
		}
	}
	return Achievement{
		ID: id, UserID: award.UserID, CreatedAt: now, Title: title,
		League: typ.League, TeamID: award.TeamID, SeasonID: award.SeasonID,
		Description: description, AchievementTypeID: typ.ID, OneTime: typ.OneTime,
	}, nil
}

// AwardAchievements awards any combination of users and achievement types.
// Retrying an award is safe; existing documents are never overwritten.
func AwardAchievements(ctx context.Context, awards []AchievementAward) error {
	if len(awards) == 0 {
		return nil
	}
	client, err := getFirestoreClient()
	if err != nil {
		return err
	}
	return awardAchievements(ctx, client, awards)
}

func awardAchievements(ctx context.Context, client *firestore.Client, awards []AchievementAward) error {
	types, err := loadAchievementTypes()
	if err != nil {
		return err
	}
	prepared := make([]Achievement, 0, len(awards))
	now := time.Now().UTC()
	for _, award := range awards {
		achievement, err := prepareAchievement(award, types, now)
		if err != nil {
			return err
		}
		prepared = append(prepared, achievement)
	}
	for _, achievement := range prepared {
		ref := client.Collection("users").Doc(achievement.UserID).Collection("achievements").Doc(achievement.ID)
		if _, err := ref.Create(ctx, achievement); err != nil && status.Code(err) != codes.AlreadyExists {
			return fmt.Errorf("award achievement %d to %q: %w", achievement.AchievementTypeID, achievement.UserID, err)
		}
		if err := notifyAchievementEarned(ctx, client, achievement); err != nil {
			return fmt.Errorf("notify user %q of achievement %d: %w", achievement.UserID, achievement.AchievementTypeID, err)
		}
	}
	return nil
}

func notifyAchievementEarned(ctx context.Context, client *firestore.Client, achievement Achievement) error {
	key := BuildSourceEventKey("achievement_awarded", achievement.UserID, achievement.ID)
	digest := sha256.Sum256([]byte(key))
	id := fmt.Sprintf("achievement-%x", digest)
	notification := ForumNotification{
		ID:             id,
		UID:            achievement.UserID,
		Type:           NotificationTypeSystem,
		Domain:         DomainSystem,
		Message:        fmt.Sprintf("You earned the achievement: %s.", achievement.Title),
		IsRead:         false,
		CreatedAt:      time.Now().UTC(),
		SourceEventKey: key,
	}
	if _, err := client.Collection("notifications").Doc(id).Create(ctx, notification); err != nil &&
		status.Code(err) != codes.AlreadyExists {
		return err
	}
	return nil
}

// AwardAchievement awards one achievement to one user.
func AwardAchievement(ctx context.Context, award AchievementAward) error {
	return AwardAchievements(ctx, []AchievementAward{award})
}
