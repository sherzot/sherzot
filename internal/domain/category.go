package domain

// Category is a presentation-independent classification.
type Category string

const (
	Featured       Category = "Featured"
	Standard       Category = "Standard"
	Archived       Category = "Archived"
	Forked         Category = "Forked"
	Infrastructure Category = "Infrastructure"
)

func Categories() []Category {
	return []Category{Featured, Standard, Archived, Forked, Infrastructure}
}
