package assistant

import (
	"time"

	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// A conversation never ends for its length. What has a size is the provider's record of it (the
// transcript): every request of a conversation sends all of it again, the model's window bounds
// it, and the household pays for it - a little while the provider has it cached (CacheLife after
// the last request), almost the full input price again after that. Pages read on the web are
// most of it: one answer with five pages adds tens of thousands of tokens that every later
// question reads again.
//
// So when the record is long, the next message starts a new session that knows the earlier
// questions, answers and the pages they rested on as texts (earlier.go) and nothing of what was
// read. The page shows one quiet line. Nothing is cut out of a transcript instead: its prefix is
// append-only (declared.go), and the provider's own ways to edit a context are betas.
//
// The bounds are in tokens the provider reported for the last request, not in bytes: a page's
// encrypted search results are large in bytes and say little about what they cost.
//
//   - RollContext: the next message rolls over, whenever it comes.
//   - ColdContext: the next message rolls over when it comes after CacheLife, because sending
//     the record again would then cost about 25 times what it costs from the cache.
//   - HardContext: within one turn nothing can roll over (the answer needs what the turn has
//     read), so from here every tool call is answered "answer now".
//   - a provider that refuses a request as too long for its model (a small local model): the
//     turn goes on in a new session from the texts (recover), also in the middle of a turn.
//
// A model can lower the bounds (llm.ContextCap): a smaller window, or a higher price for a long
// prompt.

// Why a conversation rolled over: the Code of its "rolled" state event.
const (
	RolledLength = "length" // the record reached RollContext or MaxTranscript
	RolledCold   = "cold"   // it reached ColdContext and the provider's cache had run out
	RolledModel  = "model"  // the provider refused it as too long for the model
)

// rollAt answers the context from which a conversation with a model rolls over.
func rollAt(kind, model string) int {
	if limit := llm.ContextCap(kind, model); limit > 0 && limit < RollContext {
		return limit
	}
	return RollContext
}

// hardAt answers the context within a turn from which tool calls are refused.
func hardAt(kind, model string) int {
	if limit := llm.ContextCap(kind, model); limit > 0 && limit*3/2 < HardContext {
		return limit * 3 / 2
	}
	return HardContext
}

// rolls says whether a conversation's next message starts a new session from its texts, and why
// ("" when it does not). size is the transcript's length in bytes. (c.mu held)
func (c *Conversation) rollsLocked(now time.Time, size int) string {
	roll := rollAt(c.provider.Kind, c.provider.Model)
	switch {
	case c.st.Full, c.st.Context > roll, size > MaxTranscript:
		return RolledLength
	case c.st.Context > min(ColdContext, roll) && !c.st.Asked.IsZero() && now.Sub(c.st.Asked) > CacheLife:
		return RolledCold
	}
	return ""
}
