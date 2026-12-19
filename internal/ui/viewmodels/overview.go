package viewmodels

type Overview struct {
	Layout
	Stats		Stats
	Jobs		[]Job
	Usage		Usage
}

type Stats struct {
	ToReview,
	Contacts,
	Products,
	JobsToday		int
}
