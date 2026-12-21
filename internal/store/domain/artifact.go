package domain

import "regexp"

// Artifact — сохранённый файл. Имя файла Store не хранит: оно нужно только Gateway.
type Artifact struct {
	ID        string
	SizeBytes int64
	SHA256    string
}

var artifactIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// IsValidArtifactID проверяет канонический UUID в нижнем регистре.
// uuid.Parse не используется: он принимает формы, которые Store не выдаёт.
func IsValidArtifactID(id string) bool {
	return artifactIDPattern.MatchString(id)
}
