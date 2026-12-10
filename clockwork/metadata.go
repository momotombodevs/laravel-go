package clockwork

import (
	"strings"
	"time"
	"unicode"
)

const (
	protocolVersion = "5.3.5"
	maxTextLength   = 10_000
)

// none is a list this package never fills, which the extension still
// expects as [].
type none [0]struct{}

// metadata is one recorded request in the shape of Clockwork's
// Request::toArray(), which the extension reads.
type metadata struct {
	ID                   string              `json:"id"`
	Version              int                 `json:"version"`
	Type                 string              `json:"type"`
	Time                 float64             `json:"time"`
	Method               string              `json:"method"`
	URL                  string              `json:"url"`
	URI                  string              `json:"uri"`
	Headers              map[string][]string `json:"headers"`
	Controller           any                 `json:"controller"`
	GetData              none                `json:"getData"`
	PostData             none                `json:"postData"`
	RequestData          none                `json:"requestData"`
	SessionData          none                `json:"sessionData"`
	Cookies              none                `json:"cookies"`
	AuthenticatedUser    any                 `json:"authenticatedUser"`
	ResponseTime         float64             `json:"responseTime"`
	ResponseStatus       int                 `json:"responseStatus"`
	ResponseDuration     float64             `json:"responseDuration"`
	MemoryUsage          int                 `json:"memoryUsage"`
	Middleware           none                `json:"middleware"`
	DatabaseQueries      []query             `json:"databaseQueries"`
	DatabaseQueriesCount int                 `json:"databaseQueriesCount"`
	DatabaseSlowQueries  int                 `json:"databaseSlowQueries"`
	DatabaseSelects      int                 `json:"databaseSelects"`
	DatabaseInserts      int                 `json:"databaseInserts"`
	DatabaseUpdates      int                 `json:"databaseUpdates"`
	DatabaseDeletes      int                 `json:"databaseDeletes"`
	DatabaseOthers       int                 `json:"databaseOthers"`
	DatabaseDuration     float64             `json:"databaseDuration"`
	CacheQueries         none                `json:"cacheQueries"`
	RedisCommands        none                `json:"redisCommands"`
	QueueJobs            none                `json:"queueJobs"`
	TimelineData         []timelineEvent     `json:"timelineData"`
	Log                  []logEntry          `json:"log"`
	Events               none                `json:"events"`
	Routes               none                `json:"routes"`
	Notifications        none                `json:"notifications"`
	ViewsData            none                `json:"viewsData"`
	UserData             none                `json:"userData"`
	HTTPRequests         none                `json:"httpRequests"`
	Subrequests          none                `json:"subrequests"`
	ModelsActions        none                `json:"modelsActions"`
	Parent               any                 `json:"parent"`
}

type query struct {
	Query      string  `json:"query"`
	Bindings   none    `json:"bindings"`
	Duration   float64 `json:"duration"`
	Connection string  `json:"connection"`
	Time       float64 `json:"time"`
	File       string  `json:"file"`
	Line       int     `json:"line"`
	Trace      none    `json:"trace"`
	Model      any     `json:"model"`
	Tags       none    `json:"tags"`
}

type logEntry struct {
	Message   string         `json:"message"`
	Exception any            `json:"exception"`
	Context   map[string]any `json:"context"`
	Level     string         `json:"level"`
	Time      float64        `json:"time"`
	Trace     none           `json:"trace"`
}

type timelineEvent struct {
	Description string  `json:"description"`
	Start       float64 `json:"start"`
	End         float64 `json:"end"`
	Duration    float64 `json:"duration"`
	Color       string  `json:"color"`
	Data        any     `json:"data"`
}

type recording struct {
	id       string
	started  time.Time
	duration time.Duration
	method   string
	url      string
	uri      string
	headers  map[string][]string
	status   int
	queries  []query
	log      []logEntry
}

func newMetadata(r recording) metadata {
	start := seconds(r.started)
	end := seconds(r.started.Add(r.duration))
	m := metadata{
		ID:               r.id,
		Version:          1,
		Type:             "request",
		Time:             start,
		Method:           r.method,
		URL:              r.url,
		URI:              r.uri,
		Headers:          r.headers,
		ResponseTime:     end,
		ResponseStatus:   r.status,
		ResponseDuration: milliseconds(r.duration),
		DatabaseQueries:  r.queries,
		Log:              r.log,
		TimelineData: []timelineEvent{{
			Description: "Total execution time",
			Start:       start,
			End:         end,
			Duration:    milliseconds(r.duration),
			Color:       "grey",
		}},
	}
	m.DatabaseQueriesCount = len(r.queries)
	for _, q := range r.queries {
		m.DatabaseDuration += q.Duration
		switch statementKeyword(q.Query) {
		case "select":
			m.DatabaseSelects++
		case "insert":
			m.DatabaseInserts++
		case "update":
			m.DatabaseUpdates++
		case "delete":
			m.DatabaseDeletes++
		default:
			m.DatabaseOthers++
		}
	}

	return m
}

func statementKeyword(sql string) string {
	sql = strings.TrimLeftFunc(sql, unicode.IsSpace)
	end := strings.IndexFunc(sql, func(r rune) bool { return !unicode.IsLetter(r) })
	if end >= 0 {
		sql = sql[:end]
	}

	return strings.ToLower(sql)
}

func seconds(t time.Time) float64 {
	return float64(t.UnixNano()) / float64(time.Second)
}

func milliseconds(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}

func truncate(text string) string {
	if len(text) <= maxTextLength {
		return text
	}
	runes := 0
	for i := range text {
		if runes == maxTextLength {
			return text[:i] + "…"
		}
		runes++
	}

	return text
}
