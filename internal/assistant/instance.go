package assistant

import "github.com/hobbyquaker/BeeProject/internal/llm"

// SettingsInstance is the instance settings (config.go, item 71) as the conversations use them.
func SettingsInstance(s *Settings, userAgent string) Instance { return settingsInstance{s, userAgent} }

type settingsInstance struct {
	s         *Settings
	userAgent string
}

// Provider answers the provider of an id, the default for "" and for one that is gone. The
// configuration comes from Settings.LLMConfig: it carries the web tools when web access is on.
func (i settingsInstance) Provider(id string) (ProviderInfo, llm.Config, bool) {
	p, ok := i.s.Provider(id)
	if !ok || !usable(p) {
		if p, ok = i.s.Provider(""); !ok || !usable(p) {
			return ProviderInfo{}, llm.Config{}, false
		}
	}
	label := p.Label
	if label == "" {
		label = p.Kind
	}
	return ProviderInfo{ID: p.ID, Label: label, Kind: p.Kind, Model: modelOf(p)}, i.s.LLMConfig(p, i.userAgent), true
}

func (i settingsInstance) Access() Access {
	return Access{Write: i.s.WriteAccess(), Wiki: i.s.WikiAccess(), SharedNotes: i.s.SharedNotes(),
		SharedInstructions: i.s.SharedInstructions(), DailyLimit: i.s.Config().DailyLimit}
}

// Spend counts for the instance: the daily limit is the household's, not a person's.
func (i settingsInstance) Spend(_ int64, u llm.Usage, cost *float64) { i.s.AddUsage(u, cost) }

func (i settingsInstance) Today() int { return i.s.Usage().Tokens }
