package viewmodels

type SettingsPage struct {
	Layout
	Settings	Settings
	Usage			Usage
	Errors		map[string]string
}

type Settings struct {
	Model,
	PromptVersion,
	SchemaVersion,
	Provider			string
	Models				[]ModelOption
}

// One model that the user can choose.
// The price is preformatted, for example "$0.10 in · $0.30 out per 1M tokens".
type ModelOption struct {
	Name,
	Price	string
}
