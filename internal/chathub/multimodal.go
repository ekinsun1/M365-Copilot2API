package chathub

type Attachment struct {
	Type            string `json:"type"`
	URL             string `json:"url,omitempty"`
	Name            string `json:"name,omitempty"`
	MimeType        string `json:"mimeType,omitempty"`
	Detail          string `json:"detail,omitempty"`
	DocID           string `json:"-"`
	FileType        string `json:"-"`
	UploadStatus    int    `json:"-"`
	UploadError     string `json:"-"`
	FromCurrentTurn bool   `json:"-"`
}
