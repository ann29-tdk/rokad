package book

import "rokad/internal/cal"

const BackupFormat = "rokad-book-1"

type BackupMark struct {
	BillID  string    `json:"bill_id"`
	Month   cal.Month `json:"month"`
	Paid    bool      `json:"paid"`
	EntryID *string   `json:"entry_id"`
}

type Backup struct {
	Format     string       `json:"format"`
	Name       string       `json:"name"`
	Payday     int          `json:"payday"`
	Categories []Category   `json:"categories"`
	Slips      []Slip       `json:"slips"`
	Goals      []Goal       `json:"goals"`
	Bills      []Bill       `json:"bills"`
	Marks      []BackupMark `json:"marks"`
	Entries    []Entry      `json:"entries"`
}
