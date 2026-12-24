package assistant

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// The tokens used today, for the daily limit. Kept in a small file beside the settings so that a
// restart does not hand out a second allowance (a count in memory would start again). One
// count for the whole instance: the key is the household's, and so is the limit.

// UsageView is the day's usage as pages see it.
type UsageView struct {
	// Day is the day counted, YYYY-MM-DD in the instance's time zone.
	Day string `json:"day"`
	// Tokens is every token of the day: input, output, cache reads and writes.
	Tokens int `json:"tokens"`
	// Cost in US dollars, as far as the providers' answers or the price table say; nil when no
	// answer of the day had a price.
	Cost *float64 `json:"cost"`
	// WebSearches is the searches the providers ran (they are billed apart from tokens).
	WebSearches int `json:"web_searches"`
	// Limit is the daily limit in tokens (0: none); LimitReached that no turn starts today.
	Limit        int  `json:"limit"`
	LimitReached bool `json:"limit_reached"`
}

type usageFile struct {
	Day         string   `json:"day"`
	Tokens      int      `json:"tokens"`
	Cost        *float64 `json:"cost,omitempty"`
	WebSearches int      `json:"web_searches,omitempty"`
}

type dayUsage struct {
	mu   sync.Mutex
	path string
	loc  *time.Location
	now  func() time.Time
	log  func(string, ...any)
	u    usageFile
}

func (d *dayUsage) today() string { return d.now().In(d.loc).Format("2006-01-02") }

func (d *dayUsage) load() {
	data, err := os.ReadFile(d.path)
	if err != nil {
		if !os.IsNotExist(err) {
			d.log("the assistant's usage could not be read: %v", err)
		}
		return
	}
	var u usageFile
	if json.Unmarshal(data, &u) == nil && u.Tokens >= 0 {
		d.u = u
	}
}

// roll starts a new day; the lock is held.
func (d *dayUsage) roll() {
	if day := d.today(); d.u.Day != day {
		d.u = usageFile{Day: day}
	}
}

func (d *dayUsage) add(u llm.Usage, cost *float64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.roll()
	d.u.Tokens += u.Tokens()
	d.u.WebSearches += u.WebSearches
	if cost != nil {
		c := *cost
		if d.u.Cost != nil {
			c += *d.u.Cost
		}
		d.u.Cost = &c
	}
	data, _ := json.Marshal(d.u)
	if err := writeFile(d.path, append(data, '\n')); err != nil {
		d.log("the assistant's usage could not be written: %v", err)
	}
}

func (d *dayUsage) get() usageFile {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.roll()
	u := d.u
	if u.Cost != nil {
		c := *u.Cost
		u.Cost = &c
	}
	return u
}

// AddUsage counts an answer's tokens (and its cost, when one is known: llm.Cost) for today.
// Call it after every step of a turn, also one that failed after it used tokens.
func (s *Settings) AddUsage(u llm.Usage, cost *float64) { s.usage.add(u, cost) }

// Usage answers today's usage and whether the daily limit is reached.
func (s *Settings) Usage() UsageView {
	limit := s.Config().DailyLimit
	u := s.usage.get()
	return UsageView{Day: u.Day, Tokens: u.Tokens, Cost: u.Cost, WebSearches: u.WebSearches, Limit: limit, LimitReached: limit > 0 && u.Tokens >= limit}
}

// LimitReached says the daily limit is used up: no turn starts until midnight.
func (s *Settings) LimitReached() bool { return s.Usage().LimitReached }
