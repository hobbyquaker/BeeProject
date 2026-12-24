package api

import (
	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// assistantInstance is the instance settings as the conversations see them (item 71's
// settings; a test puts its own in their place).
func (a *API) assistantInstance() assistant.Instance {
	if a.instance != nil {
		return a.instance
	}
	return assistant.SettingsInstance(a.assistantSettings, assistantUserAgent)
}

// liveInstance asks for the settings anew each time: they change while the server runs.
type liveInstance struct{ a *API }

func (l liveInstance) Provider(id string) (assistant.ProviderInfo, llm.Config, bool) {
	return l.a.assistantInstance().Provider(id)
}
func (l liveInstance) Access() assistant.Access { return l.a.assistantInstance().Access() }
func (l liveInstance) Spend(userID int64, u llm.Usage, cost *float64) {
	l.a.assistantInstance().Spend(userID, u, cost)
}
func (l liveInstance) Today() int { return l.a.assistantInstance().Today() }
