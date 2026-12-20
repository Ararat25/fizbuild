package ids

import (
	"regexp"
	"testing"

	"github.com/google/uuid"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func TestGeneratorNewID(t *testing.T) {
	generator := Generator{}
	seen := make(map[string]struct{}, 100)
	for i := 0; i < 100; i++ {
		id := generator.NewID()
		if !uuidPattern.MatchString(id) {
			t.Fatalf("id %q is not a canonical lowercase UUID", id)
		}
		parsed, err := uuid.Parse(id)
		if err != nil {
			t.Fatalf("parse %q: %v", id, err)
		}
		if parsed.String() != id {
			t.Fatalf("id %q is not canonical: %q", id, parsed.String())
		}
		if _, ok := seen[id]; ok {
			t.Fatalf("duplicate id %q", id)
		}
		seen[id] = struct{}{}
	}
}
