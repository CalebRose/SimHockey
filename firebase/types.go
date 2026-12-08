package firebase

import "time"

// ─────────────────────────────────────────────
// Shared sub-types
// ─────────────────────────────────────────────

// ThreadAuthor mirrors the frontend ThreadAuthor shape stored in Firestore.
type ThreadAuthor struct {
	UID         string `firestore:"uid"`
	Username    string `firestore:"username"`
	DisplayName string `firestore:"displayName"`
	LogoURL     string `firestore:"logoUrl,omitempty"`
}

// PostAuthor mirrors the frontend PostAuthor shape stored in Firestore.
type PostAuthor struct {
	UID         string `firestore:"uid"`
	Username    string `firestore:"username"`
	DisplayName string `firestore:"displayName"`
	LogoURL     string `firestore:"logoUrl,omitempty"`
}

// ActivityBy is the compact author snapshot used for "latest activity" fields.
type ActivityBy struct {
	UID      string `firestore:"uid"`
	Username string `firestore:"username"`
}

// PostMention is a user mentioned inside a post body.
type PostMention struct {
	UID      string `firestore:"uid"`
	Username string `firestore:"username"`
}

const (
	AdminReportResignation = iota
	AdminReportMissedRecruiting
	AdminReportBrokenGameplan
	AdminReportTradeTransaction
	AdminReportOther
)

type AdminReport struct {
	League        string     `firestore:"league"`
	TeamID        int64      `firestore:"teamId"`
	ReportType    string     `firestore:"reportType"`
	Message       string     `firestore:"message"`
	ResponseType  int64      `firestore:"responseType"`
	Status        string     `firestore:"status"`
	CreatedAt     time.Time  `firestore:"createdAt"`
	UpdatedAt     time.Time  `firestore:"updatedAt"`
	AdminResponse string     `firestore:"adminResponse,omitempty"`
	ResolvedBy    string     `firestore:"resolvedBy,omitempty"`
	ResolvedAt    *time.Time `firestore:"resolvedAt,omitempty"`
	Phase         int64      `firestore:"phase"`
	WeekID        int64      `firestore:"weekId"`
	ReportedBy    string     `firestore:"reportedBy"`
}

// ─────────────────────────────────────────────
// Forum Thread
// ─────────────────────────────────────────────

// Thread type constants (must stay in sync with the frontend ThreadType union).
const (
	ThreadTypeStandard      = "standard"
	ThreadTypeGameReference = "game_reference"
	ThreadTypePoll          = "poll"
)

// CreatedByType constants.
const (
	CreatedByUser   = "user"
	CreatedBySystem = "system"
	CreatedByBot    = "bot"
)

// ForumThread is the Firestore document shape for the "threads" collection.
type ForumThread struct {
	ID               string       `firestore:"id"`
	ForumID          string       `firestore:"forumId"`
	ForumPath        []string     `firestore:"forumPath"`
	Title            string       `firestore:"title"`
	Slug             string       `firestore:"slug"`
	Author           ThreadAuthor `firestore:"author"`
	ContentPreview   string       `firestore:"contentPreview"`
	FeatureImageURL  string       `firestore:"featureImageUrl,omitempty"`
	FirstPostID      string       `firestore:"firstPostId"`
	IsPinned         bool         `firestore:"isPinned"`
	IsLocked         bool         `firestore:"isLocked"`
	IsAnnouncement   bool         `firestore:"isAnnouncement"`
	IsDeleted        bool         `firestore:"isDeleted"`
	Tags             []string     `firestore:"tags"`
	ThreadType       string       `firestore:"threadType"`
	PollID           string       `firestore:"pollId,omitempty"`
	ReferencedGameID string       `firestore:"referencedGameId,omitempty"`
	ReferencedLeague string       `firestore:"referencedLeague,omitempty"`
	ReplyCount       int          `firestore:"replyCount"`
	ParticipantCount int          `firestore:"participantCount"`
	LatestPostID     string       `firestore:"latestPostId,omitempty"`
	LatestActivityAt time.Time    `firestore:"latestActivityAt"`
	LatestActivityBy *ActivityBy  `firestore:"latestActivityBy,omitempty"`
	CreatedAt        time.Time    `firestore:"createdAt"`
	UpdatedAt        time.Time    `firestore:"updatedAt"`

	// ExternalEventKey is set on system-generated threads for idempotency.
	ExternalEventKey string `firestore:"externalEventKey,omitempty"`
}

// ─────────────────────────────────────────────
// Forum Post
// ─────────────────────────────────────────────

// ForumPost is the Firestore document shape for the "posts" collection.
type ForumPost struct {
	ID               string                 `firestore:"id"`
	ThreadID         string                 `firestore:"threadId"`
	ForumID          string                 `firestore:"forumId"`
	Author           PostAuthor             `firestore:"author"`
	EditorVersion    int                    `firestore:"editorVersion"`
	Body             map[string]interface{} `firestore:"body"`
	BodyText         string                 `firestore:"bodyText"`
	QuotedPostID     string                 `firestore:"quotedPostId,omitempty"`
	ReplyToPostID    string                 `firestore:"replyToPostId,omitempty"`
	Mentions         []PostMention          `firestore:"mentions"`
	Reactions        map[string][]string    `firestore:"reactions"`
	IsEdited         bool                   `firestore:"isEdited"`
	EditedAt         *time.Time             `firestore:"editedAt,omitempty"`
	EditedBy         string                 `firestore:"editedBy,omitempty"`
	IsDeleted        bool                   `firestore:"isDeleted"`
	DeletedAt        *time.Time             `firestore:"deletedAt,omitempty"`
	DeletedBy        string                 `firestore:"deletedBy,omitempty"`
	ModerationReason string                 `firestore:"moderationReason,omitempty"`
	CreatedAt        time.Time              `firestore:"createdAt"`
	UpdatedAt        time.Time              `firestore:"updatedAt"`
}

// ─────────────────────────────────────────────
// Notification
// ─────────────────────────────────────────────

// Notification type constants.
const (
	NotificationTypeInjury       = "injury"
	NotificationTypeRecruiting   = "recruiting"
	NotificationTypeGameplan     = "gameplan"
	NotificationTypeTrade        = "trade"
	NotificationTypeDraft        = "draft"
	NotificationTypeFreeAgency   = "free_agency"
	NotificationTypeTransfer     = "transfer"
	NotificationTypeSystem       = "system"
	NotificationTypeForumReply   = "reply"
	NotificationTypeForumMention = "mention"
)

// Notification domain constants.
const (
	DomainCHL    = "chl"
	DomainPHL    = "phl"
	DomainForum  = "forum"
	DomainSystem = "system"
)

// ForumNotification is the Firestore document shape for the "notifications" collection.
type ForumNotification struct {
	ID            string    `firestore:"id"`
	UID           string    `firestore:"uid"`    // Firebase Auth UID of the recipient
	Type          string    `firestore:"type"`   // NotificationForumType
	Domain        string    `firestore:"domain"` // NotificationDomain
	LinkTo        string    `firestore:"linkTo,omitempty"`
	ThreadID      string    `firestore:"threadId,omitempty"`
	PostID        string    `firestore:"postId,omitempty"`
	ActorUID      string    `firestore:"actorUid,omitempty"`
	ActorUsername string    `firestore:"actorUsername,omitempty"`
	Message       string    `firestore:"message"`
	IsRead        bool      `firestore:"isRead"`
	CreatedAt     time.Time `firestore:"createdAt"`

	// SourceEventKey supports idempotency checks.
	SourceEventKey string `firestore:"sourceEventKey,omitempty"`
}

// ─────────────────────────────────────────────
// Service input types
// ─────────────────────────────────────────────

// CreateForumThreadInput carries all the data required to create a thread + its first post atomically.
type CreateForumThreadInput struct {
	ForumID           string
	ForumPath         []string
	Title             string
	AuthorUID         string
	AuthorUsername    string
	AuthorDisplayName string
	CreatedByType     string
	ThreadType        string
	FirstPostBodyText string
	FirstPostBody     map[string]interface{}
	ReferencedGameID  string
	ReferencedLeague  string
	ExternalEventKey  string
	Metadata          map[string]interface{}
}

// TeamInjuryNotificationInput carries the context needed to notify a team's
// coaches or owners that a player was injured during a game.
type TeamInjuryNotificationInput struct {
	League         string
	Domain         string // e.g. DomainCHL, DomainPHL
	TeamID         uint
	TeamName       string
	PlayerID       uint
	PlayerName     string
	Position       string
	InjuryType     string
	DaysOfRecovery int
	GameID         string
	RecipientUIDs  []string
	SourceEventKey string
}

// RecruitSignedNotificationInput carries the context needed to build recruit-signing notifications.
type RecruitSignedNotificationInput struct {
	League         string
	Domain         string // e.g. DomainCHL
	TeamID         uint
	TeamName       string
	RecruitID      uint
	RecruitName    string
	RecipientUIDs  []string
	SourceEventKey string
}

// AffiliatePlayerOfferNotificationInput carries the context needed to notify a PHL
// team's staff that another team has placed an offer on their affiliate player.
type AffiliatePlayerOfferNotificationInput struct {
	OwnerTeamID    uint
	OwnerTeamName  string
	OfferingTeam   string
	PlayerID       uint
	PlayerName     string
	Position       string
	RecipientUIDs  []string
	SourceEventKey string
}

// TransferIntentionNotificationInput carries the context needed to notify a coach
// that one of their players has declared an intention to enter the transfer portal.
type TransferIntentionNotificationInput struct {
	TeamID             uint
	TeamAbbr           string
	PlayerID           uint
	PlayerName         string
	Position           string
	Stars              int
	TransferLikeliness string
	RecipientUIDs      []string
	SourceEventKey     string
}

// TransferPortalSigningNotificationInput carries the context needed to notify a coach
// that a transfer portal player has signed with their team.
type TransferPortalSigningNotificationInput struct {
	TeamID         uint
	TeamName       string
	PlayerID       uint
	PlayerName     string
	Position       string
	Stars          int
	PreviousTeam   string
	RecipientUIDs  []string
	SourceEventKey string
}

// GameplanNotificationInput carries the context needed to notify a coach or owner
// about a depth-chart or gameplan issue.
type GameplanNotificationInput struct {
	League         string
	Domain         string
	TeamID         uint
	TeamName       string
	TeamAbbr       string
	Message        string
	RecipientUIDs  []string
	SourceEventKey string
}

// IncompleteRosterNotificationInput carries the context needed to notify a
// team's staff that its roster is missing players by position.
type IncompleteRosterNotificationInput struct {
	League         string
	Domain         string
	TeamID         uint
	Message        string
	RecipientUIDs  []string
	SourceEventKey string
}

// ScheduleEventNotificationInput carries the context needed to notify a coach
// about a game-request lifecycle event (accepted, rejected, vetoed).
type ScheduleEventNotificationInput struct {
	League         string
	Domain         string // e.g. DomainCHL, DomainPHL
	TeamID         uint
	Message        string // fully-formed message from the caller
	RecipientUIDs  []string
	SourceEventKey string
}

// ─────────────────────────────────────────────
// Live Scoreboard
// ─────────────────────────────────────────────

// LiveGameRecord is the Firestore document shape stored in the live_chl_games or
// live_phl_games collections.  One document per game, keyed by GameID.
// StreamStartTime and StreamEndTime are computed at slot-activation time by the
// StreamScheduler so any client joining mid-stream can determine the current play
// without polling.  IsRevealed is set by the cron when the stream completes.
type LiveGameRecord struct {
	GameID          int       `firestore:"GameID"`
	HomeTeamID      int       `firestore:"HomeTeamID"`
	AwayTeamID      int       `firestore:"AwayTeamID"`
	HomeTeam        string    `firestore:"HomeTeam"`
	AwayTeam        string    `firestore:"AwayTeam"`
	League          string    `firestore:"League"` // "chl" or "phl"
	StreamStartTime time.Time `firestore:"StreamStartTime"`
	StreamEndTime   time.Time `firestore:"StreamEndTime"`
	TotalPlays      int       `firestore:"TotalPlays"`
	IsRevealed      bool      `firestore:"IsRevealed"`
	HomeTeamRank    int       `firestore:"HomeTeamRank"`
	AwayTeamRank    int       `firestore:"AwayTeamRank"`
	Arena           string    `firestore:"Arena"`
	City            string    `firestore:"City"`
	State           string    `firestore:"State"`
	Country         string    `firestore:"Country"`
}

type Achievement struct {
	ID                string    `firestore:"id" json:"id"`
	UserID            string    `firestore:"userId" json:"userId"`
	CreatedAt         time.Time `firestore:"createdAt" json:"createdAt"`
	Title             string    `firestore:"title" json:"title"`
	League            string    `firestore:"league" json:"league"`
	TeamID            int64     `firestore:"teamId" json:"teamId"`
	SeasonID          int64     `firestore:"seasonId" json:"seasonId"`
	Description       string    `firestore:"description" json:"description"`
	AchievementTypeID int64     `firestore:"achievementTypeID" json:"achievementTypeID"`
	OneTime           bool      `firestore:"oneTime" json:"oneTime"`
}

type AchievementType struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	League      string `json:"league"`
	Description string `json:"description"`
	Seasonal    bool   `json:"seasonal"`
	OneTime     bool   `json:"oneTime"`
}
