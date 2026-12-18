package gonkey

import "testing"

func TestSlices(t *testing.T) {
	tests := []struct {
		name     string
		expected []string
		actual   []string
		want     string
	}{
		{
			name:     "equal slices",
			expected: []string{"first", "second"},
			actual:   []string{"first", "second"},
			want:     " \"first\"\n \"second\"",
		},
		{
			name:     "inserted row",
			expected: []string{"first", "last"},
			actual:   []string{"first", "inserted", "last"},
			want:     " \"first\"\n+\"inserted\"\n \"last\"",
		},
		{
			name:     "deleted row",
			expected: []string{"first", "deleted", "last"},
			actual:   []string{"first", "last"},
			want:     " \"first\"\n-\"deleted\"\n \"last\"",
		},
		{
			name:     "replaced row",
			expected: []string{"first", "old", "last"},
			actual:   []string{"first", "new", "last"},
			want:     " \"first\"\n-\"old\"\n+\"new\"\n \"last\"",
		},
		{
			name:   "empty expected",
			actual: []string{"actual"},
			want:   "+\"actual\"",
		},
		{
			name:     "empty actual",
			expected: []string{"expected"},
			want:     "-\"expected\"",
		},
		{
			name: "both empty",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := diffRows(test.expected, test.actual); got != test.want {
				t.Errorf("diffRows() = %q, want %q", got, test.want)
			}
		})
	}
}
