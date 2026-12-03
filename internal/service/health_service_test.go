package service

import (
	"context"
	"errors"
	"testing"
)

type fakePinger struct {
	err error
}

func (f fakePinger) PingContext(context.Context) error {
	return f.err
}

func TestHealthServiceCheck_Up(t *testing.T) {
	svc := NewHealthService(fakePinger{})

	status, err := svc.Check(context.Background())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if status.Status != "ok" || status.Master != "up" {
		t.Fatalf("status = %+v, want ok/up", status)
	}
}

func TestHealthServiceCheck_Down(t *testing.T) {
	wantErr := errors.New("connection refused")
	svc := NewHealthService(fakePinger{err: wantErr})

	status, err := svc.Check(context.Background())
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
	if status.Status != "unavailable" || status.Master != "down" {
		t.Fatalf("status = %+v, want unavailable/down", status)
	}
}
