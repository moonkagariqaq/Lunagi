package main

import (
	"esurfing/network"
	"esurfing/utils"
	"github.com/google/uuid"
)

// Only the authentication loop owns this value. Probe goroutines use
// separate HTTP clients and never read or mutate protocol state.
type authState struct {
	network.ConfigResult
	clientID, macAddress, algoID, ticket string
	area, schoolID, domain               string
	logged                               bool
}

func newAttempt() authState {
	return authState{clientID: uuid.NewString(), macAddress: utils.RandomMACAddress(), algoID: network.InitialID}
}

var _ network.StateProvider = (*authState)(nil)

func (s *authState) GetClientID() string  { return s.clientID }
func (s *authState) GetAlgoID() string    { return s.algoID }
func (s *authState) GetArea() string      { return s.area }
func (s *authState) GetSchoolID() string  { return s.schoolID }
func (s *authState) GetDomain() string    { return s.domain }
func (s *authState) SetArea(v string)     { s.area = v }
func (s *authState) SetSchoolID(v string) { s.schoolID = v }
func (s *authState) SetDomain(v string)   { s.domain = v }
