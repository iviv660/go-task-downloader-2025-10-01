package domain

import "time"

const UnknownSize int64 = -1

type Item struct {
	URL        string     `json:"url"`
	FileName   string     `json:"file_name,omitempty"`
	Status     ItemStatus `json:"status"`
	Retries    int        `json:"retries,omitempty"`
	Downloaded int64      `json:"downloaded"`
	Size       int64      `json:"size"`
	Err        string     `json:"err,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func NewItem(url string) Item {
	now := time.Now().UTC()
	return Item{
		URL:       url,
		Status:    ItemQueued,
		Size:      UnknownSize,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func (i *Item) Touch() { i.UpdatedAt = time.Now().UTC() }

func (i *Item) SetFileName(name string) {
	i.FileName = name
	i.Touch()
}

func (i *Item) SetSize(total int64) {
	if total >= 0 {
		i.Size = total
		i.Touch()
	}
}

func (i *Item) AddProgress(n int64) {
	if n <= 0 {
		return
	}
	i.Downloaded += n
	if i.Size >= 0 && i.Downloaded > i.Size {
		i.Downloaded = i.Size
	}
	i.Touch()
}

func (i *Item) SetStatus(s ItemStatus) {
	if i.IsTerminal() && s != i.Status {
		return
	}
	i.Status = s
	i.Touch()
}

func (i *Item) MarkDone() {
	i.Status = ItemDone
	if i.Size >= 0 && i.Downloaded < i.Size {
		i.Downloaded = i.Size
	}
	i.Err = ""
	i.Touch()
}

func (i *Item) Fail(msg string) {
	i.Status = ItemFailed
	i.Err = msg
	i.Touch()
}

func (i *Item) ResetForRetry() {
	i.Retries++
	i.Err = ""
	i.Status = ItemQueued
	i.Touch()
}

func (i *Item) IsTerminal() bool {
	return i.Status == ItemDone || i.Status == ItemFailed
}
