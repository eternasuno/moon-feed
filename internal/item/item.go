// Package item defines the item model shared by sources, scripts, jobs,
// output items and RSS rendering.
package item

// Item holds the script-visible fields, named after RSS 2.0 elements. It is
// the JSON stored in jobs.input_json and output_items.item_json.
type Item struct {
	Title       string   `json:"title"`
	Link        string   `json:"link"`
	Description string   `json:"description"`
	Content     string   `json:"content"`
	Author      string   `json:"author"`
	Categories  []string `json:"categories"`
	PubDate     string   `json:"pubDate"`
}

// Status is the result of processing an item.
type Status string

// Output item statuses.
const (
	StatusProcessed Status = "processed"
	StatusFiltered  Status = "filtered"
	StatusFailed    Status = "failed"
)
