package models

type Taxonomy struct {
	ID           string   `json:"id"`
	Key          string   `json:"key"`
	Singular     string   `json:"singular"`
	Plural       string   `json:"plural"`
	Hierarchical bool     `json:"hierarchical"`
	RouteBase    string   `json:"routeBase"`
	PostTypes    []string `json:"postTypes"`
	TermCount    int      `json:"termCount"`
}

type Term struct {
	ID          string `json:"id"`
	TaxonomyID  string `json:"taxonomyId"`
	ParentID    string `json:"parentId"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	SortOrder   int    `json:"sortOrder"`
	UsageCount  int    `json:"usageCount"`
}

type TaxonomyWithTerms struct {
	Taxonomy
	Terms []Term `json:"terms"`
}
