package domain

import "testing"

func TestIsValidArtifactID(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want bool
	}{
		{
			name: "canonical",
			id:   "c4f1a8d2-6b3e-4d79-8a15-2e9f0b7c3d41",
			want: true,
		},
		{
			name: "all zeroes",
			id:   "00000000-0000-0000-0000-000000000000",
			want: true,
		},
		{
			name: "uppercase",
			id:   "C4F1A8D2-6B3E-4D79-8A15-2E9F0B7C3D41",
			want: false,
		},
		{
			name: "empty",
			id:   "",
			want: false,
		},
		{
			name: "without hyphens",
			id:   "c4f1a8d26b3e4d798a152e9f0b7c3d41",
			want: false,
		},
		{
			name: "wrong length",
			id:   "c4f1a8d2-6b3e-4d79-8a15-2e9f0b7c3d4",
			want: false,
		},
		{
			name: "trailing newline",
			id:   "c4f1a8d2-6b3e-4d79-8a15-2e9f0b7c3d41\n",
			want: false,
		},
		{
			name: "path traversal",
			id:   "../../etc/passwd",
			want: false,
		},
		{
			name: "braces",
			id:   "{c4f1a8d2-6b3e-4d79-8a15-2e9f0b7c3d41}",
			want: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsValidArtifactID(test.id); got != test.want {
				t.Fatalf("IsValidArtifactID(%q) = %v, want %v", test.id, got, test.want)
			}
		})
	}
}
