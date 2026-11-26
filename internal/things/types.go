package things

import "time"

type Status string

const (
	StatusOpen      Status = "open"
	StatusCompleted Status = "completed"
	StatusCanceled  Status = "canceled"
)

const (
	StartBucketMorning = 0
	StartBucketEvening = 1
)

type Todo struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Status           Status     `json:"status"`
	Notes            string     `json:"notes,omitempty"`
	TagNames         string     `json:"tagNames,omitempty"`
	DueDate          *time.Time `json:"dueDate,omitempty"`
	ActivationDate   *time.Time `json:"activationDate,omitempty"`
	CreationDate     *time.Time `json:"creationDate,omitempty"`
	ModificationDate *time.Time `json:"modificationDate,omitempty"`
	CompletionDate   *time.Time `json:"completionDate,omitempty"`
	CancellationDate *time.Time `json:"cancellationDate,omitempty"`
	ProjectID        string     `json:"projectID,omitempty"`
	ProjectName      string     `json:"projectName,omitempty"`
	AreaID           string     `json:"areaID,omitempty"`
	AreaName         string     `json:"areaName,omitempty"`
	Start            string     `json:"start,omitempty"`    // inbox, anytime or someday (TMTask.start)
	Reminder         string     `json:"reminder,omitempty"` // HH:MM
	Repeats          string     `json:"repeats,omitempty"`  // template or instance
	// Repeating marks a repeat template, dated by its next instance;
	// RepeatingTemplateID is set on an instance.
	Repeating           bool   `json:"repeating,omitempty"`
	RepeatingTemplateID string `json:"repeatingTemplateID,omitempty"`
	Paused              bool   `json:"paused,omitempty"`
	// DeadlineOffsetDays is a template's deadline, relative to each
	// instance's date (units unverified).
	DeadlineOffsetDays *int            `json:"deadlineOffsetDays,omitempty"`
	StartBucket        int             `json:"startBucket,omitempty"` // 0=morning, 1=evening; completed todos and other views keep it too
	HeadingID          string          `json:"headingID,omitempty"`
	HeadingName        string          `json:"headingName,omitempty"`
	ChecklistItems     []ChecklistItem `json:"checklistItems,omitempty"`
	// Trashed marks an item in the Trash.
	Trashed bool `json:"trashed,omitempty"`
	// IsProject marks a project among a list's todos (logbook, Trash,
	// Someday, Deadlines).
	IsProject bool `json:"isProject,omitempty"`
}

// LogbookOptions controls filtering and pagination for logbook queries.
type LogbookOptions struct {
	Limit  int // 0 means 50; negative means no limit
	Offset int
	Since  *time.Time // inclusive
	Until  *time.Time // exclusive: the start of the day after the last one
	// Scope, by id; each narrows the rest. A project covers todos under its
	// headings; an area covers its projects' todos too.
	ProjectID string
	AreaID    string
	TagID     string
	Status    *Status // StatusCompleted or StatusCanceled
}

type Project struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Status           Status     `json:"status"`
	Notes            string     `json:"notes,omitempty"`
	AreaID           string     `json:"areaID,omitempty"`
	AreaName         string     `json:"areaName,omitempty"`
	TagNames         string     `json:"tagNames,omitempty"`
	DueDate          *time.Time `json:"dueDate,omitempty"`
	ActivationDate   *time.Time `json:"activationDate,omitempty"`
	CreationDate     *time.Time `json:"creationDate,omitempty"`
	ModificationDate *time.Time `json:"modificationDate,omitempty"`
	CompletionDate   *time.Time `json:"completionDate,omitempty"`
	CancellationDate *time.Time `json:"cancellationDate,omitempty"`
	Progress         *Progress  `json:"progress,omitempty"`
	Trashed          bool       `json:"trashed,omitempty"`

	// The project page: filled by ProjectPage, not by lists.
	LoggedCount int       `json:"loggedCount,omitempty"`
	Headings    []Heading `json:"headings,omitempty"`
	Todos       []Todo    `json:"todos,omitempty"`
}

// Progress is a project's pie: Done of Total to-dos, canceled ones
// counted in both, as Things counts them.
type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// Heading is a heading in a project.
type Heading struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Area struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ChecklistItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status Status `json:"status"`
}

type Tag struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ParentTag string `json:"parentTag,omitempty"`
}
