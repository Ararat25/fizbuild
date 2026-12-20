package ids

import "github.com/google/uuid"

// Generator выдаёт канонические UUID в нижнем регистре.
type Generator struct{}

func (Generator) NewID() string {
	return uuid.NewString()
}
