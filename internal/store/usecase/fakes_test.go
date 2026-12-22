package usecase

import (
	"context"
	"io"
	"strings"
)

const testArtifactID = "c4f1a8d2-6b3e-4d79-8a15-2e9f0b7c3d41"

type fakeStorage struct {
	putID   string
	putData []byte
	putSize int64
	putHash string
	putErr  error

	openID    string
	openData  string
	openCalls int
	openErr   error

	removeID    string
	removeCalls int
	removeErr   error
}

func (f *fakeStorage) Put(_ context.Context, id string, r io.Reader) (int64, string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return 0, "", err
	}
	f.putID = id
	f.putData = data
	if f.putErr != nil {
		return 0, "", f.putErr
	}
	if f.putSize != 0 {
		return f.putSize, f.putHash, nil
	}
	return int64(len(data)), f.putHash, nil
}

func (f *fakeStorage) Open(_ context.Context, id string) (io.ReadCloser, error) {
	f.openCalls++
	f.openID = id
	if f.openErr != nil {
		return nil, f.openErr
	}
	return io.NopCloser(strings.NewReader(f.openData)), nil
}

func (f *fakeStorage) Remove(_ context.Context, id string) error {
	f.removeCalls++
	f.removeID = id
	return f.removeErr
}

type fakeIDs struct {
	id    string
	calls int
}

func (f *fakeIDs) NewID() string {
	f.calls++
	return f.id
}

type failingReader struct {
	err error
}

func (r failingReader) Read([]byte) (int, error) {
	return 0, r.err
}
