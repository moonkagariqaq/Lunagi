package main

import (
	"esurfing/network"
	"testing"
)

func TestAttemptIsolation(t *testing.T) {
	s := newAttempt()
	id := s.GetClientID()
	if id == "" || s.macAddress == "" || s.GetAlgoID() != network.InitialID || s.logged {
		t.Fatal("initial state")
	}
	s.SetArea("area")
	s.SetDomain("domain")
	s.SetSchoolID("school")
	if s.GetArea() != "area" || s.GetDomain() != "domain" || s.GetSchoolID() != "school" {
		t.Fatal("request headers")
	}
	s.ticket = "fixture"
	s.logged = true
	s.UserIP = "192.0.2.1"
	s = newAttempt()
	if s.GetClientID() == id || s.logged || s.ticket != "" || s.UserIP != "" || s.area != "" || s.domain != "" || s.schoolID != "" {
		t.Fatal("attempt leaked")
	}
}
