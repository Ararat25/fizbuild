package domain

// Artifact — сохранённый в Store файл. SHA-256 Gateway не использует,
// но клиент Store читает его из ответа по контракту.
type Artifact struct {
	ID        string
	SizeBytes int64
	SHA256    string
}
