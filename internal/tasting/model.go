package tasting

import (
	"slices"
	"strconv"
	"strings"

	"github.com/fremenkiel/negociant/internal/ui/viewmodels"
)

// The sections of a WSET tasting note, in the order of a tasting.
const (
	SectionAppearance	= "Appearance"
	SectionNose				= "Nose"
	SectionPalate			= "Palate"
	SectionConclusion	= "Conclusions"
)

// The scales of the WSET Systematic Approach to Tasting (SAT), Level 3.
var (
	scaleFive			= []string{"light", "medium(-)", "medium", "medium(+)", "pronounced"}
	scaleLevel		= []string{"low", "medium(-)", "medium", "medium(+)", "high"}
	scaleBody			= []string{"light", "medium(-)", "medium", "medium(+)", "full"}
	scaleFinish		= []string{"short", "medium(-)", "medium", "medium(+)", "long"}
)

// One field of a WSET tasting note.
// A field with Options is one value of a WSET scale. A field without Options is free text.
type Field struct {
	Key,
	Label,
	Section	string
	Options	[]string
}

// Every field of a tasting note, in the order of a tasting.
// The keys are the property names of the model output, see prompts/extract.v1.schema.json,
// and the names of the review form fields.
var Fields = []Field{
	{Key: "clarity", Label: "Clarity", Section: SectionAppearance, Options: []string{"clear", "hazy"}},
	{Key: "intensity", Label: "Intensity", Section: SectionAppearance, Options: []string{"pale", "medium", "deep"}},
	{Key: "colour", Label: "Colour", Section: SectionAppearance, Options: []string{
		"lemon-green", "lemon", "gold", "amber", "brown",
		"pink", "salmon", "orange",
		"purple", "ruby", "garnet", "tawny",
	}},
	{Key: "condition", Label: "Condition", Section: SectionNose, Options: []string{"clean", "unclean"}},
	{Key: "nose_intensity", Label: "Intensity", Section: SectionNose, Options: scaleFive},
	{Key: "aromas", Label: "Aromas", Section: SectionNose},
	{Key: "development", Label: "Development", Section: SectionNose, Options: []string{
		"youthful", "developing", "fully developed", "tired",
	}},
	{Key: "sweetness", Label: "Sweetness", Section: SectionPalate, Options: []string{
		"dry", "off-dry", "medium-dry", "medium-sweet", "sweet", "luscious",
	}},
	{Key: "acidity", Label: "Acidity", Section: SectionPalate, Options: scaleLevel},
	{Key: "tannin", Label: "Tannin", Section: SectionPalate, Options: scaleLevel},
	{Key: "alcohol", Label: "Alcohol", Section: SectionPalate, Options: []string{"low", "medium", "high"}},
	{Key: "body", Label: "Body", Section: SectionPalate, Options: scaleBody},
	{Key: "flavour_intensity", Label: "Flavour intensity", Section: SectionPalate, Options: scaleFive},
	{Key: "flavours", Label: "Flavours", Section: SectionPalate},
	{Key: "finish", Label: "Finish", Section: SectionPalate, Options: scaleFinish},
	{Key: "quality", Label: "Quality", Section: SectionConclusion, Options: []string{
		"faulty", "poor", "acceptable", "good", "very good", "outstanding",
	}},
	{Key: "readiness", Label: "Readiness", Section: SectionConclusion, Options: []string{
		"too young", "can drink now, but has potential for ageing", "drink now: not suitable for ageing", "too old",
	}},
}

// The WSET fields of one tasting, by the key of the field. A missing key is not noted.
type Notes map[string]string

// The highest score. Scores use the 100-point scale of the trade. 0 is no score.
const MaxScore = 100

// The wine of a tasting, as the label or the notes show it.
// A vintage of 0 is a non-vintage wine. The volume is in ml.
type Wine struct {
	Producer	string	`json:"producer"`
	Name			string	`json:"name"`
	Vintage		int			`json:"vintage"`
	VolumeMl	int			`json:"volume_ml"`
}

// A wine that is probably the tasted wine, and the similarity in percent.
// Listed is true when the wine is on a price list of the same visit, so it is not in the catalogue yet.
type Match struct {
	Wine		Wine	`json:"wine"`
	Score		int		`json:"score"`
	Listed	bool	`json:"listed,omitempty"`
}

// One tasted wine of a visit, as the review page shows and saves it.
//
// Heading is the name at the top of the notes, as written.
// Bottles are the ids of the job files that show the bottle. The first one is saved with the tasting.
// Match is the wine that the worker found. UseMatch is true when the user chose it.
// Else the wine of the entry is added to the catalogue.
// Skip is true when the user does not save this tasting.
type Entry struct {
	Heading		string	`json:"heading"`
	Bottles		[]int64	`json:"bottles"`
	Wine			Wine		`json:"wine"`
	Match			*Match	`json:"match,omitempty"`
	UseMatch	bool		`json:"use_match"`
	Notes			Notes		`json:"notes"`
	Thoughts	string	`json:"thoughts"`
	Score			int			`json:"score"`
	Skip			bool		`json:"skip,omitempty"`
}

// A saved tasting. Image is false when the tasting has no bottle photo.
type Tasting struct {
	ID,
	WineID		int64
	TastedOn,
	Heading,
	Thoughts	string
	Score			int
	Notes			Notes
	Image			bool
}

// The input of Save: the tastings of one visit, after the review.
type Save struct {
	JobID,
	TastedOn	string
	Entries		[]SaveEntry
}

// One tasting to save, with the id of its catalogue wine and its first bottle photo.
type SaveEntry struct {
	Entry
	WineID		int64
	ImageType	string
	Image			[]byte
}

// Keeps only the known fields and, for a field with a scale, only a value of the scale.
// The case of a scale value does not count, so "Medium(+)" is "medium(+)".
func (n Notes) Clean() Notes {
	clean := Notes{}

	for _, field := range Fields {
		value := strings.TrimSpace(n[field.Key])
		if value == "" {
			continue
		}

		if field.Options != nil {
			value = strings.ToLower(value)
			if !slices.Contains(field.Options, value) {
				continue
			}
		}

		clean[field.Key] = value
	}

	return clean
}

// "Producer Name 2019". A non-vintage wine has no year.
func (w Wine) Label() string {
	label := strings.TrimSpace(w.Producer + " " + w.Name)
	if w.Vintage > 0 {
		label += " " + strconv.Itoa(w.Vintage)
	}

	return label
}

// Returns the score from the form, or an error message for the user.
// An empty value is no score.
func ParseScore(value string) (int, string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, ""
	}

	score, err := strconv.Atoi(value)
	if err != nil || score < 0 || score > MaxScore {
		return 0, "Enter a score from 1 to 100, or leave it empty."
	}

	return score, ""
}

// A score of 0 is no score.
func FormatScore(score int) string {
	if score == 0 {
		return ""
	}

	return strconv.Itoa(score)
}

// Returns the WSET sections of the notes, with one form field name per field.
// The prefix starts each name, for example "t0.". With onlyNoted, a field without a value is left out,
// and so is a section without a field, as the wine page shows them.
func (n Notes) Sections(prefix string, onlyNoted bool) []viewmodels.NoteSection {
	var sections []viewmodels.NoteSection

	for _, field := range Fields {
		value := n[field.Key]
		if onlyNoted && value == "" {
			continue
		}

		if len(sections) == 0 || sections[len(sections) - 1].Title != field.Section {
			sections = append(sections, viewmodels.NoteSection{Title: field.Section})
		}

		last := &sections[len(sections) - 1]
		last.Fields = append(last.Fields, viewmodels.NoteField{
			Name: prefix + field.Key,
			Label: field.Label,
			Value: value,
			Options: field.Options,
		})
	}

	return sections
}
