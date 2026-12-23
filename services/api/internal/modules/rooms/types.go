package rooms

import (
	"crypto/rand"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrForbidden  = errors.New("forbidden")
	ErrClosed     = errors.New("room closed")
	ErrFull       = errors.New("room full")
	ErrLimit      = errors.New("limit reached")
	ErrRemoved    = errors.New("removed from room")
	ErrAlreadyIn  = errors.New("already a member")
	ErrBadTarget  = errors.New("target is not valid")
	ErrOwnerRules = errors.New("owner rules")
)

const (
	MaxMembers        = 50
	MaxOwnedRooms     = 10
	MaxJoinedRooms    = 30
	MaxTasksPerRoom   = 100
	MaxResourcesRoom  = 50
	MaxMessageRunes   = 2000
	MaxHistoryPage    = 100
	DefaultHistory    = 50
	EventRetention    = 500                                // events kept per room for reconnect catch-up
	inviteAlphabet    = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O/1/I
	InviteCodeLength  = 10
	maxReportReason   = 500
	maxTaskTitleRunes = 200
)

// ---- DTOs ----

type Person struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type Room struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Goal         string    `json:"goal"`
	SubjectLabel string    `json:"subject_label"`
	Visibility   string    `json:"visibility"`
	Status       string    `json:"status"`
	MyRole       string    `json:"my_role"`
	MemberCount  int       `json:"member_count"`
	Owner        Person    `json:"owner"`
	InviteCode   *string   `json:"invite_code"` // only for the owner and moderators
	LastSeq      int64     `json:"last_seq"`
	CreatedAt    time.Time `json:"created_at"`
}

type DiscoverItem struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Goal         string `json:"goal"`
	SubjectLabel string `json:"subject_label"`
	MemberCount  int    `json:"member_count"`
	Owner        Person `json:"owner"`
}

type Member struct {
	UserID      string    `json:"user_id"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	JoinedAt    time.Time `json:"joined_at"`
	Online      bool      `json:"online"`
}

type Task struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Status       string    `json:"status"`
	AssignedTo   *string   `json:"assigned_to"`
	AssigneeName *string   `json:"assignee_name"`
	CreatedBy    *string   `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
}

type Message struct {
	ID         string    `json:"id"`
	Seq        int64     `json:"seq"`
	SenderID   *string   `json:"sender_id"`
	SenderName string    `json:"sender_name"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"created_at"`
}

type Resource struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	AddedBy     *string   `json:"added_by"`
	AddedByName string    `json:"added_by_name"`
	CreatedAt   time.Time `json:"created_at"`
}

type Report struct {
	ID           string    `json:"id"`
	ReporterName string    `json:"reporter_name"`
	TargetType   string    `json:"target_type"`
	TargetID     *string   `json:"target_id"`
	Reason       string    `json:"reason"`
	CreatedAt    time.Time `json:"created_at"`
}

// ---- inputs ----

type RoomInput struct {
	Title        string `json:"title"`
	Goal         string `json:"goal"`
	SubjectLabel string `json:"subject_label"`
	Visibility   string `json:"visibility"`
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

func (in *RoomInput) Normalise() {
	in.Title, in.Goal, in.SubjectLabel = clean(in.Title), clean(in.Goal), clean(in.SubjectLabel)
	if in.Visibility == "" {
		in.Visibility = "private"
	}
}

func (in RoomInput) Validate() map[string]string {
	f := map[string]string{}
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 100 {
		f["title"] = "enter a title up to 100 characters"
	}
	if utf8.RuneCountInString(in.Goal) > 500 {
		f["goal"] = "use at most 500 characters"
	}
	if utf8.RuneCountInString(in.SubjectLabel) > 100 {
		f["subject_label"] = "use at most 100 characters"
	}
	if in.Visibility != "private" && in.Visibility != "discoverable" {
		f["visibility"] = "must be private or discoverable"
	}
	return f
}

type TaskInput struct {
	Title      string  `json:"title"`
	AssignedTo *string `json:"assigned_to"`
}

func (in *TaskInput) Normalise() { in.Title = clean(in.Title) }
func (in TaskInput) Validate() map[string]string {
	f := map[string]string{}
	if in.Title == "" || utf8.RuneCountInString(in.Title) > maxTaskTitleRunes {
		f["title"] = "enter a title up to 200 characters"
	}
	return f
}

type ResourceInput struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

func (in *ResourceInput) Normalise() { in.Title, in.URL = clean(in.Title), strings.TrimSpace(in.URL) }

// Validate accepts only absolute http(s) links. Links are rendered as plain text or
// rel="noopener noreferrer" anchors by clients; javascript:, data: and file: are refused here.
func (in ResourceInput) Validate() map[string]string {
	f := map[string]string{}
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 200 {
		f["title"] = "enter a title up to 200 characters"
	}
	u, err := url.Parse(in.URL)
	switch {
	case in.URL == "" || len(in.URL) > 2048:
		f["url"] = "enter a link up to 2048 characters"
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil:
		f["url"] = "enter a full http or https link without a username or password"
	}
	return f
}

type ReportInput struct {
	TargetType string  `json:"target_type"`
	TargetID   *string `json:"target_id"`
	Reason     string  `json:"reason"`
}

func (in *ReportInput) Normalise() { in.Reason = clean(in.Reason) }

func (in ReportInput) Validate(isUUID func(string) bool) map[string]string {
	f := map[string]string{}
	switch in.TargetType {
	case "message", "user":
		if in.TargetID == nil || !isUUID(*in.TargetID) {
			f["target_id"] = "choose what you are reporting"
		}
	case "room":
	default:
		f["target_type"] = "must be message, user or room"
	}
	if in.Reason == "" || utf8.RuneCountInString(in.Reason) > maxReportReason {
		f["reason"] = "describe the problem in up to 500 characters"
	}
	return f
}

// NormaliseInvite upper-cases a pasted code and strips spaces and dashes.
func NormaliseInvite(s string) string {
	s = strings.ToUpper(s)
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return -1
		}
		return r
	}, s)
}

func ValidInvite(s string) bool {
	if len(s) != InviteCodeLength {
		return false
	}
	for _, r := range s {
		if !strings.ContainsRune(inviteAlphabet, r) {
			return false
		}
	}
	return true
}

// NewInviteCode returns 10 random characters (about 50 bits) from an unambiguous alphabet.
func NewInviteCode() string {
	b := make([]byte, InviteCodeLength)
	_, _ = rand.Read(b)
	out := make([]byte, InviteCodeLength)
	for i, x := range b {
		out[i] = inviteAlphabet[int(x)%len(inviteAlphabet)]
	}
	return string(out)
}
