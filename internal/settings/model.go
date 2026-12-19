package settings

// The keys of the settings table.
const KeyModel = "model"

// The address book that new contacts are saved to.
// Google Contacts is the only one for now.
const ProviderGoogle = "google"

type Settings struct {
	Model			string
	Models		[]string
	Provider	string
}
